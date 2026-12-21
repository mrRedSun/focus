package collector

import (
	"context"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/router"
)

// The phone resolves addresses through AdGuard; the VPN peer stands for a
// device whose DNS bypasses AdGuard (a work VPN, a browser with its own
// DoH): its flows have no answers of its own.
const (
	other = "198.51.100.160" // a second Reddit address
	day   = 24 * time.Hour
)

// feed builds consecutive query-log parts so each snapshot continues at the
// collector's cursor.
type feed struct{ offset int64 }

func (f *feed) snap(now time.Time, lines string, conntrack ...string) router.Snapshot {
	s := snapshot(now, f.offset, lines, conntrack...)
	f.offset += int64(len(lines))
	return s
}

func redditAnswer(t *testing.T, at time.Time, client, addr string) string {
	t.Helper()
	return logLine(at, client, "www.reddit.com", answer(t, "www.reddit.com", answerRR{name: "www.reddit.com", a: addr}))
}

// learn is two Reddit lookups by the phone, a minute apart: enough
// sightings (shared_min_sightings 2) for the shared table to use the address.
func learn(t *testing.T, at time.Time, addr string) string {
	t.Helper()
	return redditAnswer(t, at.Add(-2*time.Minute), phoneIP, addr) + redditAnswer(t, at.Add(-time.Minute), phoneIP, addr)
}

func (h *harness) vpnUsage(t *testing.T, g domain.Group) []domain.UsageMinute {
	t.Helper()
	vpn, err := h.s.DeviceByKey(context.Background(), domain.DeviceKey{Kind: domain.DeviceWireGuard, Ident: vpnIP})
	if err != nil {
		return nil
	}
	var out []domain.UsageMinute
	for _, r := range h.usage(t, g) {
		if r.Device == vpn.ID {
			out = append(out, r)
		}
	}
	return out
}

func sum(rows []domain.UsageMinute) (bytes, shared, ambiguous int64) {
	for _, r := range rows {
		bytes += r.Bytes
		shared += r.SharedBytes
		ambiguous += r.AmbiguousBytes
	}
	return
}

func TestFlowWithoutOwnLookupCountsThroughTheSharedTable(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	reddit := h.group(t, "Reddit")
	var f feed
	h.poll(t, f.snap(t0, learn(t, t0, fastly), flowLine(vpnIP, fastly, 5000, 0)))
	h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(vpnIP, fastly, 5000, 600_000)))

	rows := h.vpnUsage(t, reddit)
	if len(rows) != 1 || rows[0].Bytes != 600_000 || rows[0].SharedBytes != 600_000 || !rows[0].Active {
		t.Fatalf("vpn usage = %+v", rows)
	}
	st, _ := h.s.CollectorStatus(ctx)
	if st.SharedBytes != 600_000 || st.SharedSize != 1 || st.SharedDropped != 0 {
		t.Fatalf("status = %+v", st)
	}
	stats, _ := h.s.SharedSummary(ctx)
	if stats[0].Name != "Reddit" || stats[0].Exclusive != 1 || stats[0].Ambiguous != 0 {
		t.Fatalf("summary = %+v", stats)
	}
	// The stored table holds address facts only.
	shared, _ := h.s.SharedAddresses(ctx)
	if len(shared) != 1 || shared[0].Addr.String() != fastly || len(shared[0].Groups) != 1 || shared[0].Groups[0].Sightings != 2 {
		t.Fatalf("stored = %+v", shared)
	}
}

func TestSharedTableDoesNotCountAmbiguousOrUnprovenAddresses(t *testing.T) {
	tests := []struct {
		name string
		// lines are answered before the first poll, by other clients.
		lines func(t *testing.T) string
	}{
		{"below the minimum sightings", func(t *testing.T) string { return redditAnswer(t, t0.Add(-time.Minute), phoneIP, fastly) }},
		{"also answered a name outside the catalogue", func(t *testing.T) string {
			return learn(t, t0, fastly) + logLine(t0.Add(-30*time.Second), strayIP, "cdn.example.com",
				answer(t, "cdn.example.com", answerRR{name: "cdn.example.com", a: fastly}))
		}},
		{"also answered another group's strong name", func(t *testing.T) string {
			return learn(t, t0, fastly) + logLine(t0.Add(-30*time.Second), phoneIP, "r1.googlevideo.com",
				answer(t, "r1.googlevideo.com", answerRR{name: "r1.googlevideo.com", a: fastly}))
		}},
		{"also answered a shared-class name", func(t *testing.T) string {
			return learn(t, t0, fastly) + logLine(t0.Add(-30*time.Second), phoneIP, "www.youtube.com",
				answer(t, "www.youtube.com", answerRR{name: "www.youtube.com", a: fastly}))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.claim(t)
			reddit := h.group(t, "Reddit")
			var f feed
			h.poll(t, f.snap(t0, tt.lines(t), flowLine(vpnIP, fastly, 5000, 0)))
			h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(vpnIP, fastly, 5000, 600_000)))
			// Neither counted nor recorded as the device's own collision.
			if rows := h.vpnUsage(t, reddit); len(rows) != 0 {
				t.Fatalf("vpn usage = %+v", rows)
			}
			st, _ := h.s.CollectorStatus(context.Background())
			if st.SharedBytes != 0 || st.PendingFlows != 1 {
				t.Fatalf("status = %+v", st)
			}
		})
	}
}

