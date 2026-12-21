package service

import (
	"context"
	"errors"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/collector"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/store"
)

var t0 = time.Date(2026, 12, 21, 18, 30, 0, 0, time.UTC)

func clock() time.Time { return t0 }

func openStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "focus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.SeedGroups(context.Background(), catalogue.Seed(), t0); err != nil {
		t.Fatal(err)
	}
	return s
}

type fakeResolver struct {
	keys map[netip.Addr]domain.DeviceKey
	err  error
}

func (f fakeResolver) ResolveDevice(ip netip.Addr) (domain.DeviceKey, string, bool, error) {
	k, ok := f.keys[ip]
	return k, "host", ok, f.err
}

var (
	clientNets = []netip.Prefix{netip.MustParsePrefix("10.20.0.0/24")}
	phoneIP    = netip.MustParseAddr("10.20.0.20")
	phoneKey   = domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}
)

func TestClaimThisDevice(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	alex, _ := NewPeople(s, clock).Create(ctx, " Alex ")
	devs := NewDevices(s, fakeResolver{keys: map[netip.Addr]domain.DeviceKey{phoneIP: phoneKey}}, clientNets, clock)

	me, err := devs.WhoAmI(ctx, "alex", phoneIP)
	if err != nil || !me.Resolved || me.Key != phoneKey || me.Device != nil {
		t.Fatalf("me = %+v, %v", me, err)
	}
	dev, err := devs.Claim(ctx, "alex", phoneIP, alex.ID, "iPhone")
	if err != nil {
		t.Fatal(err)
	}
	if dev.Key != phoneKey || dev.Label != "iPhone" || *dev.PersonID != alex.ID || dev.ClaimedBy != "alex" {
		t.Fatalf("device = %+v", dev)
	}
	if me, _ := devs.WhoAmI(ctx, "alex", phoneIP); me.Device == nil || me.Device.ID != dev.ID {
		t.Fatalf("me after claim = %+v", me)
	}

	_, err = devs.Claim(ctx, "alex", netip.MustParseAddr("10.20.0.99"), alex.ID, "")
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown address: %v", err)
	}
	if _, err := devs.Claim(ctx, "alex", phoneIP, 999, ""); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown person: %v", err)
	}
	if me, err := devs.WhoAmI(ctx, "alex", netip.Addr{}); err != nil || me.Resolved || me.Outside {
		t.Fatalf("no client address: %+v %v", me, err)
	}
	// A LAN address the router does not know is not "outside".
	if me, err := devs.WhoAmI(ctx, "alex", netip.MustParseAddr("10.20.0.99")); err != nil || me.Resolved || me.Outside {
		t.Fatalf("unknown LAN address: %+v %v", me, err)
	}
	// From outside the client networks (the home WAN address through the
	// proxy) no device can be resolved, even before the first snapshot.
	wan := netip.MustParseAddr("198.51.100.7")
	if me, err := devs.WhoAmI(ctx, "alex", wan); err != nil || !me.Outside || me.Resolved || me.Pending {
		t.Fatalf("outside address: %+v %v", me, err)
	}
	_, err = devs.Claim(ctx, "alex", wan, alex.ID, "")
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["client"] != "this address is outside the home network" {
		t.Fatalf("claim from outside: %v", err)
	}
	waiting := NewDevices(s, fakeResolver{err: collector.ErrNoSnapshot}, clientNets, clock)
	if me, err := waiting.WhoAmI(ctx, "alex", phoneIP); err != nil || !me.Pending || me.Resolved {
		t.Fatalf("who am I before the first snapshot: %+v %v", me, err)
	}
	if _, err := waiting.Claim(ctx, "alex", phoneIP, alex.ID, ""); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("claim before the first snapshot: %v", err)
	}
}

