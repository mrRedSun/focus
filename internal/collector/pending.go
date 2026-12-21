package collector

import (
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/flows"
	"github.com/mrRedSun/focus/internal/netdata"
)

// pendingFlow is the unattributed download of one flow that is still
// Unknown: AdGuard writes its query log in batches, so the answer that
// attributes a flow can reach the collector minutes after the flow's bytes.
type pendingFlow struct {
	// firstSeen is the poll that created the entry; a late answer is looked
	// up at this time so its TTL/min_hold is judged from when the flow ran.
	firstSeen time.Time
	// minutes holds the bytes per minute, oldest first, no duplicates.
	minutes []flows.MinuteBytes
}

func (f *pendingFlow) add(shares []flows.MinuteBytes) {
	for _, s := range shares {
		if n := len(f.minutes); n > 0 && f.minutes[n-1].Minute == s.Minute {
			f.minutes[n-1].Bytes += s.Bytes
			continue
		}
		f.minutes = append(f.minutes, s)
	}
}

// pendingFlows keeps pendingFlow entries for at most window, live or
// vanished from conntrack, and at most maxFlows of them. It is not safe for
// concurrent use; the collector owns it.
type pendingFlows struct {
	window   time.Duration
	maxFlows int
	flows    map[netdata.FlowKey]*pendingFlow
	// dropped counts flows that could not be kept because the table was
	// full; their bytes are lost, as before backfill existed.
	dropped int
}

func newPendingFlows(window time.Duration, maxFlows int) *pendingFlows {
	return &pendingFlows{window: window, maxFlows: maxFlows, flows: map[netdata.FlowKey]*pendingFlow{}}
}

// add keeps the shares of an Unknown flow's delta. It returns false when
// backfill is off or the table is full.
func (p *pendingFlows) add(key netdata.FlowKey, now time.Time, shares []flows.MinuteBytes) bool {
	if p.window <= 0 || len(shares) == 0 {
		return false
	}
	f, ok := p.flows[key]
	if !ok {
		if len(p.flows) >= p.maxFlows {
			p.dropped++
			return false
		}
		f = &pendingFlow{firstSeen: now}
		p.flows[key] = f
	}
	f.add(shares)
	return true
}

// take removes and returns a flow's entry (nil when there is none).
func (p *pendingFlows) take(key netdata.FlowKey) *pendingFlow {
	f := p.flows[key]
	delete(p.flows, key)
	return f
}

// expire forgets minutes that started more than window before now, and
// entries left without minutes.
func (p *pendingFlows) expire(now time.Time) {
	cutoff := domain.MinuteOf(now.Add(-p.window))
	for k, f := range p.flows {
		i := 0
		for i < len(f.minutes) && f.minutes[i].Minute < cutoff {
			i++
		}
		f.minutes = f.minutes[i:]
		if len(f.minutes) == 0 {
			delete(p.flows, k)
		}
	}
}

func (p *pendingFlows) len() int { return len(p.flows) }