func TestSharedAddressExpiresAfterTheRetention(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	reddit := h.group(t, "Reddit")
	var f feed
	h.poll(t, f.snap(t0, learn(t, t0, fastly)))
	// 13 days later the address still counts.
	later := t0.Add(13 * day)
	h.poll(t, f.snap(later, "", flowLine(vpnIP, fastly, 5000, 0)))
	h.poll(t, f.snap(later.Add(time.Minute), "", flowLine(vpnIP, fastly, 5000, 600_000)))
	if b, s, _ := sum(h.vpnUsageAt(t, reddit, later)); b != 600_000 || s != 600_000 {
		t.Fatalf("day 13: bytes %d shared %d", b, s)
	}
	// After 14 days it is gone: a new flow is not counted and the stored
	// row is pruned.
	expired := t0.Add(14*day + time.Minute)
	h.poll(t, f.snap(expired, "", flowLine(vpnIP, fastly, 6000, 0)))
	h.poll(t, f.snap(expired.Add(time.Minute), "", flowLine(vpnIP, fastly, 6000, 600_000)))
	if b, _, _ := sum(h.vpnUsageAt(t, reddit, expired)); b != 0 {
		t.Fatalf("expired address counted %d bytes", b)
	}
	if shared, _ := h.s.SharedAddresses(ctx); len(shared) != 0 {
		t.Fatalf("expired rows kept: %+v", shared)
	}
	st, _ := h.s.CollectorStatus(ctx)
	if st.SharedSize != 0 {
		t.Fatalf("status = %+v", st)
	}
}

// vpnUsageAt is vpnUsage around another time than t0.
func (h *harness) vpnUsageAt(t *testing.T, g domain.Group, at time.Time) []domain.UsageMinute {
	t.Helper()
	vpn, err := h.s.DeviceByKey(context.Background(), domain.DeviceKey{Kind: domain.DeviceWireGuard, Ident: vpnIP})
	if err != nil {
		return nil
	}
	m := domain.MinuteOf(at)
	rows, err := h.s.UsageMinutes(context.Background(), domain.MinuteRange{From: m - 10, To: m + 10})
	if err != nil {
		t.Fatal(err)
	}
	var out []domain.UsageMinute
	for _, r := range rows {
		if r.Device == vpn.ID && r.Group == g.ID {
			out = append(out, r)
		}
	}
	return out
}

func TestClientLookupWinsOverTheSharedTable(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	reddit, youtube := h.group(t, "Reddit"), h.group(t, "YouTube")
	var f feed
	// The phone teaches the shared table Reddit for both addresses. The VPN
	// peer itself resolved fastly for a YouTube video name, and other for
	// Reddit and for a name outside the catalogue (its own collision).
	lines := learn(t, t0, fastly) + learn(t, t0, other) +
		logLine(t0.Add(-10*time.Second), vpnIP, "r1.googlevideo.com", answer(t, "r1.googlevideo.com", answerRR{name: "r1.googlevideo.com", a: fastly})) +
		redditAnswer(t, t0.Add(-10*time.Second), vpnIP, other) +
		logLine(t0.Add(-10*time.Second), vpnIP, "cdn.example.com", answer(t, "cdn.example.com", answerRR{name: "cdn.example.com", a: other}))
	h.poll(t, f.snap(t0, lines, flowLine(vpnIP, fastly, 5000, 0), flowLine(vpnIP, other, 5001, 0)))
	h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(vpnIP, fastly, 5000, 600_000), flowLine(vpnIP, other, 5001, 400_000)))

	if b, s, _ := sum(h.vpnUsage(t, youtube)); b != 600_000 || s != 0 {
		t.Fatalf("youtube: bytes %d shared %d, want the client's own YouTube attribution", b, s)
	}
	if b, s, a := sum(h.vpnUsage(t, reddit)); b != 0 || s != 0 || a != 400_000 {
		t.Fatalf("reddit: bytes %d shared %d ambiguous %d, want the client's own collision", b, s, a)
	}
}

