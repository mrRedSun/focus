// Package flows turns successive conntrack byte counters into per-flow
// download deltas and spreads them over the minutes between two polls.
package flows

import (
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/netdata"
)

// Delta is the reply-direction bytes a flow downloaded since the last poll.
type Delta[L any] struct {
	Key   netdata.FlowKey
	Bytes uint64
	// New is true when the flow was not seen at the last poll (or its
	// counter went backwards, meaning the tuple was reused).
	New bool
	// Label is what the caller stored for this flow with SetLabel; the
	// zero value for a new flow.
	Label L
}

// Update is the result of one poll.
type Update[L any] struct {
	// Since is the previous poll time; deltas cover (Since, now].
	Since    time.Time
	Deltas   []Delta[L]
	Flows    int
	NewFlows int
	// Baseline is true when no deltas could be computed: the first poll,
	// or the previous poll is older than the maximum gap.
	Baseline bool
}

// flowState is what the tracker keeps per live flow.
type flowState[L any] struct {
	bytes uint64
	label L
}

// Tracker remembers each flow's last counter and a caller-defined label
// (the collector keeps the flow's attribution there). State exists only for
// flows in the latest snapshot, so it is bounded by the conntrack table and
// a flow's label is dropped when the flow disappears or its tuple is
// reused. It is not safe for concurrent use; the collector owns it.
type Tracker[L any] struct {
	maxGap   time.Duration
	prev     map[netdata.FlowKey]flowState[L]
	lastPoll time.Time
}

// New returns a tracker that starts a fresh baseline when polls are more
// than maxGap apart, instead of charging a long gap's bytes at once.
func New[L any](maxGap time.Duration) *Tracker[L] {
	return &Tracker[L]{maxGap: maxGap, prev: map[netdata.FlowKey]flowState[L]{}}
}

// Update records the current flows and returns the deltas since the last
// poll. Flows that ended between two polls are not seen (a known gap).
func (t *Tracker[L]) Update(current []netdata.Flow, now time.Time) Update[L] {
	u := Update[L]{Since: t.lastPoll, Flows: len(current)}
	gap := now.Sub(t.lastPoll)
	u.Baseline = t.lastPoll.IsZero() || gap <= 0 || gap > t.maxGap
	next := make(map[netdata.FlowKey]flowState[L], len(current))
	for _, f := range current {
		prev, seen := t.prev[f.Key]
		continuing := seen && f.ReplyBytes >= prev.bytes
		st := flowState[L]{bytes: f.ReplyBytes}
		if continuing {
			st.label = prev.label
		}
		next[f.Key] = st
		if u.Baseline {
			continue
		}
		d := Delta[L]{Key: f.Key, Bytes: f.ReplyBytes - prev.bytes, Label: st.label}
		if !continuing {
			d = Delta[L]{Key: f.Key, Bytes: f.ReplyBytes, New: true}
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

// SetLabel stores a label for a flow of the latest snapshot; unknown keys
// are ignored.
func (t *Tracker[L]) SetLabel(key netdata.FlowKey, label L) {
	if st, ok := t.prev[key]; ok {
		st.label = label
		t.prev[key] = st
	}
}

// Relabel replaces the label of every tracked flow with fn's result.
func (t *Tracker[L]) Relabel(fn func(key netdata.FlowKey, label L) L) {
	for k, st := range t.prev {
		st.label = fn(k, st.label)
		t.prev[k] = st
	}
}

// Len is the number of tracked flows.
func (t *Tracker[L]) Len() int { return len(t.prev) }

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
