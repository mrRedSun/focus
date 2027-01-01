package quota

import (
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// The worked example: 30 minutes a day, reset at 04:00, all used from 20:00
// to 20:29, so blocked from 20:30.
func TestDailyWinsRaiseTheAllowance(t *testing.T) {
	loc := mustLoc(t, "Europe/Berlin")
	q := domain.Quota{Model: domain.QuotaDaily, LimitMin: 30, ResetAt: 4 * 60}
	evening := func(h, m int) domain.Minute { return at(loc, 2026, 12, 21, h, m) }
	reset := at(loc, 2026, 12, 22, 4, 0)
	limit := run(evening(20, 0), 30)
	tests := []struct {
		name        string
		charged     []domain.Minute
		wins        []Win
		now         domain.Minute
		wantUsed    int
		wantEarned  int
		wantLeft    int
		wantBlocked bool
		wantBlocks  []Block
	}{
		{
			name: "a win ends the block", charged: limit, wins: []Win{{evening(20, 40), 4}}, now: evening(20, 40),
			wantUsed: 30, wantEarned: 4, wantLeft: 4,
			wantBlocks: []Block{{evening(20, 30), evening(20, 40), 30}},
		},
		{
			name: "no time limit on unused minutes", charged: limit, wins: []Win{{evening(20, 40), 4}}, now: evening(21, 40),
			wantUsed: 30, wantEarned: 4, wantLeft: 4,
			wantBlocks: []Block{{evening(20, 30), evening(20, 40), 30}},
		},
		{
			name: "one minute before the earned ones are used", charged: slices.Concat(limit, run(evening(22, 0), 3)),
			wins: []Win{{evening(20, 40), 4}}, now: evening(23, 0), wantUsed: 33, wantEarned: 4, wantLeft: 1,
			wantBlocks: []Block{{evening(20, 30), evening(20, 40), 30}},
		},
		{
			name: "blocked again once they are used", charged: slices.Concat(limit, run(evening(22, 0), 4)),
			wins: []Win{{evening(20, 40), 4}}, now: evening(23, 0), wantUsed: 34, wantEarned: 4, wantBlocked: true,
			wantBlocks: []Block{{evening(20, 30), evening(20, 40), 30}, {evening(22, 4), reset, 34}},
		},
		{
			name: "two wins add up", charged: limit, wins: []Win{{evening(20, 40), 1}, {evening(20, 45), 3}}, now: evening(20, 50),
			wantUsed: 30, wantEarned: 4, wantLeft: 4,
			wantBlocks: []Block{{evening(20, 30), evening(20, 40), 30}},
		},
		{
			name: "a win between two blocks ends the second", charged: slices.Concat(limit, run(evening(21, 0), 1)),
			wins: []Win{{evening(20, 40), 1}, {evening(21, 10), 3}}, now: evening(21, 30), wantUsed: 31, wantEarned: 4, wantLeft: 3,
			wantBlocks: []Block{{evening(20, 30), evening(20, 40), 30}, {evening(21, 1), evening(21, 10), 31}},
		},
		{
			// The block starts a little late on the router, so a few minutes
			// are charged past the limit. They must not eat the earned ones.
			name: "minutes charged during the block do not use up a later win", charged: run(evening(20, 0), 35),
			wins: []Win{{evening(20, 40), 1}}, now: evening(20, 41), wantUsed: 30, wantEarned: 1, wantLeft: 1,
			wantBlocks: []Block{{evening(20, 30), evening(20, 40), 30}},
		},
		{
			name: "a win in the minute that reaches the limit counts first", charged: limit,
			wins: []Win{{evening(20, 29), 4}}, now: evening(20, 50), wantUsed: 30, wantEarned: 4, wantLeft: 4,
		},
		{
			name: "a win after now is ignored", charged: limit, wins: []Win{{evening(20, 40), 4}}, now: evening(20, 39),
			wantUsed: 30, wantBlocked: true, wantBlocks: []Block{{evening(20, 30), reset, 30}},
		},
		{
			name: "after the reset only the limit is left", charged: limit, wins: []Win{{evening(20, 40), 4}}, now: reset,
			wantLeft: 30, wantBlocks: []Block{{evening(20, 30), evening(20, 40), 30}},
		},
		{
			name: "a win just before the reset does not reach into the next day", charged: slices.Concat(limit, run(reset, 30)),
			wins: []Win{{reset - 1, 5}}, now: reset + 40, wantUsed: 30, wantBlocked: true,
			wantBlocks: []Block{{evening(20, 30), reset - 1, 30}, {reset + 30, at(loc, 2026, 12, 23, 4, 0), 30}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ev := Evaluate(q, loc, tt.charged, tt.wins, evening(12, 0), tt.now)
			st := ev.State
			if st.LimitMin != 30 || st.UsedMin != tt.wantUsed || st.EarnedMin != tt.wantEarned || st.RemainingMin != tt.wantLeft || st.Blocked != tt.wantBlocked {
				t.Errorf("state = %+v", st)
			}
			if !slices.Equal(ev.Blocks, tt.wantBlocks) {
				t.Errorf("blocks = %+v, want %+v", ev.Blocks, tt.wantBlocks)
			}
			if st.Blocked && st.BlockedSince != ev.Blocks[len(ev.Blocks)-1].Start {
				t.Errorf("blocked since %v, want the last block's start", st.BlockedSince)
			}
		})
	}
}

// However usage and wins fall, a win is worth exactly its minutes: that many
// more minutes can be charged before the next block, no more and no fewer.
func TestDailyAWinIsWorthItsMinutes(t *testing.T) {
	q := domain.Quota{Model: domain.QuotaDaily, LimitMin: 10}
	start := at(time.UTC, 2026, 12, 21, 8, 0)
	for over := range 8 {
		for earned := 2; earned <= 5; earned++ {
			won := start.Add(10 + over)
			charged := run(start, 10+over+earned)
			ev := Evaluate(q, time.UTC, charged, []Win{{won, earned}}, start, won.Add(earned-2))
			if ev.State.Blocked || ev.State.RemainingMin != 1 {
				t.Fatalf("over %d, earned %d, one left: %+v", over, earned, ev.State)
			}
			ev = Evaluate(q, time.UTC, charged, []Win{{won, earned}}, start, won.Add(earned-1))
			if !ev.State.Blocked {
				t.Fatalf("over %d, earned %d, all used: %+v", over, earned, ev.State)
			}
		}
	}
}

func TestRollingWins(t *testing.T) {
	q := domain.Quota{Model: domain.QuotaRolling, LimitMin: 3, WindowMin: 10, BlockMin: 5}
	const b = domain.Minute(29_000_000)
	full := []domain.Minute{b, b + 1, b + 2} // block [3, 8)
	tests := []struct {
		name        string
		charged     []domain.Minute
		wins        []Win
		now         domain.Minute
		wantUsed    int
		wantEarned  int
		wantBlocked bool
		wantBlocks  []Block
	}{
		{
			name: "a win ends the block and the window goes on", charged: full, wins: []Win{{b + 4, 2}}, now: b + 5,
			wantUsed: 3, wantEarned: 2, wantBlocks: []Block{{b + 3, b + 4, 3}},
		},
		{
			name: "blocked again once the earned minutes are used", charged: append(slices.Clone(full), b+5, b+6), wins: []Win{{b + 4, 2}}, now: b + 7,
			wantUsed: 5, wantEarned: 2, wantBlocked: true, wantBlocks: []Block{{b + 3, b + 4, 3}, {b + 7, b + 12, 5}},
		},
		{
			name: "the raise ends a window after the win", charged: append(slices.Clone(full), b+14, b+15, b+16), wins: []Win{{b + 4, 2}}, now: b + 17,
			wantUsed: 3, wantBlocked: true, wantBlocks: []Block{{b + 3, b + 4, 3}, {b + 17, b + 22, 3}},
		},
		{
			name: "a win after the block's own end keeps the restarted window", charged: append(slices.Clone(full), b+9), wins: []Win{{b + 8, 2}}, now: b + 9,
			wantUsed: 1, wantEarned: 2, wantBlocks: []Block{{b + 3, b + 8, 3}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ev := Evaluate(q, time.UTC, tt.charged, tt.wins, b-60, tt.now)
			st := ev.State
			if st.UsedMin != tt.wantUsed || st.EarnedMin != tt.wantEarned || st.Blocked != tt.wantBlocked || st.RemainingMin != 3+tt.wantEarned-tt.wantUsed {
				t.Errorf("state = %+v", st)
			}
			if !slices.Equal(ev.Blocks, tt.wantBlocks) {
				t.Errorf("blocks = %+v, want %+v", ev.Blocks, tt.wantBlocks)
			}
		})
	}
}