func TestSharedAttributionSticksAndYieldsToALaterClientAnswer(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	reddit := h.group(t, "Reddit")
	var f feed
	h.poll(t, f.snap(t0, learn(t, t0, fastly), flowLine(vpnIP, fastly, 5000, 0)))
	h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(vpnIP, fastly, 5000, 500_000)))
	// The VPN peer's own Reddit answer arrives: the flow is now the
	// client's, and its later bytes no longer count as shared.
	h.poll(t, f.snap(t0.Add(2*time.Minute), redditAnswer(t, t0.Add(90*time.Second), vpnIP, fastly), flowLine(vpnIP, fastly, 5000, 1_000_000)))
	// The shared table turns ambiguous (an outside name); the client's
	// classification sticks regardless.
	h.poll(t, f.snap(t0.Add(3*time.Minute), logLine(t0.Add(150*time.Second), strayIP, "cdn.example.com",
		answer(t, "cdn.example.com", answerRR{name: "cdn.example.com", a: fastly})), flowLine(vpnIP, fastly, 5000, 1_500_000)))

	rows := h.vpnUsage(t, reddit)
	want := map[domain.Minute]struct{ bytes, shared int64 }{
		domain.MinuteOf(t0):                      {500_000, 500_000},
		domain.MinuteOf(t0.Add(time.Minute)):     {500_000, 0},
		domain.MinuteOf(t0.Add(2 * time.Minute)): {500_000, 0},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %+v", rows)
	}
	for _, r := range rows {
		if w := want[r.Minute]; r.Bytes != w.bytes || r.SharedBytes != w.shared {
			t.Fatalf("minute %d: %+v, want %+v", r.Minute, r, w)
		}
	}
}

func TestSharedStrongFlowTurnsAmbiguousWhenTheTableDoes(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	reddit := h.group(t, "Reddit")
	var f feed
	h.poll(t, f.snap(t0, learn(t, t0, fastly), flowLine(vpnIP, fastly, 5000, 0)))
	h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(vpnIP, fastly, 5000, 500_000)))
	h.poll(t, f.snap(t0.Add(2*time.Minute), logLine(t0.Add(90*time.Second), strayIP, "cdn.example.com",
		answer(t, "cdn.example.com", answerRR{name: "cdn.example.com", a: fastly})), flowLine(vpnIP, fastly, 5000, 1_000_000)))
	if b, s, a := sum(h.vpnUsage(t, reddit)); b != 500_000 || s != 500_000 || a != 500_000 {
		t.Fatalf("bytes %d shared %d ambiguous %d", b, s, a)
	}
}

// AdGuard writes its query log in batches: the phone's lookups that teach
// the shared table can arrive after the VPN peer's short connection.
func TestPendingFlowIsBackfilledThroughTheSharedTable(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	reddit := h.group(t, "Reddit")
	var f feed
	h.poll(t, f.snap(t0, ""))
	h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(vpnIP, fastly, 9000, 600_000)))
	h.poll(t, f.snap(t0.Add(2*time.Minute), ""))
	if st, _ := h.s.CollectorStatus(ctx); st.PendingFlows != 1 {
		t.Fatalf("status = %+v", st)
	}
	late := redditAnswer(t, t0.Add(20*time.Second), phoneIP, fastly) + redditAnswer(t, t0.Add(40*time.Second), phoneIP, fastly)
	h.poll(t, f.snap(t0.Add(3*time.Minute), late))

	rows := h.vpnUsage(t, reddit)
	if len(rows) != 1 || rows[0].Minute != domain.MinuteOf(t0) || rows[0].Bytes != 600_000 || rows[0].SharedBytes != 600_000 || !rows[0].Active {
		t.Fatalf("vpn usage = %+v", rows)
	}
	st, _ := h.s.CollectorStatus(ctx)
	if st.PendingFlows != 0 || st.BackfilledBytes != 600_000 || st.SharedBytes != 600_000 {
		t.Fatalf("status = %+v", st)
	}
}

