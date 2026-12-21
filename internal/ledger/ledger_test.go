package ledger

import (
	"context"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/store"
)

var t0 = time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)

type fixture struct {
	s       *store.Store
	l       *Ledger
	reddit  domain.Group
	youtube domain.Group
	alex    domain.Person
	phone   domain.DeviceKey
	laptop  domain.DeviceKey
	guest   domain.DeviceKey
}

func newFixture(t *testing.T) *fixture {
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
	groups, _ := s.ListGroups(ctx)
	f := &fixture{
		s: s, l: New(s, time.UTC), reddit: groups[0], youtube: groups[1],
		phone:  domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"},
		laptop: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:02"},
		guest:  domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:03"},
	}
	f.alex, _ = s.CreatePerson(ctx, "Alex", t0)
	for i, k := range []domain.DeviceKey{f.phone, f.laptop} {
		ip := netip.AddrFrom4([4]byte{10, 20, 0, byte(20 + i)})
		// Claimed two days earlier: usage is stored only from the claim on.
		if _, err := s.ClaimDevice(ctx, store.Claim{Key: k, IP: ip, Person: f.alex.ID, At: t0.Add(-48 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// usage writes raw minutes: bytes per minute offset from t0.
func (f *fixture) usage(t *testing.T, dev domain.DeviceKey, g domain.Group, bytes map[int]int64, flags map[int]string) {
	t.Helper()
	var deltas []domain.UsageDelta
	offsets := map[int]bool{}
	for o := range bytes {
		offsets[o] = true
	}
	for o := range flags {
		offsets[o] = true
	}
	for o := range offsets {
		d := domain.UsageDelta{Device: dev, Group: g.ID, Minute: domain.MinuteOf(t0).Add(o), Bytes: bytes[o]}
		for _, c := range flags[o] {
			d.SharedLookup = d.SharedLookup || c == 'S'
			d.MarkerLookup = d.MarkerLookup || c == 'M'
		}
		deltas = append(deltas, d)
	}
	err := f.s.CommitPoll(context.Background(), store.PollCommit{
		Sightings: []domain.DeviceSighting{{Key: dev, IP: netip.MustParseAddr("10.20.0.99"), At: t0}},
		Usage:     deltas,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) charged(t *testing.T, g domain.Group) []int {
	t.Helper()
	m := domain.MinuteOf(t0)
	rows, err := f.s.ChargedMinutes(context.Background(), domain.MinuteRange{From: m - 1000, To: m + 1000})
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for _, c := range rows {
		if c.Group == g.ID && c.Person == f.alex.ID {
			out = append(out, int(c.Minute-m))
		}
	}
	return out
}

func span(from, to int, v int64) map[int]int64 {
	out := map[int]int64{}
	for i := from; i < to; i++ {
		out[i] = v
	}
	return out
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRecomputeUnionBridgingAndOwnership(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	m := domain.MinuteOf(t0)
	// Phone 0-2, laptop 2-4 (overlap at 2), a 2-minute pause, laptop 7-8.
	f.usage(t, f.phone, f.reddit, span(0, 3, 500_000), nil)
	f.usage(t, f.laptop, f.reddit, map[int]int64{2: 400_000, 3: 400_000, 4: 400_000, 7: 400_000, 8: 400_000, 9: 1000}, nil)
	// An unassigned device's usage is not even stored, so it is never charged.
	f.usage(t, f.guest, f.reddit, span(20, 30, 900_000), nil)

	if err := f.l.Recompute(ctx, domain.MinuteRange{From: m - 60, To: m + 60}, m+59); err != nil {
		t.Fatal(err)
	}
	if got := f.charged(t, f.reddit); !equal(got, []int{0, 1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Fatalf("charged = %v", got)
	}
	rows, _ := f.s.UsageMinutes(ctx, domain.MinuteRange{From: m + 20, To: m + 30})
	if len(rows) != 0 {
		t.Fatalf("guest rows = %+v", rows)
	}
}

func TestRecomputeExemptMinutesAreNotCharged(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	m := domain.MinuteOf(t0)
	// YouTube Music: marker at 0, streaming 0-5 with no foreground lookups.
	f.usage(t, f.phone, f.youtube, span(0, 6, 1_000_000), map[int]string{0: "M"})
	// Video: foreground lookups, high bytes, 30-34.
	f.usage(t, f.laptop, f.youtube, span(30, 35, 8_000_000), map[int]string{30: "S", 32: "S"})
	if err := f.l.Recompute(ctx, domain.MinuteRange{From: m - 60, To: m + 60}, m+59); err != nil {
		t.Fatal(err)
	}
	if got := f.charged(t, f.youtube); !equal(got, []int{30, 31, 32, 33, 34}) {
		t.Fatalf("charged = %v", got)
	}
	rows, _ := f.s.UsageMinutes(ctx, domain.MinuteRange{From: m, To: m + 6})
	for _, r := range rows {
		if r.Active || !r.Exempt {
			t.Fatalf("music minute %+v must be exempt", r)
		}
	}
}

func TestReplayAfterThresholdChangeAndWouldBeBlocks(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	m := domain.MinuteOf(t0)
	f.usage(t, f.phone, f.reddit, span(0, 40, 250_000), nil)
	day := domain.MinuteRange{From: m - 18*60, To: m + 6*60}

	if err := f.l.Recompute(ctx, day, day.To-1); err != nil {
		t.Fatal(err)
	}
	if got := f.charged(t, f.reddit); len(got) != 0 {
		t.Fatalf("below the threshold, charged = %v", got)
	}

	// Lower the threshold and replay: every minute counts and the 30-minute
	// daily limit produces a would-be block until the 04:00 reset.
	g := f.reddit
	g.Detection.ActiveBytesPerMin = 200_000
	if err := f.s.UpdateGroup(ctx, g, t0); err != nil {
		t.Fatal(err)
	}
	if err := f.l.Recompute(ctx, day, day.To-1); err != nil {
		t.Fatal(err)
	}
	if got := f.charged(t, f.reddit); len(got) != 40 {
		t.Fatalf("after replay, charged = %d minutes", len(got))
	}
	blocks, _ := f.s.Blocks(ctx, day)
	reset := domain.MinuteOf(time.Date(2026, 12, 22, 4, 0, 0, 0, time.UTC))
	if len(blocks) != 1 || blocks[0].Start != m+30 || blocks[0].End != reset || blocks[0].LimitMin != 30 {
		t.Fatalf("blocks = %+v", blocks)
	}

	// Replaying the same range again is idempotent.
	if err := f.l.Recompute(ctx, day, day.To-1); err != nil {
		t.Fatal(err)
	}
	if blocks2, _ := f.s.Blocks(ctx, day); len(blocks2) != 1 {
		t.Fatalf("blocks after second replay = %+v", blocks2)
	}

	states, err := f.l.States(ctx, m+45)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range states {
		if st.Group == f.reddit.ID && (!st.Blocked || st.UsedMin != 40 || st.BlockedUntil != reset) {
			t.Fatalf("reddit state = %+v", st)
		}
		if st.Group == f.youtube.ID && (st.Blocked || st.UsedMin != 0) {
			t.Fatalf("youtube state = %+v", st)
		}
	}
}

func TestLiveRecomputeKeepsEarlierHistoryForQuota(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	m := domain.MinuteOf(t0)
	f.usage(t, f.phone, f.reddit, span(0, 25, 500_000), nil)
	f.usage(t, f.phone, f.reddit, span(100, 110, 500_000), nil)
	// First pass charges 0-24; the second, later pass only covers the last
	// hour but must still see those 25 minutes for the daily quota.
	if err := f.l.Recompute(ctx, domain.MinuteRange{From: m - 60, To: m + 60}, m+59); err != nil {
		t.Fatal(err)
	}
	if err := f.l.Recompute(ctx, domain.MinuteRange{From: m + 60, To: m + 120}, m+119); err != nil {
		t.Fatal(err)
	}
	blocks, _ := f.s.Blocks(ctx, domain.MinuteRange{From: m, To: m + 2000})
	if len(blocks) != 1 || blocks[0].Start != m+105 {
		t.Fatalf("blocks = %+v", blocks)
	}
}
