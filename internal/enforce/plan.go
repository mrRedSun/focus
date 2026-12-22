// Package enforce turns quota states into the block state the router
// applies (the planner, pure) and keeps the router in line with it (the
// runner).
package enforce

import (
	"net/netip"
	"slices"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/quota"
	"github.com/mrRedSun/focus/internal/router"
)

// MaxAddressesPerGroup bounds the destinations blocked for one group.
const MaxAddressesPerGroup = 256

// ExceptionKind says why a block is lifted for a while.
type ExceptionKind string

const (
	// ExceptionUnblock: "Unblock for today" from the dashboard.
	ExceptionUnblock ExceptionKind = "unblock"
	// ExceptionEarned: a break earned with a won practice round. It is
	// an exception to the block, not a higher limit: usage can be far
	// beyond the limit already.
	ExceptionEarned ExceptionKind = "earned"
)

// Exception lifts a person's block of a group over [Start, Until).
type Exception struct {
	Person domain.PersonID
	Group  domain.GroupID
	Kind   ExceptionKind
	Start  time.Time
	Until  time.Time
}

// Device is a device assigned to a person.
type Device struct {
	ID     domain.DeviceID
	Person domain.PersonID
	Key    domain.DeviceKey
}

// QuotaState is one person's quota for one group.
type QuotaState struct {
	Person domain.PersonID
	Group  domain.GroupID
	quota.State
}

// Input is everything the planner needs at one moment.
type Input struct {
	Now        time.Time
	Groups     []domain.Group
	States     []QuotaState
	Devices    []Device
	Exceptions []Exception
	// Addresses are each group's blockable destinations (see
	// attribution.SharedTable.Blockable).
	Addresses map[domain.GroupID][]netip.Addr
	// Refresh is the longest element lifetime: the server refreshes the
	// elements before it, and blocks lift by themselves within it when the
	// server stops.
	Refresh time.Duration
}

// Status is what the plan does with one blocked person and group.
type Status string

const (
	// StatusBlocking: elements are planned for the block.
	StatusBlocking Status = "blocking"
	// StatusExcepted: an exception lifts the block for now.
	StatusExcepted Status = "excepted"
	// StatusNoAddresses: the group has no blockable addresses yet.
	StatusNoAddresses Status = "no_addresses"
	// StatusNoDevices: the person has no device that can be matched.
	StatusNoDevices Status = "no_devices"
	// StatusTruncated: the router's element limit left no room.
	StatusTruncated Status = "truncated"
)

// Block is the plan for one person's block of one enforced group.
type Block struct {
	Person domain.PersonID
	Group  domain.GroupID
	Since  domain.Minute
	Until  time.Time
	Status Status
	// Exception is set for StatusExcepted.
	Exception *Exception
	Addresses []netip.Addr
	Devices   []domain.DeviceID
	// Elements is how many router elements the block contributes.
	Elements int
}

// Plan is the desired router state.
type Plan struct {
	Elements []router.Element
	Blocks   []Block
	// Dropped counts elements left out for the router's limit.
	Dropped int
	// NextChange is the earliest future moment the plan changes without
	// new data (an exception or a block ends); zero when none.
	NextChange time.Time
}

