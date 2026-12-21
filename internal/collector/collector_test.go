package collector

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/mrRedSun/focus/internal/attribution"
	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/router"
	"github.com/mrRedSun/focus/internal/router/routertest"
	"github.com/mrRedSun/focus/internal/store"
)

var t0 = time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)

const (
	phoneMAC = "02:00:00:00:00:01"
	phoneIP  = "10.20.0.20"
	vpnIP    = "10.1.0.2"
	strayIP  = "10.20.0.77" // no lease, no ARP row
	fastly   = "198.51.100.140"
	shared   = "198.51.100.150"
)

func settings() Settings {
	clients := []netip.Prefix{netip.MustParsePrefix("10.20.0.0/24"), netip.MustParsePrefix("10.1.0.0/24")}
	return Settings{
		PollInterval:     time.Minute,
		ClientNets:       clients,
		WireGuardNets:    []netip.Prefix{netip.MustParsePrefix("10.1.0.0/24")},
		LocalNets:        clients,
		AddressHold:      15 * time.Minute,
		BackfillWindow:   15 * time.Minute,
		BackfillMaxFlows: 1000,
		SharedFallback:   true,
		Shared:           attribution.SharedSettings{Retention: 14 * 24 * time.Hour, MinSightings: 2, MaxEntries: 1000},
	}
}

type answerRR struct{ name, cname, a string }

func answer(t *testing.T, q string, rrs ...answerRR) string {
	t.Helper()
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{Response: true})
	_ = b.StartQuestions()
	_ = b.Question(dnsmessage.Question{Name: dnsmessage.MustNewName(q + "."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET})
	_ = b.StartAnswers()
	for _, r := range rrs {
		h := dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(r.name + "."), Class: dnsmessage.ClassINET, TTL: 30}
		if r.cname != "" {
			_ = b.CNAMEResource(h, dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName(r.cname + ".")})
		} else {
			_ = b.AResource(h, dnsmessage.AResource{A: netip.MustParseAddr(r.a).As4()})
		}
	}
	msg, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(msg)
}

func logLine(at time.Time, client, q, ans string) string {
	return fmt.Sprintf(`{"T":%q,"QH":%q,"QT":"A","IP":%q,"Answer":%q,"Result":{}}`+"\n", at.Format(time.RFC3339Nano), q, client, ans)
}

func flowLine(src, dst string, sport int, reply int64) string {
	return fmt.Sprintf("ipv4 2 tcp 6 300 ESTABLISHED src=%s dst=%s sport=%d dport=443 packets=1 bytes=100 src=%s dst=203.0.113.6 sport=443 dport=%d packets=1 bytes=%d [ASSURED] mark=0 zone=0 use=2\n",
		src, dst, sport, dst, sport, reply)
}

// snapshot builds a router snapshot; the query log part starts at offset.
func snapshot(now time.Time, offset int64, querylog string, conntrack ...string) router.Snapshot {
	return router.Snapshot{
		Now:       now,
		Leases:    []byte(fmt.Sprintf("1766400000 %s %s phone *\n", phoneMAC, phoneIP)),
		ARP:       []byte("IP address HW type Flags HW address Mask Device\n"),
		Conntrack: []byte(strings.Join(conntrack, "")),
		Querylog: []router.QuerylogPart{{
			Inode: 42, Size: offset + int64(len(querylog)), Offset: offset, Data: []byte(querylog),
		}},
	}
}

type harness struct {
	s    *store.Store
	fake *routertest.Fake
	c    *Collector
	set  Settings
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "focus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.SeedGroups(ctx, catalogue.Seed(), t0); err != nil {
		t.Fatal(err)
	}
	h := &harness{s: s, fake: routertest.New(), set: settings()}
	h.c = h.newCollector()
	return h
}

