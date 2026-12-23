// Package presence tells which Wi-Fi devices were on the network just now.
//
// Leases and ARP entries outlive a device by hours, and so do its
// connections: servers keep sending to an address nobody uses any more. Only
// the device itself makes the client-to-server byte counter of one of its
// connections grow, so that growth is the evidence used here. It lives in
// memory only.
package presence

import (
	"net/netip"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/netdata"
)

// Window is how long a device counts as on the network after it last sent
// something, and so how long it must stay silent to count as gone. A device
// that is awake sends something (DNS, push keep-alives) far more often.
const Window = 10 * time.Minute

// Sighting is the latest evidence for a device.
type Sighting struct {
	// IP is the address it sent from.
	IP netip.Addr
	// At is the poll that noticed it, so the packet is not newer.
	At time.Time
	// Known is true while the router still maps IP to the device.
	Known bool
}

// Snapshot is the picture after one poll. It is never modified.
type Snapshot struct {
	// At is the poll's router time; zero before the first poll.
	At time.Time
	// Since is the start of the observation without a break.
	Since time.Time
	// Live has every device that sent something within Window.
	Live map[domain.DeviceKey]Sighting
}

// Settled reports whether polls have covered a whole Window without a
// break, so a device missing from Live really was silent.
func (s Snapshot) Settled() bool { return !s.At.IsZero() && s.At.Sub(s.Since) >= Window }

// Tracker derives snapshots from successive conntrack tables. It is not
// safe for concurrent use; the collector owns it.
type Tracker struct {
	maxGap time.Duration
	last   time.Time
	since  time.Time
	sent   map[netdata.FlowKey]uint64
	live   map[domain.DeviceKey]Sighting
}

// New returns a tracker; polls more than maxGap apart break the
// observation.
func New(maxGap time.Duration) *Tracker {
	return &Tracker{maxGap: maxGap, live: map[domain.DeviceKey]Sighting{}}
}

// Update takes one poll's client flows. identify maps an address to the
// Wi-Fi device the router knows there.
func (t *Tracker) Update(now time.Time, flows []netdata.Flow, identify func(netip.Addr) (domain.DeviceKey, bool)) Snapshot {
	first := t.last.IsZero()
	if gap := now.Sub(t.last); first || gap <= 0 || gap > t.maxGap {
		t.since = now
	}
	t.last = now
	for ip := range t.senders(flows, first) {
		key, ok := identify(ip)
		if !ok {
			continue
		}
		// A device that sends from several addresses keeps the one it had,
		// so its address does not seem to change with every poll.
		if s := t.live[key]; s.At.Equal(now) && s.Known {
			continue
		}
		t.live[key] = Sighting{IP: ip, At: now, Known: true}
	}
	for key, s := range t.live {
		if age := now.Sub(s.At); age < 0 || age >= Window {
			delete(t.live, key)
		}
	}
	return t.snapshot(identify)
}

// senders remembers the flows' counters and yields the addresses that sent
// something since the previous poll, those already known as a device's
// address first. The first poll has nothing to compare with.
func (t *Tracker) senders(flows []netdata.Flow, first bool) func(func(netip.Addr) bool) {
	next := make(map[netdata.FlowKey]uint64, len(flows))
	active := map[netip.Addr]bool{}
	for _, f := range flows {
		next[f.Key] = f.SentBytes
		// A counter that went backwards is a reused tuple: a new connection.
		if prev, seen := t.sent[f.Key]; !first && f.SentBytes > 0 && (!seen || f.SentBytes != prev) {
			active[f.Key.Src] = true
		}
	}
	t.sent = next
	var known []netip.Addr
	for _, s := range t.live {
		if active[s.IP] {
			known = append(known, s.IP)
			delete(active, s.IP)
		}
	}
	return func(yield func(netip.Addr) bool) {
		for _, ip := range known {
			if !yield(ip) {
				return
			}
		}
		for ip := range active {
			if !yield(ip) {
				return
			}
		}
	}
}

func (t *Tracker) snapshot(identify func(netip.Addr) (domain.DeviceKey, bool)) Snapshot {
	s := Snapshot{At: t.last, Since: t.since, Live: make(map[domain.DeviceKey]Sighting, len(t.live))}
	for key, seen := range t.live {
		at, ok := identify(seen.IP)
		seen.Known = ok && at == key
		s.Live[key] = seen
	}
	return s
}
