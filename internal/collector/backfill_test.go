package collector

import (
	"maps"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/attribution"
	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/config"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/flows"
	"github.com/mrRedSun/focus/internal/netdata"
	"github.com/mrRedSun/focus/internal/querylog"
)

// lateStep is one poll at minute (plus 30 s). answers are query-log entries
// that reach this poll: "reddit" (strong) or "other" (outside the
// catalogue), each made at queriedAt minutes (plus 10 s), so a batch written
// late carries its original time. counters are the reply counters of the
// live flows by source port; a flow missing from a later step has left
// conntrack.
type lateStep struct {
	minute    int
	answers   []string
	queriedAt int
	counters  map[uint16]uint64
}

type lateResult struct {
	// perMinute is what was charged to Reddit per minute offset, over all
	// polls.
	perMinute map[int]counted
	addrs     map[int]int
	pending   *pendingFlows
	// backfilled is the bytes charged late over all polls.
	backfilled int64
}

func runLate(t *testing.T, window time.Duration, maxFlows int, steps []lateStep) lateResult {
	t.Helper()
	groups := catalogue.Seed()
	for i := range groups {
		groups[i].ID = domain.GroupID(i + 1)
	}
	reddit := &catalogue.Match{Group: 1, Class: domain.ClassStrong, Suffix: "reddit.com"}
	src, dst := netip.MustParseAddr(phoneIP), netip.MustParseAddr(fastly)
	attr := attribution.New(15*time.Minute, 1000)
	ft := flows.New[attribution.Result](3 * time.Minute)
	res := lateResult{perMinute: map[int]counted{}, addrs: map[int]int{}, pending: newPendingFlows(window, maxFlows)}
	base := domain.MinuteOf(t0)
	for _, st := range steps {
		at := t0.Add(time.Duration(st.minute)*time.Minute + 30*time.Second)
		queried := t0.Add(time.Duration(st.queriedAt)*time.Minute + 10*time.Second)
		answer := []querylog.Address{{IP: dst, TTL: 30 * time.Second}}
		for _, a := range st.answers {
			if a == "reddit" {
				attr.Observe(src, queried, reddit, "", answer)
			} else {
				attr.Observe(src, queried, nil, "", answer)
			}
		}
		var current []netdata.Flow
		for _, port := range slices.Sorted(maps.Keys(st.counters)) {
			key := netdata.FlowKey{Proto: "tcp", Src: src, Dst: dst, SPort: port, DPort: 443}
			current = append(current, netdata.Flow{Key: key, ReplyBytes: st.counters[port]})
		}
		p := newPollState(groups, settings(), nil)
		p.ingestFlows(current, at, ft, attr, nil, res.pending)
		attr.Prune(at)
		res.backfilled += p.backfilled
		for b, d := range p.buckets {
			if b.group != 1 {
				continue
			}
			off := int(b.minute - base)
			c := res.perMinute[off]
			c.strong += d.bytes
			c.ambiguous += d.ambiguousBytes
			res.perMinute[off] = c
			res.addrs[off] = max(res.addrs[off], d.ambiguousAddrs)
		}
	}
	return res
}

func one(counter uint64) map[uint16]uint64 { return map[uint16]uint64{1000: counter} }

