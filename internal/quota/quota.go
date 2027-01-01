// Package quota evaluates a group's quota over a person's charged minutes
// and wins: the current state and the blocks it would have started. It is
// the only place that knows the rule: a person is blocked once the charged
// minutes reach the allowance, which is the limit plus the earned minutes.
package quota

import (
	"slices"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// Win is a won practice game: it raises the allowance by Minutes, in the
// current day (daily) or for one window (rolling).
type Win struct {
	At      domain.Minute
	Minutes int
}

// Block is a would-be block over [Start, End). A win ends it early.
type Block struct {
	Start domain.Minute
	End   domain.Minute
	// UsedMin is the usage that triggered the block (the allowance then).
	UsedMin int
}

// State is the quota situation at one minute.
type State struct {
	Model domain.QuotaModel
	// LimitMin is the configured limit, without earned minutes.
	LimitMin int
	// EarnedMin is what the wins that count now add to the limit.
	EarnedMin int
	// UsedMin is the charged minutes in the current day (daily) or window
	// (rolling). Minutes inside a would-be rolling block are not counted,
	// because an enforced block would have prevented them. Minutes inside a
	// daily block count until a win ends it, which forgives them, so that
	// they do not use up the minutes it earned.
	UsedMin int
	// RemainingMin is what is left of the allowance.
	RemainingMin int
	Blocked      bool
	// BlockedSince and BlockedUntil are set when Blocked: the block is
	// [BlockedSince, BlockedUntil).
	BlockedSince domain.Minute
	BlockedUntil domain.Minute
	// WindowStart is the start of the current day (daily) or of the
	// counted window (rolling).
	WindowStart domain.Minute
	// NextReset is the next daily reset; zero for rolling.
	NextReset domain.Minute
}

// AllowanceMin is the minutes that can be charged before a block.
func (s State) AllowanceMin() int { return s.LimitMin + s.EarnedMin }

// LimitUsed reports whether the configured limit is used up, also while
// earned minutes are left.
func (s State) LimitUsed() bool { return s.UsedMin >= s.LimitMin }

// Evaluation is the state at now and the blocks that started in the
// evaluated span.
type Evaluation struct {
	State  State
	Blocks []Block
}

// Evaluate replays charged minutes (sorted, unique) and wins (sorted) from
// minute from up to and including now. A win counts before a charged minute
// of the same time. Daily quotas use loc for the reset time and start at
// the beginning of the day that contains from. A rolling quota's history
// before from is ignored, so from should leave room for earlier blocks
// (the caller uses a fixed horizon).
func Evaluate(q domain.Quota, loc *time.Location, charged []domain.Minute, wins []Win, from, now domain.Minute) Evaluation {
	if q.Model == domain.QuotaDaily {
		from = domain.MinuteOf(periodAt(q.ResetAt, loc, from.Time()).start)
	}
	in := make([]domain.Minute, 0, len(charged))
	for _, m := range charged {
		if m >= from && m <= now {
			in = append(in, m)
		}
	}
	won := make([]Win, 0, len(wins))
	for _, w := range wins {
		if w.At >= from && w.At <= now {
			won = append(won, w)
		}
	}
	if q.Model == domain.QuotaRolling {
		return rolling(q, in, won, now)
	}
	return daily(q, loc, in, won, from, now)
}

// replay calls win and charge in the order of time, wins first.
func replay(charged []domain.Minute, wins []Win, win func(Win), charge func(domain.Minute)) {
	for _, m := range charged {
		for len(wins) > 0 && wins[0].At <= m {
			win(wins[0])
			wins = wins[1:]
		}
		charge(m)
	}
	for _, w := range wins {
		win(w)
	}
}

// endBlock ends the last block at a win; one that had not begun is dropped.
func endBlock(blocks []Block, at domain.Minute) []Block {
	last := len(blocks) - 1
	if blocks[last].Start >= at {
		return blocks[:last]
	}
	blocks[last].End = at
	return blocks
}

// DayStart returns the start of the daily quota day that contains m.
func DayStart(reset domain.ClockTime, loc *time.Location, m domain.Minute) domain.Minute {
	return domain.MinuteOf(periodAt(reset, loc, m.Time()).start)
}

func rolling(q domain.Quota, charged []domain.Minute, wins []Win, now domain.Minute) Evaluation {
	var ev Evaluation
	// counted are the charged minutes since floor that may be in the
	// window. During a block they are kept, for a win that ends it.
	var counted []domain.Minute
	var floor domain.Minute
	blocked := false
	window := func(at domain.Minute) domain.Minute { return max(at-domain.Minute(q.WindowMin)+1, floor) }
	earned := func(at domain.Minute) int {
		n := 0
		for _, w := range wins {
			if w.At <= at && at < w.At+domain.Minute(q.WindowMin) {
				n += w.Minutes
			}
		}
		return n
	}
	// expire ends a block whose time is over; the window restarts then.
	expire := func(at domain.Minute) {
		if blocked && at >= ev.Blocks[len(ev.Blocks)-1].End {
			blocked, floor, counted = false, ev.Blocks[len(ev.Blocks)-1].End, nil
		}
	}
	replay(charged, wins, func(w Win) {
		expire(w.At)
		if blocked {
			blocked, ev.Blocks = false, endBlock(ev.Blocks, w.At)
		}
	}, func(m domain.Minute) {
		expire(m)
		if blocked {
			return // would not have happened under an enforced block
		}
		counted = append(dropBefore(counted, window(m)), m)
		if len(counted) >= q.LimitMin+earned(m) {
			blocked = true
			ev.Blocks = append(ev.Blocks, Block{Start: m + 1, End: m + 1 + domain.Minute(q.BlockMin), UsedMin: len(counted)})
		}
	})
	expire(now)
	st := State{Model: domain.QuotaRolling, LimitMin: q.LimitMin, EarnedMin: earned(now)}
	if blocked {
		b := ev.Blocks[len(ev.Blocks)-1]
		st.Blocked, st.BlockedSince, st.BlockedUntil, st.UsedMin = true, b.Start, b.End, b.UsedMin
		st.WindowStart = b.Start
	} else {
		st.WindowStart = window(now)
		st.UsedMin = len(dropBefore(counted, st.WindowStart))
		st.RemainingMin = max(st.AllowanceMin()-st.UsedMin, 0)
	}
	ev.State = st
	return ev
}

func dropBefore(ms []domain.Minute, lo domain.Minute) []domain.Minute {
	i := 0
	for i < len(ms) && ms[i] < lo {
		i++
	}
	return ms[i:]
}

func daily(q domain.Quota, loc *time.Location, charged []domain.Minute, wins []Win, from, now domain.Minute) Evaluation {
	var ev Evaluation
	for p := periodAt(q.ResetAt, loc, from.Time()); ; p = p.next() {
		end := domain.MinuteOf(p.end)
		i, _ := slices.BinarySearch(charged, end)
		j, _ := slices.BinarySearchFunc(wins, end, func(w Win, m domain.Minute) int { return int(w.At - m) })
		st, blocks := day(q.LimitMin, domain.MinuteOf(p.start), end, charged[:i], wins[:j])
		charged, wins = charged[i:], wins[j:]
		ev.Blocks = append(ev.Blocks, blocks...)
		if now < end {
			ev.State = st
			return ev
		}
	}
}

// day evaluates the charged minutes and wins of one daily quota day.
func day(limit int, start, end domain.Minute, charged []domain.Minute, wins []Win) (State, []Block) {
	var blocks []Block
	st := State{Model: domain.QuotaDaily, LimitMin: limit, WindowStart: start, NextReset: end}
	replay(charged, wins, func(w Win) {
		if st.Blocked {
			blocks = endBlock(blocks, w.At)
			st.Blocked, st.UsedMin = false, st.AllowanceMin()
		}
		st.EarnedMin += w.Minutes
	}, func(m domain.Minute) {
		st.UsedMin++
		if !st.Blocked && st.UsedMin >= st.AllowanceMin() {
			st.Blocked, st.BlockedSince = true, m+1
			blocks = append(blocks, Block{Start: m + 1, End: end, UsedMin: st.UsedMin})
		}
	})
	st.RemainingMin = max(st.AllowanceMin()-st.UsedMin, 0)
	if st.Blocked {
		st.BlockedUntil = end
	} else {
		st.BlockedSince = 0
	}
	// The last minute of the day can use up the allowance, but not block.
	if n := len(blocks); n > 0 && blocks[n-1].Start >= end {
		blocks = blocks[:n-1]
	}
	return st, blocks
}

// period is one quota day, identified by the local calendar date on which
// it starts, so consecutive periods tile exactly across DST changes.
type period struct {
	reset      domain.ClockTime
	loc        *time.Location
	y          int
	m          time.Month
	d          int
	start, end time.Time
}

func newPeriod(reset domain.ClockTime, loc *time.Location, y int, m time.Month, d int) period {
	at := func(dd int) time.Time { return time.Date(y, m, dd, reset.Hour(), reset.Min(), 0, 0, loc) }
	return period{reset: reset, loc: loc, y: y, m: m, d: d, start: at(d), end: at(d + 1)}
}

// periodAt returns the period containing t.
func periodAt(reset domain.ClockTime, loc *time.Location, t time.Time) period {
	y, m, d := t.In(loc).Date()
	p := newPeriod(reset, loc, y, m, d)
	if p.start.After(t) {
		p = newPeriod(reset, loc, y, m, d-1)
	}
	return p
}

func (p period) next() period { return newPeriod(p.reset, p.loc, p.y, p.m, p.d+1) }