func TestSharedTableSurvivesARestart(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	reddit := h.group(t, "Reddit")
	var f feed
	one := redditAnswer(t, t0.Add(-time.Minute), phoneIP, other)
	h.poll(t, f.snap(t0, learn(t, t0, fastly)+one))

	// After a restart the query log is re-read from 1 MiB back (here: from
	// the start); the table comes from the database, and re-read lines do
	// not add sightings.
	h.c = h.newCollector()
	replayed := learn(t, t0, fastly) + one
	h.poll(t, snapshot(t0.Add(time.Minute), 0, replayed, flowLine(vpnIP, fastly, 5000, 0), flowLine(vpnIP, other, 5001, 0)))
	h.poll(t, snapshot(t0.Add(2*time.Minute), int64(len(replayed)), "", flowLine(vpnIP, fastly, 5000, 600_000), flowLine(vpnIP, other, 5001, 600_000)))

	rows := h.vpnUsage(t, reddit)
	if b, s, _ := sum(rows); b != 600_000 || s != 600_000 {
		t.Fatalf("after restart: bytes %d shared %d (rows %+v); only fastly has two sightings", b, s, rows)
	}
	shared, _ := h.s.SharedAddresses(context.Background())
	for _, a := range shared {
		if a.Groups[0].Sightings != map[string]int{fastly: 2, other: 1}[a.Addr.String()] {
			t.Fatalf("sightings after re-read: %+v", shared)
		}
	}
}

func TestFallbackDisabledKeepsTheOldBehaviour(t *testing.T) {
	run := func(fallback bool) (*harness, []domain.UsageMinute) {
		h := newHarness(t)
		h.set.SharedFallback = fallback
		h.c = h.newCollector()
		h.claim(t)
		var f feed
		lines := learn(t, t0, fastly) + redditAnswer(t, t0.Add(-time.Minute), phoneIP, other)
		h.poll(t, f.snap(t0, lines,
			flowLine(vpnIP, fastly, 5000, 0), flowLine(phoneIP, fastly, 5001, 0), flowLine(phoneIP, other, 5002, 0)))
		h.poll(t, f.snap(t0.Add(time.Minute), "",
			flowLine(vpnIP, fastly, 5000, 600_000), flowLine(phoneIP, fastly, 5001, 700_000), flowLine(phoneIP, other, 5002, 800_000)))
		return h, h.usage(t, h.group(t, "Reddit"))
	}
	h, off := run(false)
	_, on := run(true)

	// Off: the phone's own flows count as before, the VPN peer's flow does
	// not and waits as pending; nothing is marked shared.
	if len(off) != 1 || off[0].Bytes != 1_500_000 || off[0].SharedBytes != 0 {
		t.Fatalf("fallback off: %+v", off)
	}
	st, _ := h.s.CollectorStatus(context.Background())
	if st.SharedBytes != 0 || st.PendingFlows != 1 {
		t.Fatalf("fallback off status = %+v", st)
	}
	// The table is still learned (for the Collector page and phase 3).
	if st.SharedSize != 2 {
		t.Fatalf("table not learned with the fallback off: %+v", st)
	}
	// On: the phone's rows are identical; the VPN peer's flow is added.
	if len(on) != 2 {
		t.Fatalf("fallback on: %+v", on)
	}
	for _, r := range on {
		if r.SharedBytes == 0 && (r.Bytes != off[0].Bytes || r.Device != off[0].Device) {
			t.Fatalf("phone row changed with the fallback on: %+v vs %+v", r, off[0])
		}
	}
}

func TestChangedStrongNamesForgetTheGroup(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	reddit := h.group(t, "Reddit")
	var f feed
	h.poll(t, f.snap(t0, learn(t, t0, fastly)))
	// A threshold edit keeps what was learned.
	reddit.Detection.ActiveBytesPerMin++
	if err := h.s.UpdateGroup(ctx, reddit, t0); err != nil {
		t.Fatal(err)
	}
	h.poll(t, f.snap(t0.Add(time.Minute), ""))
	if st, _ := h.s.CollectorStatus(ctx); st.SharedSize != 1 {
		t.Fatalf("threshold edit forgot the table: %+v", st)
	}
	// Dropping a strong name forgets the group's sightings.
	var kept []domain.DomainRule
	for _, d := range reddit.Domains {
		if d.Suffix != "redditstatic.com" {
			kept = append(kept, d)
		}
	}
	reddit.Domains = kept
	if err := h.s.UpdateGroup(ctx, reddit, t0); err != nil {
		t.Fatal(err)
	}
	h.poll(t, f.snap(t0.Add(2*time.Minute), "", flowLine(vpnIP, fastly, 5000, 0)))
	h.poll(t, f.snap(t0.Add(3*time.Minute), "", flowLine(vpnIP, fastly, 5000, 600_000)))
	if rows := h.vpnUsage(t, reddit); len(rows) != 0 {
		t.Fatalf("forgotten address counted: %+v", rows)
	}
	if shared, _ := h.s.SharedAddresses(ctx); len(shared) != 0 {
		t.Fatalf("stored = %+v", shared)
	}
}