func TestDeviceUpdateAndList(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	devs := NewDevices(s, fakeResolver{}, clientNets, clock)
	alex, _ := s.CreatePerson(ctx, "Alex", t0)
	groups, _ := s.ListGroups(ctx)
	m := domain.MinuteOf(t0)
	commit := func(usage ...domain.UsageDelta) {
		t.Helper()
		err := s.CommitPoll(ctx, store.PollCommit{
			Sightings: []domain.DeviceSighting{{Key: phoneKey, IP: phoneIP, Hostname: "phone", At: t0}},
			Usage:     usage,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	usage := func() []domain.UsageMinute {
		t.Helper()
		rows, err := s.UsageMinutes(ctx, domain.MinuteRange{From: m - 3*24*60, To: m + 60})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}

	// Unassigned: only the groups it touched and when are kept.
	commit(domain.UsageDelta{Device: phoneKey, Group: groups[0].ID, Minute: m - 10, Bytes: 500})
	list, err := devs.List(ctx)
	if err != nil || len(list) != 1 || len(list[0].Recent) != 0 || len(list[0].Touched) != 1 ||
		!list[0].Touched[0].LastSeen.Equal((m - 10).Time()) || len(usage()) != 0 {
		t.Fatalf("unassigned list = %+v, %v", list, err)
	}
	id := list[0].ID
	if _, err := devs.Update(ctx, id, "x", ptr(domain.PersonID(42))); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown person: %v", err)
	}

	// Assigned: usage is stored from the assignment on, with no history.
	dev, err := devs.Update(ctx, id, " Laptop ", &alex.ID)
	if err != nil || dev.Label != "Laptop" || !dev.AssignedAt.Equal(t0) {
		t.Fatalf("assign = %+v %v", dev, err)
	}
	commit(
		domain.UsageDelta{Device: phoneKey, Group: groups[0].ID, Minute: m - 5, Bytes: 7}, // before the claim
		domain.UsageDelta{Device: phoneKey, Group: groups[0].ID, Minute: m, Bytes: 500},
	)
	list, _ = devs.List(ctx)
	if rows := usage(); len(rows) != 1 || rows[0].Minute != m || len(list[0].Recent) != 1 || len(list[0].Touched) != 0 {
		t.Fatalf("assigned rows = %+v, list = %+v", rows, list)
	}
	if _, err := devs.SetIgnored(ctx, id, true); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("ignore an assigned device: %v", err)
	}

	// Unassigned again: the per-minute usage is deleted, the summary stays.
	if _, err := devs.Update(ctx, id, "Laptop", nil); err != nil {
		t.Fatal(err)
	}
	list, _ = devs.List(ctx)
	if rows := usage(); len(rows) != 0 || len(list[0].Touched) != 1 || !list[0].Touched[0].LastSeen.Equal(m.Time()) {
		t.Fatalf("after unassign rows = %+v, list = %+v", rows, list)
	}

	// Ignored: only the identity stays, and nothing new is recorded.
	dev, err = devs.SetIgnored(ctx, id, true)
	if err != nil || !dev.Ignored || dev.Label != "" || dev.Hostname != "" || dev.LastIP.IsValid() || !dev.LastSeen.IsZero() {
		t.Fatalf("ignored = %+v %v", dev, err)
	}
	commit(domain.UsageDelta{Device: phoneKey, Group: groups[1].ID, Minute: m, SharedLookup: true})
	list, _ = devs.List(ctx)
	if len(list[0].Touched) != 0 || list[0].Hostname != "" || !list[0].LastSeen.IsZero() {
		t.Fatalf("ignored device recorded: %+v", list[0])
	}
	if _, err := devs.Update(ctx, id, "label", nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("label an ignored device: %v", err)
	}
	if dev, err = devs.SetIgnored(ctx, id, false); err != nil || dev.Ignored {
		t.Fatalf("unignore = %+v %v", dev, err)
	}
	if _, err := devs.Update(ctx, 999, "", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing device: %v", err)
	}
	if _, err := devs.SetIgnored(ctx, 999, true); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ignore a missing device: %v", err)
	}
}

func ptr[T any](v T) *T { return &v }

func TestGroupsServiceValidates(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	gs := NewGroups(s, clock)
	groups, _ := gs.List(ctx)
	g := groups[0]
	g.Quota.LimitMin = 0
	if _, err := gs.Update(ctx, g.ID, g); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("invalid update: %v", err)
	}
	g.Quota.LimitMin = 45
	g.Domains = append(g.Domains, domain.DomainRule{Suffix: " Old.Reddit.com ", Class: domain.ClassStrong})
	got, err := gs.Update(ctx, g.ID, g)
	if err != nil || got.Quota.LimitMin != 45 || len(got.Domains) != len(catalogue.Seed()[0].Domains)+1 {
		t.Fatalf("update = %+v %v", got, err)
	}
	created, err := gs.Create(ctx, domain.Group{
		ID: 77, Name: "News", Domains: []domain.DomainRule{{Suffix: "news.example", Class: domain.ClassStrong}},
		Detection: g.Detection, Quota: domain.Quota{Model: domain.QuotaRolling, LimitMin: 10, WindowMin: 60, BlockMin: 30},
	})
	if err != nil || created.ID == 77 || created.ID == 0 {
		t.Fatalf("create = %+v %v", created, err)
	}
}

func TestStatusReadiness(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	now := t0
	st := NewStatus(s, StatusSettings{PollInterval: time.Minute}, func() time.Time { return now })
	if err := st.Ready(ctx); err == nil {
		t.Fatal("ready before any poll")
	}
	if err := s.CommitPoll(ctx, store.PollCommit{Status: domain.CollectorStatus{LastPollAt: t0, LastSuccessAt: t0}}); err != nil {
		t.Fatal(err)
	}
	now = t0.Add(2*time.Minute + 59*time.Second)
	if err := st.Ready(ctx); err != nil {
		t.Fatalf("ready: %v", err)
	}
	now = t0.Add(3 * time.Minute)
	if err := st.Ready(ctx); err == nil {
		t.Fatal("ready with a stale poll")
	}
	v, err := st.Collector(ctx)
	if err != nil || v.Ready || v.PollInterval != time.Minute || v.SharedFallback {
		t.Fatalf("view = %+v %v", v, err)
	}
	// Every group is listed, with zero counts before the table knows it.
	if len(v.SharedGroups) != 2 || v.SharedGroups[0].Name != "Reddit" || v.SharedGroups[0].Exclusive != 0 {
		t.Fatalf("shared groups = %+v", v.SharedGroups)
	}
}

