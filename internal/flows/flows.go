// Package flows turns successive conntrack byte counters into per-flow
// download deltas and spreads them over the minutes between two polls.
package flows

import (
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/netdata"
)

// Delta is the reply-direction bytes a flow downloaded since the last poll.
type Delta struct {
	Key   netdata.FlowKey
	Bytes uint64
	// New is true when the flow was not seen at the last poll (or its
	// counter went backwards, meaning the tuple was reused).
	New bool
}

// Update is the result of one poll.
type Update struct {
	// Since is the previous poll time; deltas cover (Since, now].
	Since    time.Time
	Deltas   []Delta
	Flows    int
	NewFlows int
	// Baseline is true when no deltas could be computed: the first poll,
	// or the previous poll is older than the maximum gap.
	Baseline bool
}

// Tracker remembers each flow's last counter. It is not safe for
// concurrent use; the collector owns it.
type Tracker struct {
	maxGap   time.Duration
	prev     map[netdata.FlowKey]uint64
	lastPoll time.Time
}

// New returns a tracker that starts a fresh baseline when polls are more
// than maxGap apart, instead of charging a long gap's bytes at once.
func New(maxGap time.Duration) *Tracker {
	return &Tracker{maxGap: maxGap, prev: map[netdata.FlowKey]uint64{}}
}

// Update records the current flows and returns the deltas since the last
// poll. Flows that ended between two polls are not seen (a known gap).
func (t *Tracker) Update(current []netdata.Flow, now time.Time) Update {
	u := Update{Since: t.lastPoll, Flows: len(current)}
	gap := now.Sub(t.lastPoll)
	u.Baseline = t.lastPoll.IsZero() || gap <= 0 || gap > t.maxGap
	next := make(map[netdata.FlowKey]uint64, len(current))
	for _, f := range current {
		next[f.Key] = f.ReplyBytes
		if u.Baseline {
			continue
		}
		prev, seen := t.prev[f.Key]
		d := Delta{Key: f.Key, Bytes: f.ReplyBytes - prev}
		if !seen || f.ReplyBytes < prev {
			d = Delta{Key: f.Key, Bytes: f.ReplyBytes, New: true}
			u.NewFlows++
		}
		if d.Bytes > 0 {
			u.Deltas = append(u.Deltas, d)
		}
	}
	t.prev = next
	t.lastPoll = now
	return u
}

// MinuteBytes is a share of a delta that falls into one minute.
type MinuteBytes struct {
	Minute domain.Minute
	Bytes  uint64
}

// Spread splits bytes over the minutes of (from, to] in proportion to the
// overlap of each minute with the interval. The shares add up to bytes.
func Spread(bytes uint64, from, to time.Time) []MinuteBytes {
	if bytes == 0 {
		return nil
	}
	total := to.Sub(from)
	if total <= 0 {
		return []MinuteBytes{{Minute: domain.MinuteOf(to), Bytes: bytes}}
	}
	var out []MinuteBytes
	var given uint64
	for m := domain.MinuteOf(from); m.Time().Before(to); m++ {
		start, end := maxTime(m.Time(), from), minTime(m.Add(1).Time(), to)
		share := uint64(float64(bytes) * float64(end.Sub(start)) / float64(total))
		if m.Add(1).Time().Before(to) {
			given += share
		} else {
			share = bytes - given // the last minute takes the rounding rest
		}
		if share > 0 {
			out = append(out, MinuteBytes{Minute: m, Bytes: share})
		}
	}
	return out
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
