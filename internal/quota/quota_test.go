package quota

import (
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func at(loc *time.Location, y int, mo time.Month, d, h, mi int) domain.Minute {
	return domain.MinuteOf(time.Date(y, mo, d, h, mi, 0, 0, loc))
}

// run returns n consecutive minutes starting at m.
func run(m domain.Minute, n int) []domain.Minute {
	out := make([]domain.Minute, n)
	for i := range out {
		out[i] = m.Add(i)
	}
	return out
}

func TestDailyBlocksUntilReset(t *testing.T) {
	loc := mustLoc(t, "Europe/Berlin")
	q := domain.Quota{Model: domain.QuotaDaily, LimitMin: 30, ResetAt: 4 * 60}
	start := at(loc, 2026, 12, 21, 20, 0)
	charged := run(start, 45) // 20:00-20:44, limit reached at 20:29

	ev := Evaluate(q, loc, charged, nil, at(loc, 2026, 12, 21, 12, 0), at(loc, 2026, 12, 21, 21, 0))
	if len(ev.Blocks) != 1 {
		t.Fatalf("blocks = %+v", ev.Blocks)
	}
	b := ev.Blocks[0]
	if b.Start != at(loc, 2026, 12, 21, 20, 30) || b.End != at(loc, 2026, 12, 22, 4, 0) || b.UsedMin != 30 {
		t.Errorf("block = %+v", b)
	}
	st := ev.State
	if !st.Blocked || st.BlockedSince != b.Start || st.BlockedUntil != b.End || st.UsedMin != 45 || st.RemainingMin != 0 {
		t.Errorf("state = %+v", st)
	}
	if st.WindowStart != at(loc, 2026, 12, 21, 4, 0) || st.NextReset != b.End {
		t.Errorf("window = %+v", st)
	}

	// Before the limit: not blocked, remaining counts down.
	ev = Evaluate(q, loc, charged, nil, at(loc, 2026, 12, 21, 12, 0), at(loc, 2026, 12, 21, 20, 9))
	if ev.State.Blocked || ev.State.UsedMin != 10 || ev.State.RemainingMin != 20 || len(ev.Blocks) != 0 {
		t.Errorf("early state = %+v blocks %+v", ev.State, ev.Blocks)
	}

	// After the reset the day starts again.
	ev = Evaluate(q, loc, charged, nil, at(loc, 2026, 12, 21, 12, 0), at(loc, 2026, 12, 22, 4, 0))
	if ev.State.Blocked || ev.State.UsedMin != 0 || len(ev.Blocks) != 1 {
		t.Errorf("next day state = %+v blocks %d", ev.State, len(ev.Blocks))
	}
}

func TestDailyMinutesBeforeResetBelongToThePreviousDay(t *testing.T) {
	loc := mustLoc(t, "Europe/Berlin")
	q := domain.Quota{Model: domain.QuotaDaily, LimitMin: 20, ResetAt: 4 * 60}
	charged := append(run(at(loc, 2026, 12, 22, 3, 50), 10), run(at(loc, 2026, 12, 22, 4, 0), 15)...)
	ev := Evaluate(q, loc, charged, nil, at(loc, 2026, 12, 22, 3, 0), at(loc, 2026, 12, 22, 4, 30))
	if ev.State.UsedMin != 15 || ev.State.Blocked || len(ev.Blocks) != 0 {
		t.Fatalf("state = %+v blocks %+v", ev.State, ev.Blocks)
	}
}

func TestDailyFromMidDayCountsTheWholeDay(t *testing.T) {
	loc := time.UTC
	q := domain.Quota{Model: domain.QuotaDaily, LimitMin: 20, ResetAt: 0}
	charged := run(at(loc, 2026, 12, 21, 8, 0), 25)
	ev := Evaluate(q, loc, charged, nil, at(loc, 2026, 12, 21, 8, 10), at(loc, 2026, 12, 21, 9, 0))
	if ev.State.UsedMin != 25 || len(ev.Blocks) != 1 || ev.Blocks[0].Start != at(loc, 2026, 12, 21, 8, 20) {
		t.Fatalf("state = %+v blocks %+v", ev.State, ev.Blocks)
	}
}

func TestDailyResetAcrossDST(t *testing.T) {
	loc := mustLoc(t, "Europe/Berlin")
	q := domain.Quota{Model: domain.QuotaDaily, LimitMin: 10, ResetAt: 4 * 60}

	// Spring forward (2026-03-29 02:00 -> 03:00): the day from 03-28 04:00
	// to 03-29 04:00 is 23 hours long; the block still ends at 04:00 local.
	charged := run(at(loc, 2026, 3, 29, 1, 0), 10)
	ev := Evaluate(q, loc, charged, nil, at(loc, 2026, 3, 28, 12, 0), at(loc, 2026, 3, 29, 3, 30))
	if len(ev.Blocks) != 1 {
		t.Fatalf("blocks = %+v", ev.Blocks)
	}
	end := ev.Blocks[0].End
	if end.Time().In(loc).Hour() != 4 || end.Time() != time.Date(2026, 3, 29, 2, 0, 0, 0, time.UTC) {
		t.Errorf("block ends %v", end.Time().In(loc))
	}
	if got := ev.State.NextReset - ev.State.WindowStart; got != 23*60 {
		t.Errorf("spring-forward day is %d minutes", got)
	}

	// Fall back (2026-10-25 03:00 -> 02:00): the day is 25 hours long.
	ev = Evaluate(q, loc, nil, nil, at(loc, 2026, 10, 25, 0, 0), at(loc, 2026, 10, 25, 3, 30))
	if got := ev.State.NextReset - ev.State.WindowStart; got != 25*60 {
		t.Errorf("fall-back day is %d minutes", got)
	}
}

func TestDailyResetAtANonexistentLocalTime(t *testing.T) {
	loc := mustLoc(t, "Europe/Berlin")
	reset := domain.ClockTime(2*60 + 30) // 02:30 does not exist on 2026-03-29
	from := at(loc, 2026, 3, 27, 12, 0)
	p := periodAt(reset, loc, from.Time())
	for i := 0; i < 4; i++ {
		n := p.next()
		if !n.start.Equal(p.end) {
			t.Fatalf("periods do not tile: %v then %v", p.end, n.start)
		}
		if !p.end.After(p.start) {
			t.Fatalf("empty period %v-%v", p.start, p.end)
		}
		p = n
	}
	// Every minute belongs to exactly the period that contains it.
	for m := from; m < from.Add(4*24*60); m += 7 {
		pp := periodAt(reset, loc, m.Time())
		if m.Time().Before(pp.start) || !m.Time().Before(pp.end) {
			t.Fatalf("minute %v outside its period %v-%v", m.Time(), pp.start, pp.end)
		}
	}
}

func TestRolling(t *testing.T) {
	q := domain.Quota{Model: domain.QuotaRolling, LimitMin: 3, WindowMin: 10, BlockMin: 5}
	const b = domain.Minute(29_000_000)
	tests := []struct {
		name        string
		charged     []domain.Minute
		now         domain.Minute
		wantBlocks  []Block
		wantBlocked bool
		wantUntil   domain.Minute
		wantUsed    int
		wantStart   domain.Minute
	}{
		{
			name:     "under the limit",
			charged:  []domain.Minute{b, b + 1},
			now:      b + 2,
			wantUsed: 2, wantStart: b - 7,
		},
		{
			name:        "limit reached starts a block",
			charged:     []domain.Minute{b, b + 1, b + 2},
			now:         b + 3,
			wantBlocks:  []Block{{Start: b + 3, End: b + 8, UsedMin: 3}},
			wantBlocked: true, wantUntil: b + 8, wantUsed: 3, wantStart: b + 3,
		},
		{
			name:     "minutes slide out of the window",
			charged:  []domain.Minute{b, b + 1, b + 15},
			now:      b + 15,
			wantUsed: 1, wantStart: b + 6,
		},
		{
			name: "window restarts at the block end; minutes during the block are ignored",
			charged: []domain.Minute{
				b, b + 1, b + 2, // block [3, 8)
				b + 3, b + 4, b + 5, b + 6, b + 7, // ignored: blocked
				b + 8, b + 9, // new window from 8
			},
			now:        b + 9,
			wantBlocks: []Block{{Start: b + 3, End: b + 8, UsedMin: 3}},
			wantUsed:   2, wantStart: b + 8,
		},
		{
			name: "earlier minutes do not re-block right after the block ends",
			// Without the restart rule, minutes 0-2 would still be inside the
			// 10-minute window at minute 8 and one more minute would block.
			charged:    []domain.Minute{b, b + 1, b + 2, b + 8},
			now:        b + 8,
			wantBlocks: []Block{{Start: b + 3, End: b + 8, UsedMin: 3}},
			wantUsed:   1, wantStart: b + 8,
		},
		{
			name:        "a second block after the restart",
			charged:     []domain.Minute{b, b + 1, b + 2, b + 8, b + 9, b + 10},
			now:         b + 12,
			wantBlocks:  []Block{{Start: b + 3, End: b + 8, UsedMin: 3}, {Start: b + 11, End: b + 16, UsedMin: 3}},
			wantBlocked: true, wantUntil: b + 16, wantUsed: 3, wantStart: b + 11,
		},
		{
			name:     "minutes after now are ignored",
			charged:  []domain.Minute{b, b + 1, b + 2},
			now:      b + 1,
			wantUsed: 2, wantStart: b - 8,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ev := Evaluate(q, time.UTC, tt.charged, nil, b-60, tt.now)
			if len(ev.Blocks) != len(tt.wantBlocks) {
				t.Fatalf("blocks = %+v, want %+v", ev.Blocks, tt.wantBlocks)
			}
			for i := range tt.wantBlocks {
				if ev.Blocks[i] != tt.wantBlocks[i] {
					t.Errorf("block %d = %+v, want %+v", i, ev.Blocks[i], tt.wantBlocks[i])
				}
			}
			st := ev.State
			if st.Blocked != tt.wantBlocked || st.BlockedUntil != tt.wantUntil || st.UsedMin != tt.wantUsed || st.WindowStart != tt.wantStart {
				t.Errorf("state = %+v", st)
			}
			if st.RemainingMin != max(q.LimitMin-tt.wantUsed, 0) || st.NextReset != 0 || st.Model != domain.QuotaRolling {
				t.Errorf("state = %+v", st)
			}
			if st.Blocked && st.BlockedSince != ev.Blocks[len(ev.Blocks)-1].Start {
				t.Errorf("blocked since %v, want the last block's start", st.BlockedSince)
			}
		})
	}
}
