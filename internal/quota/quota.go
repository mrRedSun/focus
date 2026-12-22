// Package quota evaluates a group's quota over a person's charged minutes:
// the current state and the blocks it would have started.
package quota

import (
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// Block is a would-be block over [Start, End).
type Block struct {
	Start domain.Minute
	End   domain.Minute
	// UsedMin is the usage that triggered the block (the limit).
	UsedMin int
}

// State is the quota situation at one minute.
type State struct {
	Model    domain.QuotaModel
	LimitMin int
	// UsedMin is the charged minutes in the current day (daily) or window
	// (rolling). Minutes inside a would-be rolling block are not counted,
	// because an enforced block would have prevented them.
	UsedMin      int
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

// Evaluation is the state at now and the blocks that started in the
// evaluated span.
type Evaluation struct {
	State  State
	Blocks []Block
}

// Evaluate replays charged minutes (sorted, unique) from minute from up to
// and including now. Daily quotas use loc for the reset time and start at
// the beginning of the day that contains from. A rolling quota's history
// before from is ignored, so from should leave room for earlier blocks
// (the caller uses a fixed horizon).
func Evaluate(q domain.Quota, loc *time.Location, charged []domain.Minute, from, now domain.Minute) Evaluation {
	if q.Model == domain.QuotaDaily {
		from = domain.MinuteOf(periodAt(q.ResetAt, loc, from.Time()).start)
	}
	in := make([]domain.Minute, 0, len(charged))
	for _, m := range charged {
		if m >= from && m <= now {
			in = append(in, m)
		}
	}
	if q.Model == domain.QuotaRolling {
		return rolling(q, in, now)
	}
	return daily(q, loc, in, from, now)
}

// DayStart returns the start of the daily quota day that contains m.
func DayStart(reset domain.ClockTime, loc *time.Location, m domain.Minute) domain.Minute {
	return domain.MinuteOf(periodAt(reset, loc, m.Time()).start)
}

func rolling(q domain.Quota, charged []domain.Minute, now domain.Minute) Evaluation {
	var ev Evaluation
	var counted []domain.Minute
	var floor, blockEnd domain.Minute
	haveBlock := false
	for _, m := range charged {
		if haveBlock && m < blockEnd {
			continue // would not have happened under an enforced block
		}
		lo := max(m-domain.Minute(q.WindowMin)+1, floor)
		counted = dropBefore(counted, lo)
		counted = append(counted, m)
		if len(counted) >= q.LimitMin {
			b := Block{Start: m + 1, End: m + 1 + domain.Minute(q.BlockMin), UsedMin: len(counted)}
			ev.Blocks = append(ev.Blocks, b)
			// The window restarts when the block ends.
			haveBlock, blockEnd, floor, counted = true, b.End, b.End, nil
		}
	}
	st := State{Model: domain.QuotaRolling, LimitMin: q.LimitMin}
	if haveBlock && now < blockEnd {
		st.Blocked, st.BlockedUntil, st.UsedMin = true, blockEnd, q.LimitMin
		st.WindowStart = ev.Blocks[len(ev.Blocks)-1].Start
		st.BlockedSince = st.WindowStart
	} else {
		st.WindowStart = max(now-domain.Minute(q.WindowMin)+1, floor)
		st.UsedMin = len(dropBefore(counted, st.WindowStart))
	}
	st.RemainingMin = max(q.LimitMin-st.UsedMin, 0)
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

func daily(q domain.Quota, loc *time.Location, charged []domain.Minute, from, now domain.Minute) Evaluation {
	var ev Evaluation
	p := periodAt(q.ResetAt, loc, from.Time())
	i := 0
	for {
		start, end := domain.MinuteOf(p.start), domain.MinuteOf(p.end)
		used := 0
		var since domain.Minute
		for ; i < len(charged) && charged[i] < end; i++ {
			if charged[i] < start {
				continue
			}
			used++
			if used == q.LimitMin {
				since = charged[i] + 1
				if since < end {
					ev.Blocks = append(ev.Blocks, Block{Start: since, End: end, UsedMin: used})
				}
			}
		}
		if now < end {
			st := State{
				Model: domain.QuotaDaily, LimitMin: q.LimitMin, UsedMin: used,
				WindowStart: start, NextReset: end,
			}
			st.RemainingMin = max(q.LimitMin-used, 0)
			if used >= q.LimitMin {
				st.Blocked, st.BlockedSince, st.BlockedUntil = true, since, end
			}
			ev.State = st
			return ev
		}
		p = p.next()
	}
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