func TestLateAnswersBackfillTheirOriginalMinutes(t *testing.T) {
	const window = 15 * time.Minute
	tests := []struct {
		name     string
		maxFlows int
		steps    []lateStep
		want     map[int]counted
		addrs    map[int]int
		// backfilled, pending flows and dropped flows at the end.
		backfilled int64
		pending    int
		dropped    int
	}{
		{
			name: "short flow seen once while unknown, answer one poll later",
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: one(50_000)}, // spread over 0:30-1:30
				{minute: 2, counters: one(50_000), answers: []string{"reddit"}, queriedAt: 0},
			},
			want:       map[int]counted{0: {strong: 25_000}, 1: {strong: 25_000}},
			backfilled: 50_000,
		},
		{
			name: "answer two polls later, after the flow left conntrack",
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: one(50_000)},
				{minute: 2},
				{minute: 3, answers: []string{"reddit"}, queriedAt: 0},
			},
			want:       map[int]counted{0: {strong: 25_000}, 1: {strong: 25_000}},
			backfilled: 50_000,
		},
		{
			name: "a live flow is charged late and keeps counting",
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: one(60_000)},
				{minute: 2, counters: one(120_000)},
				{minute: 3, counters: one(180_000), answers: []string{"reddit"}, queriedAt: 0},
				{minute: 4, counters: one(240_000)},
			},
			want: map[int]counted{
				0: {strong: 30_000}, 1: {strong: 60_000}, 2: {strong: 60_000}, 3: {strong: 60_000}, 4: {strong: 30_000},
			},
			backfilled: 120_000,
		},
		{
			name: "a vanished flow still counts inside the window",
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: one(50_000)},
				{minute: 2},
				// The lookup uses the flow's first-seen time: the answer's
				// 15 min hold has passed by now, but not at minute 1.
				{minute: 15, answers: []string{"reddit"}, queriedAt: 0},
			},
			want:       map[int]counted{0: {strong: 25_000}, 1: {strong: 25_000}},
			backfilled: 50_000,
		},
		{
			name: "a vanished flow is forgotten after the window",
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: one(50_000)},
				{minute: 2},
				{minute: 17, answers: []string{"reddit"}, queriedAt: 0},
			},
			want: map[int]counted{},
		},
		{
			name: "the window drops only the minutes that are too old",
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: one(50_000)},
				{minute: 16, counters: one(100_000)}, // more than 3 intervals: a new baseline, no delta
				{minute: 17, counters: one(160_000), answers: []string{"reddit"}, queriedAt: 16},
			},
			// Minutes 0 and 1 are older than 15 min at minute 17; the
			// current delta still counts.
			want: map[int]counted{16: {strong: 30_000}, 17: {strong: 30_000}},
		},
		{
			name: "an ambiguous late answer charges ambiguous bytes",
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: one(50_000)},
				{minute: 2, answers: []string{"reddit", "other"}, queriedAt: 0},
			},
			want:       map[int]counted{0: {ambiguous: 25_000}, 1: {ambiguous: 25_000}},
			addrs:      map[int]int{0: 1, 1: 1},
			backfilled: 50_000,
		},
		{
			name: "no answer ever: nothing counts and the entry expires",
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: one(50_000)},
				{minute: 2},
				{minute: 20},
			},
			want: map[int]counted{},
		},
		{
			name:     "a full table drops flows and counts them",
			maxFlows: 1,
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: map[uint16]uint64{1000: 50_000, 1001: 70_000}},
				{minute: 2, counters: map[uint16]uint64{1000: 50_000, 1001: 70_000}, answers: []string{"reddit"}, queriedAt: 0},
			},
			want:       map[int]counted{0: {strong: 25_000}, 1: {strong: 25_000}},
			backfilled: 50_000,
			dropped:    1,
		},
		{
			name: "a flow still waiting is reported as pending",
			steps: []lateStep{
				{minute: 0},
				{minute: 1, counters: one(50_000)},
				{minute: 2},
			},
			want:    map[int]counted{},
			pending: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			maxFlows := tt.maxFlows
			if maxFlows == 0 {
				maxFlows = 100
			}
			got := runLate(t, window, maxFlows, tt.steps)
			for m, c := range got.perMinute {
				if c != tt.want[m] {
					t.Errorf("minute %d charged %+v, want %+v", m, c, tt.want[m])
				}
			}
			for m, c := range tt.want {
				if _, ok := got.perMinute[m]; !ok {
					t.Errorf("minute %d charged nothing, want %+v", m, c)
				}
			}
			for m, n := range tt.addrs {
				if got.addrs[m] != n {
					t.Errorf("minute %d ambiguous addrs = %d, want %d", m, got.addrs[m], n)
				}
			}
			if got.backfilled != tt.backfilled || got.pending.len() != tt.pending || got.pending.dropped != tt.dropped {
				t.Errorf("backfilled %d pending %d dropped %d, want %d %d %d",
					got.backfilled, got.pending.len(), got.pending.dropped, tt.backfilled, tt.pending, tt.dropped)
			}
		})
	}
}

func TestBackfillOffKeepsNothing(t *testing.T) {
	got := runLate(t, 0, 100, []lateStep{
		{minute: 0},
		{minute: 1, counters: one(50_000)},
		{minute: 2, counters: one(50_000), answers: []string{"reddit"}, queriedAt: 0},
	})
	if len(got.perMinute) != 0 || got.pending.len() != 0 || got.pending.dropped != 0 {
		t.Fatalf("backfill off: %+v", got)
	}
}

func TestLocalDestinationsAreIgnored(t *testing.T) {
	s := settings()
	s.LocalNets = append(s.ClientNets, netip.MustParsePrefix("192.0.2.1/32"))
	ft := flows.New[attribution.Result](3 * time.Minute)
	attr := attribution.New(15*time.Minute, 1000)
	pending := newPendingFlows(15*time.Minute, 100)
	src := netip.MustParseAddr(phoneIP)
	flow := func(dst string, port uint16, bytes uint64) netdata.Flow {
		return netdata.Flow{Key: netdata.FlowKey{Proto: "udp", Src: src, Dst: netip.MustParseAddr(dst), SPort: port, DPort: 53}, ReplyBytes: bytes}
	}
	for i, n := range []uint64{100, 200} {
		p := newPollState(nil, s, nil)
		u := p.ingestFlows([]netdata.Flow{
			flow("10.20.0.1", 40000+uint16(i), n),  // the router's DNS, inside the client network
			flow("10.20.0.30", 40100+uint16(i), n), // LAN to LAN
			flow("192.0.2.1", 40200+uint16(i), n),  // networks.local
			flow(fastly, 40300+uint16(i), n),
		}, t0.Add(time.Duration(i)*time.Minute), ft, attr, nil, pending)
		if u.Flows != 1 || (i == 1 && u.NewFlows != 1) {
			t.Fatalf("poll %d: flows %d new %d, want only the external flow", i, u.Flows, u.NewFlows)
		}
	}
	if ft.Len() != 1 || pending.len() != 1 {
		t.Fatalf("tracked %d, pending %d", ft.Len(), pending.len())
	}
}

// Backfilled minutes and the charges they cause must be re-derived by the
// recompute after every poll.
func TestBackfillWindowStaysInsideTheRecomputeWindow(t *testing.T) {
	const maxSpread = 3 * 2 * time.Minute // three intervals of the longest poll interval
	const maxGapBridge = 30 * time.Minute
	if config.MaxBackfillWindow+maxSpread+maxGapBridge >= recomputeWindow*time.Minute {
		t.Fatalf("backfill window %s does not fit the %d min recompute window", config.MaxBackfillWindow, recomputeWindow)
	}
}