func TestTodayAndHistory(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	loc, _ := time.LoadLocation("Europe/Berlin")
	led := ledger.New(s, loc)
	dash := NewDashboard(s, led, loc, clock)
	alex, _ := s.CreatePerson(ctx, "Alex", t0)
	if _, err := s.ClaimDevice(ctx, store.Claim{Key: phoneKey, IP: phoneIP, Person: alex.ID, At: t0.Add(-72 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	groups, _ := s.ListGroups(ctx)
	reddit := groups[0]
	m := domain.MinuteOf(t0)
	var usage []domain.UsageDelta
	// 35 active minutes ending at 19:29 local, and 5 minutes yesterday
	// evening local time (22:55-22:59 UTC on the 20th = 23:55 local).
	// The first 10 came through the shared address table.
	for i := 0; i < 35; i++ {
		u := domain.UsageDelta{Device: phoneKey, Group: reddit.ID, Minute: m - 35 + domain.Minute(i), Bytes: 400_000}
		if i < 10 {
			u.SharedBytes = 400_000
		}
		usage = append(usage, u)
	}
	yesterday := domain.MinuteOf(time.Date(2026, 12, 20, 22, 55, 0, 0, time.UTC))
	for i := 0; i < 5; i++ {
		usage = append(usage, domain.UsageDelta{Device: phoneKey, Group: reddit.ID, Minute: yesterday + domain.Minute(i), Bytes: 400_000, AmbiguousAddrs: 1})
	}
	if err := s.CommitPoll(ctx, store.PollCommit{Sightings: []domain.DeviceSighting{{Key: phoneKey, IP: phoneIP, At: t0}}, Usage: usage}); err != nil {
		t.Fatal(err)
	}
	if err := led.Recompute(ctx, domain.MinuteRange{From: m - 2*24*60, To: m + 1}, m); err != nil {
		t.Fatal(err)
	}

	today, err := dash.Today(ctx, alex.ID)
	if err != nil {
		t.Fatal(err)
	}
	if today.Day.Date != "2026-12-21" || len(today.Groups) != 2 {
		t.Fatalf("today = %+v", today)
	}
	g := today.Groups[0]
	if g.Group.ID != reddit.ID || g.ChargedMin != 35 || len(g.Charged) != 1 || g.Charged[0] != (Span{Start: m - 35, End: m}) {
		t.Fatalf("reddit today = %+v", g)
	}
	// Daily limit 30 with a 04:00 reset: the 5 minutes before midnight
	// belong to the previous quota day, so the limit was reached after the
	// 30th minute today.
	if !g.Quota.Blocked || g.Quota.UsedMin != 35 || len(g.Blocks) != 1 || g.Blocks[0].Start != m-35+30 {
		t.Fatalf("quota = %+v blocks %+v", g.Quota, g.Blocks)
	}
	if len(g.Devices) != 1 || g.Devices[0].ActiveMin != 35 || g.Devices[0].Bytes != 35*400_000 {
		t.Fatalf("devices = %+v", g.Devices)
	}

	h, err := dash.History(ctx, alex.ID, "2026-12-20", "2026-12-21")
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Days) != 2 || h.Days[0].Date != "2026-12-21" || h.Days[1].Date != "2026-12-20" {
		t.Fatalf("days = %+v", h.Days)
	}
	if d := h.Days[0].Groups[0]; d.ChargedMin != 35 || d.ActiveDeviceMin != 35 || d.WouldBeBlocks != 1 ||
		d.Bytes != 35*400_000 || d.SharedBytes != 10*400_000 || d.SharedActiveMin != 10 {
		t.Fatalf("today's history = %+v", d)
	}
	if d := h.Days[1].Groups[0]; d.ChargedMin != 5 || d.AmbiguousMin != 5 || d.WouldBeBlocks != 0 || d.SharedBytes != 0 || d.SharedActiveMin != 0 {
		t.Fatalf("yesterday's history = %+v", d)
	}

	for _, bad := range [][2]string{{"2026-12-21", "2026-12-20"}, {"yesterday", "2026-12-20"}, {"2026-01-01", "2026-12-20"}} {
		if _, err := dash.History(ctx, alex.ID, bad[0], bad[1]); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("History(%v) err = %v", bad, err)
		}
	}
	if _, err := dash.Today(ctx, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown person: %v", err)
	}
}

func TestHistoryDaysAcrossDST(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Berlin")
	dash := NewDashboard(nil, nil, loc, clock)
	days, err := dash.days("2026-03-28", "2026-03-30")
	if err != nil || len(days) != 3 {
		t.Fatalf("days = %+v %v", days, err)
	}
	if days[1].Date != "2026-03-29" || days[1].Range.Len() != 23*60 || days[0].Range.To != days[1].Range.From {
		t.Fatalf("spring-forward day = %+v", days[1])
	}
}

func TestSpans(t *testing.T) {
	got := spans([]domain.Minute{1, 2, 3, 7, 9, 10})
	want := []Span{{1, 4}, {7, 8}, {9, 11}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %+v", got)
		}
	}
}