func (h *harness) newCollector() *Collector {
	c := New(h.fake, h.s, ledger.New(h.s, time.UTC), h.set, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.now = func() time.Time { return t0 }
	return c
}

// claim assigns the phone and the VPN peer to a person; only assigned
// devices get per-minute usage.
func (h *harness) claim(t *testing.T) domain.Person {
	t.Helper()
	ctx := context.Background()
	alex, err := h.s.CreatePerson(ctx, "Alex", t0)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		key domain.DeviceKey
		ip  string
	}{{domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: phoneMAC}, phoneIP}, {domain.DeviceKey{Kind: domain.DeviceWireGuard, Ident: vpnIP}, vpnIP}} {
		_, err := h.s.ClaimDevice(ctx, store.Claim{Key: c.key, IP: netip.MustParseAddr(c.ip), Person: alex.ID, At: t0.Add(-time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
	}
	return alex
}

func (h *harness) poll(t *testing.T, snap router.Snapshot) {
	t.Helper()
	h.fake.Push(routertest.Step{Snapshot: snap})
	if err := h.c.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) group(t *testing.T, name string) domain.Group {
	t.Helper()
	groups, _ := h.s.ListGroups(context.Background())
	for _, g := range groups {
		if g.Name == name {
			return g
		}
	}
	t.Fatalf("no group %s", name)
	return domain.Group{}
}

func (h *harness) usage(t *testing.T, g domain.Group) []domain.UsageMinute {
	t.Helper()
	m := domain.MinuteOf(t0)
	rows, err := h.s.UsageMinutes(context.Background(), domain.MinuteRange{From: m - 60, To: m + 60})
	if err != nil {
		t.Fatal(err)
	}
	var out []domain.UsageMinute
	for _, r := range rows {
		if r.Group == g.ID {
			out = append(out, r)
		}
	}
	return out
}

func TestPollAttributesBytesToDeviceAndGroup(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	reddit := h.group(t, "Reddit")
	ans := answer(t, "www.reddit.com",
		answerRR{name: "www.reddit.com", cname: "reddit.map.fastly.net"},
		answerRR{name: "reddit.map.fastly.net", a: fastly})
	ql := logLine(t0.Add(-10*time.Second), phoneIP, "www.reddit.com", ans)

	// Poll 1 is the baseline: the lookup is learned, no bytes are charged.
	h.poll(t, snapshot(t0, 0, ql, flowLine(phoneIP, fastly, 5000, 1000)))
	if rows := h.usage(t, reddit); len(rows) != 0 {
		t.Fatalf("baseline charged usage: %+v", rows)
	}

	// Poll 2, one minute later: 600 kB more on the Reddit flow, a new flow
	// from an unresolvable client, and an unrelated flow.
	h.poll(t, snapshot(t0.Add(time.Minute), int64(len(ql)), "",
		flowLine(phoneIP, fastly, 5000, 601_000),
		flowLine(phoneIP, "198.51.100.9", 5001, 9_000_000),
		flowLine(strayIP, fastly, 5002, 1000)))
	rows := h.usage(t, reddit)
	var total int64
	for _, r := range rows {
		total += r.Bytes
	}
	if total != 600_000 || len(rows) != 1 || rows[0].Minute != domain.MinuteOf(t0) || !rows[0].Active {
		t.Fatalf("usage = %+v", rows)
	}

	dev, err := h.s.DeviceByKey(ctx, domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: phoneMAC})
	if err != nil || dev.Hostname != "phone" || dev.LastIP.String() != phoneIP {
		t.Fatalf("device = %+v, %v", dev, err)
	}
	cursors := h.fake.Cursors()
	if cursors[0] != (router.Cursor{}) || cursors[1] != (router.Cursor{Inode: 42, Offset: int64(len(ql))}) {
		t.Fatalf("cursors = %+v", cursors)
	}
	st, _ := h.s.CollectorStatus(ctx)
	if st.Flows != 3 || st.NewFlows != 2 || st.UnresolvedIPs != 0 || st.CursorOffset != int64(len(ql)) || st.LastError != "" {
		t.Fatalf("status = %+v", st)
	}
	key, host, ok, err := h.c.ResolveDevice(netip.MustParseAddr(phoneIP))
	if err != nil || !ok || key.Ident != phoneMAC || host != "phone" {
		t.Fatalf("resolve = %v %s %v %v", key, host, ok, err)
	}
	if _, _, ok, _ := h.c.ResolveDevice(netip.MustParseAddr(strayIP)); ok {
		t.Fatal("stray address resolved")
	}
	key, _, ok, _ = h.c.ResolveDevice(netip.MustParseAddr(vpnIP))
	if !ok || key.Kind != domain.DeviceWireGuard || key.Ident != vpnIP {
		t.Fatalf("vpn key = %+v", key)
	}
}

func TestPollRecordsPresenceAmbiguityAndUnresolvedClients(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	youtube := h.group(t, "YouTube")
	reddit := h.group(t, "Reddit")
	lines := logLine(t0, vpnIP, "www.youtube.com", answer(t, "www.youtube.com", answerRR{name: "www.youtube.com", a: shared})) +
		logLine(t0, vpnIP, "music.youtube.com", "") +
		logLine(t0, phoneIP, "www.reddit.com", answer(t, "www.reddit.com", answerRR{name: "www.reddit.com", a: fastly})) +
		// The same address for a name outside the catalogue: a collision.
		logLine(t0, phoneIP, "cdn.example.com", answer(t, "cdn.example.com", answerRR{name: "cdn.example.com", a: fastly})) +
		logLine(t0, strayIP, "www.youtube.com", "") +
		logLine(t0, "192.0.2.50", "www.youtube.com", "") + // not a client network
		`{"T":"broken"` + "\n" +
		`{"T":"2026-12-21T18:00:00Z","QH":"x.example","QT":"AAAA","IP":"10.20.0.20"}` + "\n"
	h.poll(t, snapshot(t0, 0, lines, flowLine(phoneIP, fastly, 6000, 0)))
	st, _ := h.s.CollectorStatus(ctx)
	// One broken line; the AAAA line is skipped silently; the stray client
	// looked up a YouTube name but has no lease or ARP row.
	if st.ParseErrors != 1 || st.QuerylogLines != 8 || st.UnresolvedIPs != 1 {
		t.Fatalf("status = %+v", st)
	}
	h.poll(t, snapshot(t0.Add(time.Minute), int64(len(lines)), "", flowLine(phoneIP, fastly, 6000, 700_000)))

	yt := h.usage(t, youtube)
	if len(yt) != 1 || !yt[0].SharedLookup || !yt[0].MarkerLookup || yt[0].Bytes != 0 {
		t.Fatalf("youtube rows = %+v", yt)
	}
	vpn, err := h.s.DeviceByKey(ctx, domain.DeviceKey{Kind: domain.DeviceWireGuard, Ident: vpnIP})
	if err != nil || yt[0].Device != vpn.ID {
		t.Fatalf("vpn device = %+v %v", vpn, err)
	}
	rd := h.usage(t, reddit)
	if len(rd) != 1 || rd[0].Bytes != 0 || rd[0].AmbiguousBytes != 700_000 || rd[0].AmbiguousAddrs != 1 || rd[0].Active {
		t.Fatalf("reddit rows = %+v", rd)
	}
}

func TestPollFailureIsRecordedAndCursorKept(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	ql := logLine(t0, phoneIP, "a.example", "")
	h.poll(t, snapshot(t0, 0, ql))
	h.fake.Push(routertest.Step{Err: errors.New("connection refused")})
	if err := h.c.Poll(ctx); err == nil {
		t.Fatal("expected an error")
	}
	st, _ := h.s.CollectorStatus(ctx)
	if st.LastError != "connection refused" || st.CursorOffset != int64(len(ql)) || !st.LastSuccessAt.Equal(t0) {
		t.Fatalf("status = %+v", st)
	}
	h.poll(t, snapshot(t0.Add(time.Minute), int64(len(ql)), ""))
	if cursors := h.fake.Cursors(); cursors[2] != (router.Cursor{Inode: 42, Offset: int64(len(ql))}) {
		t.Fatalf("cursor after failure = %+v", cursors[2])
	}
}

func TestRestartRewindsTheQuerylog(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	reddit := h.group(t, "Reddit")
	// Simulate a long-running collector whose cursor is deep in the file.
	old := logLine(t0, phoneIP, "a.example", "")
	lookup := logLine(t0.Add(-5*time.Minute), phoneIP, "www.reddit.com", answer(t, "www.reddit.com", answerRR{name: "www.reddit.com", a: fastly}))
	base := int64(3 << 20)
	h.poll(t, snapshot(t0.Add(-5*time.Minute), base, old+lookup))
	stored := base + int64(len(old+lookup))

	// A new collector (after a restart) asks for 1 MiB before the stored
	// cursor; the agent answers from there, starting mid-line.
	h.c = h.newCollector()
	rewound := router.Cursor{Inode: 42, Offset: stored - rewindBytes}
	replay := "tail of some line\n" + lookup
	h.poll(t, snapshot(t0, rewound.Offset, replay, flowLine(phoneIP, fastly, 7000, 10)))
	if cursors := h.fake.Cursors(); cursors[1] != rewound {
		t.Fatalf("restart cursor = %+v, want %+v", cursors[1], rewound)
	}
	st, _ := h.s.CollectorStatus(ctx)
	if st.SkippedBytes != int64(len("tail of some line\n")) || st.QuerylogLines != 1 {
		t.Fatalf("status after restart = %+v", st)
	}
	h.poll(t, snapshot(t0.Add(time.Minute), rewound.Offset+int64(len(replay)), "", flowLine(phoneIP, fastly, 7000, 500_010)))

	// The re-read lookup rebuilt the attribution, so the flow counts.
	rows := h.usage(t, reddit)
	if len(rows) != 1 || rows[0].Bytes != 500_000 {
		t.Fatalf("usage after restart = %+v", rows)
	}
}

func TestChargedMinutesAfterClaim(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	alex := h.claim(t)
	ql := logLine(t0, phoneIP, "www.reddit.com", answer(t, "www.reddit.com", answerRR{name: "www.reddit.com", a: fastly}))
	h.poll(t, snapshot(t0, 0, ql, flowLine(phoneIP, fastly, 8000, 0)))
	for i := 1; i <= 3; i++ {
		h.poll(t, snapshot(t0.Add(time.Duration(i)*time.Minute), int64(len(ql)), "", flowLine(phoneIP, fastly, 8000, int64(i)*400_000)))
	}
	m := domain.MinuteOf(t0)
	charged, _ := h.s.ChargedMinutes(ctx, domain.MinuteRange{From: m, To: m + 10})
	if len(charged) != 3 || charged[0].Person != alex.ID || charged[0].Minute != m {
		t.Fatalf("charged = %+v", charged)
	}
}

// AdGuard writes its query log in batches: the answer for a short
// connection reaches the collector after the connection's bytes.
func TestLateAnswerChargesTheOriginalMinute(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	alex := h.claim(t)
	reddit := h.group(t, "Reddit")
	ql := logLine(t0.Add(30*time.Second), phoneIP, "www.reddit.com", answer(t, "www.reddit.com", answerRR{name: "www.reddit.com", a: fastly}))

	h.poll(t, snapshot(t0, 0, ""))
	h.poll(t, snapshot(t0.Add(time.Minute), 0, "", flowLine(phoneIP, fastly, 9000, 600_000)))
	if rows := h.usage(t, reddit); len(rows) != 0 {
		t.Fatalf("unknown flow charged: %+v", rows)
	}
	st, _ := h.s.CollectorStatus(ctx)
	if st.PendingFlows != 1 {
		t.Fatalf("status = %+v", st)
	}
	// Two polls later the answer arrives; the connection is gone.
	h.poll(t, snapshot(t0.Add(2*time.Minute), 0, ""))
	h.poll(t, snapshot(t0.Add(3*time.Minute), 0, ql))

	rows := h.usage(t, reddit)
	if len(rows) != 1 || rows[0].Minute != domain.MinuteOf(t0) || rows[0].Bytes != 600_000 || !rows[0].Active {
		t.Fatalf("usage = %+v", rows)
	}
	m := domain.MinuteOf(t0)
	charged, _ := h.s.ChargedMinutes(ctx, domain.MinuteRange{From: m, To: m + 10})
	if len(charged) != 1 || charged[0].Person != alex.ID || charged[0].Minute != m {
		t.Fatalf("charged = %+v", charged)
	}
	st, _ = h.s.CollectorStatus(ctx)
	if st.PendingFlows != 0 || st.BackfilledBytes != 600_000 || st.PendingDropped != 0 {
		t.Fatalf("status = %+v", st)
	}
}

// Pending bytes live in memory: a restart loses them, and the late answer
// re-read after the restart must not charge anything twice.
func TestRestartDropsPendingFlowsWithoutDoubleCounting(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.claim(t)
	reddit := h.group(t, "Reddit")
	ql := logLine(t0.Add(30*time.Second), phoneIP, "www.reddit.com", answer(t, "www.reddit.com", answerRR{name: "www.reddit.com", a: fastly}))

	h.poll(t, snapshot(t0, 0, ""))
	h.poll(t, snapshot(t0.Add(time.Minute), 0, "", flowLine(phoneIP, fastly, 9000, 600_000)))
	h.c = h.newCollector()
	// The first poll after the restart is a baseline; the answer arrives.
	h.poll(t, snapshot(t0.Add(2*time.Minute), 0, ql, flowLine(phoneIP, fastly, 9000, 600_000)))
	h.poll(t, snapshot(t0.Add(3*time.Minute), int64(len(ql)), "", flowLine(phoneIP, fastly, 9000, 1_000_000)))

	var total int64
	for _, r := range h.usage(t, reddit) {
		total += r.Bytes
	}
	if total != 400_000 {
		t.Fatalf("charged %d bytes after the restart, want only the new 400000", total)
	}
	st, _ := h.s.CollectorStatus(ctx)
	if st.PendingFlows != 0 || st.BackfilledBytes != 0 {
		t.Fatalf("status = %+v", st)
	}
}

func TestUnassignedDevicesKeepOnlyTheGroupsTheyTouched(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	reddit := h.group(t, "Reddit")
	ql := logLine(t0, phoneIP, "www.reddit.com", answer(t, "www.reddit.com", answerRR{name: "www.reddit.com", a: fastly}))
	h.poll(t, snapshot(t0, 0, ql, flowLine(phoneIP, fastly, 9100, 0)))
	h.poll(t, snapshot(t0.Add(time.Minute), int64(len(ql)), "", flowLine(phoneIP, fastly, 9100, 900_000)))

	if rows := h.usage(t, reddit); len(rows) != 0 {
		t.Fatalf("usage stored for an unassigned device: %+v", rows)
	}
	touched, _ := h.s.DeviceGroups(ctx)
	if len(touched) != 1 || touched[0].Group != reddit.ID || !touched[0].LastSeen.Equal(t0) {
		t.Fatalf("touched = %+v", touched)
	}
}