// Build computes the plan. A person's block of a group in enforce mode
// becomes one element per (device, blockable address) with a lifetime of
// Refresh at most and never past the block's end, unless an exception
// covers now. Groups in shadow mode never produce elements.
func Build(in Input) Plan {
	var p Plan
	enforced := map[domain.GroupID]bool{}
	for _, g := range in.Groups {
		if g.Mode == domain.ModeEnforce {
			enforced[g.ID] = true
		}
	}
	devices := map[domain.PersonID][]Device{}
	for _, d := range in.Devices {
		devices[d.Person] = append(devices[d.Person], d)
	}
	for _, ds := range devices {
		slices.SortFunc(ds, func(a, b Device) int { return int(a.ID - b.ID) })
	}
	states := slices.Clone(in.States)
	slices.SortFunc(states, func(a, b QuotaState) int {
		if a.Person != b.Person {
			return int(a.Person - b.Person)
		}
		return int(a.Group - b.Group)
	})
	note := func(t time.Time) {
		if t.After(in.Now) && (p.NextChange.IsZero() || t.Before(p.NextChange)) {
			p.NextChange = t
		}
	}
	seen := map[string]int{} // element key -> index in p.Elements
	for _, st := range states {
		if !enforced[st.Group] || !st.Blocked {
			continue
		}
		until := st.BlockedUntil.Time()
		if !until.After(in.Now) {
			continue
		}
		note(until)
		b := Block{Person: st.Person, Group: st.Group, Since: st.BlockedSince, Until: until}
		if ex := activeException(in.Exceptions, st.Person, st.Group, in.Now); ex != nil {
			b.Status, b.Exception = StatusExcepted, ex
			note(ex.Until)
			p.Blocks = append(p.Blocks, b)
			continue
		}
		// An exception that starts later (a queued one) changes the plan then.
		for _, ex := range in.Exceptions {
			if ex.Person == st.Person && ex.Group == st.Group {
				note(ex.Start)
			}
		}
		ttl := min(in.Refresh, until.Sub(in.Now).Truncate(time.Second), router.MaxTTL)
		addrs := blockable(in.Addresses[st.Group])
		var matched []Device
		for _, d := range devices[st.Person] {
			if _, ok := element(d, netip.Addr{}, 0); ok {
				matched = append(matched, d)
			}
		}
		switch {
		case len(addrs) == 0:
			b.Status = StatusNoAddresses
		case len(matched) == 0:
			b.Status = StatusNoDevices
		case ttl < time.Second:
			continue // ends within the second
		default:
			b.Status = StatusBlocking
			b.Addresses = addrs
			for _, d := range matched {
				b.Devices = append(b.Devices, d.ID)
				for _, a := range addrs {
					e, _ := element(d, a, ttl)
					key := elementKey(e)
					if i, dup := seen[key]; dup {
						p.Elements[i].TTL = max(p.Elements[i].TTL, ttl)
						continue
					}
					if len(p.Elements) >= router.MaxElements {
						p.Dropped++
						continue
					}
					seen[key] = len(p.Elements)
					p.Elements = append(p.Elements, e)
					b.Elements++
				}
			}
			if b.Elements == 0 {
				b.Status = StatusTruncated
			}
		}
		p.Blocks = append(p.Blocks, b)
	}
	return p
}

// activeException returns the exception for person and group that covers
// now, the one lasting longest when several do (an unblock outlasts a
// break). Exceptions that follow it without a gap (back-to-back earned
// breaks) extend it, so the plan and the dashboard see one continuous
// exception and the router is not re-blocked between them.
func activeException(all []Exception, person domain.PersonID, group domain.GroupID, now time.Time) *Exception {
	var best *Exception
	for i := range all {
		ex := &all[i]
		if ex.Person != person || ex.Group != group || now.Before(ex.Start) || !now.Before(ex.Until) {
			continue
		}
		if best == nil || ex.Until.After(best.Until) {
			best = ex
		}
	}
	if best == nil {
		return nil
	}
	c := *best
	for extended := true; extended; {
		extended = false
		for _, ex := range all {
			if ex.Person == person && ex.Group == group && !ex.Start.After(c.Until) && ex.Until.After(c.Until) {
				c.Until, extended = ex.Until, true
			}
		}
	}
	return &c
}

// blockable keeps the destinations the router accepts, sorted and unique,
// at most MaxAddressesPerGroup.
func blockable(addrs []netip.Addr) []netip.Addr {
	out := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		if router.Blockable(a) {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, netip.Addr.Compare)
	out = slices.Compact(out)
	return out[:min(len(out), MaxAddressesPerGroup)]
}

// element builds the router element for a device; ok is false when the
// device cannot be matched (a malformed MAC, a public tunnel address).
func element(d Device, dest netip.Addr, ttl time.Duration) (router.Element, bool) {
	switch d.Key.Kind {
	case domain.DeviceWiFi:
		mac, err := router.NormalizeMAC(d.Key.Ident)
		return router.Element{MAC: mac, Dest: dest, TTL: ttl}, err == nil
	case domain.DeviceWireGuard:
		ip, err := netip.ParseAddr(d.Key.Ident)
		if err != nil || !ip.Is4() || !(ip.IsPrivate() || isShared(ip)) {
			return router.Element{}, false
		}
		return router.Element{Tunnel: ip, Dest: dest, TTL: ttl}, true
	}
	return router.Element{}, false
}

func isShared(a netip.Addr) bool {
	b := a.As4()
	return b[0] == 100 && b[1] >= 64 && b[1] <= 127
}

func elementKey(e router.Element) string {
	if e.LAN() {
		return "lan " + e.MAC + " " + e.Dest.String()
	}
	return "wg " + e.Tunnel.String() + " " + e.Dest.String()
}
