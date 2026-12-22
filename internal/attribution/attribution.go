// Package attribution remembers which catalogue group each address was
// resolved for, per client, so conntrack flows can be charged to a group.
package attribution

import (
	"net/netip"
	"slices"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/querylog"
)

// Status is the outcome of looking up a (client, address) pair.
type Status int

const (
	// Unknown: the address was not resolved for a strong catalogue name.
	Unknown Status = iota
	// Strong: the address belongs to exactly one group's strong names.
	Strong
	// Ambiguous: the address was also resolved for another name in the
	// same window, so its bytes are not counted (the collision rule).
	Ambiguous
	// Excluded: the device's own answers resolved the address only for a
	// co-hosted name of the group (a download from the same servers), so
	// the flow is not the group's usage. Its bytes are not counted, not
	// ambiguous, and the shared table must not claim the flow.
	Excluded
)

// Source says which table a result came from.
type Source int

const (
	// SourceClient: the device's own DNS answers (Tracker).
	SourceClient Source = iota
	// SourceShared: the shared address table, learned from every client's
	// answers (SharedTable), used when the device's own answers do not
	// explain a flow.
	SourceShared
)

// Result of a lookup.
type Result struct {
	Status Status
	// Groups is the single group for Strong, every strong group that
	// claimed the address for Ambiguous, or the co-hosted name's groups for
	// Excluded.
	Groups []domain.GroupID
	Source Source
}

type key struct {
	client netip.Addr
	addr   netip.Addr
}

type entry struct {
	strong map[domain.GroupID]time.Time // expiry per group
	// cohosted is the expiry of co-hosted sightings per group.
	cohosted map[domain.GroupID]time.Time
	// other is the expiry of non-strong sightings whose cause is not in
	// causes (evicted, or a name without a registrable domain).
	other time.Time
	// causes are the latest distinct causes of non-strong sightings, with
	// their expiry.
	causes causeList
}

// otherUntil is when the entry's last non-strong sighting expires.
func (e *entry) otherUntil() time.Time { return maxTime(e.other, e.causes.latest("")) }

// Tracker holds the attribution table. It is not safe for concurrent use;
// the collector owns it.
type Tracker struct {
	minHold    time.Duration
	maxEntries int
	entries    map[key]*entry
	dropped    int
}

// New returns a tracker. Entries live max(TTL, minHold) after the address
// was last seen for the client; at most maxEntries are kept.
func New(minHold time.Duration, maxEntries int) *Tracker {
	return &Tracker{minHold: minHold, maxEntries: maxEntries, entries: map[key]*entry{}}
}

// Observe records the addresses of one answer. match is nil when no name
// on the chain is in the catalogue. Only strong matches make an address
// countable. A co-hosted match excludes the client's flows to the address
// from the group (see Lookup). Any other sighting (shared, exempt-marker or
// outside the catalogue) counts as "other" for the collision rule, and
// cause (the registrable domain of the question name) is kept as its cause
// so a later catalogue change can heal it (see Heal).
func (t *Tracker) Observe(client netip.Addr, at time.Time, match *catalogue.Match, cause string, addrs []querylog.Address) {
	for _, a := range addrs {
		k := key{client: client, addr: a.IP}
		e, ok := t.entries[k]
		if !ok {
			if !t.makeRoom(at) {
				t.dropped++
				continue
			}
			e = &entry{}
			t.entries[k] = e
		}
		expires := at.Add(max(a.TTL, t.minHold))
		switch {
		case match != nil && match.Class == domain.ClassStrong:
			e.strong = extend(e.strong, match.Group, expires)
		case match != nil && match.Class == domain.ClassCohosted:
			e.cohosted = extend(e.cohosted, match.Group, expires)
		case cause == "":
			e.other = maxTime(e.other, expires)
		default:
			if old, evicted := e.causes.add(cause, causeOf(match), expires); evicted {
				e.other = maxTime(e.other, old.at)
			}
		}
	}
}

// Heal applies a catalogue change to remembered collisions: a non-strong
// sighting whose cause the catalogue now covers as a strong (or co-hosted)
// name of group G becomes a strong (or co-hosted) G sighting with the same
// expiry, as if it had been looked up after the change. So adding a missing
// domain to its group fixes attribution at once instead of after the hold.
// Sightings without a kept cause stay as they are. It returns how many
// causes were healed.
func (t *Tracker) Heal(cat *catalogue.Catalogue) int {
	h := newHealer(cat)
	n := 0
	for _, e := range t.entries {
		n += h.heal(&e.causes, func(m *catalogue.Match, at time.Time) {
			if m.Class == domain.ClassCohosted {
				e.cohosted = extend(e.cohosted, m.Group, at)
			} else {
				e.strong = extend(e.strong, m.Group, at)
			}
		})
	}
	return n
}

// extend moves g's expiry in m to at when that is later, allocating m.
func extend(m map[domain.GroupID]time.Time, g domain.GroupID, at time.Time) map[domain.GroupID]time.Time {
	if m == nil {
		m = map[domain.GroupID]time.Time{}
	}
	m[g] = maxTime(m[g], at)
	return m
}

// Lookup classifies a flow from client to addr at time at. An address the
// client resolved for a co-hosted name and no strong name is Excluded; one
// it resolved for both is Ambiguous, like any other collision.
func (t *Tracker) Lookup(client, addr netip.Addr, at time.Time) Result {
	e, ok := t.entries[key{client: client, addr: addr}]
	if !ok {
		return Result{}
	}
	groups := live(e.strong, at)
	cohosted := live(e.cohosted, at)
	switch {
	case len(groups) == 0 && len(cohosted) == 0:
		return Result{}
	case len(groups) == 0:
		return Result{Status: Excluded, Groups: cohosted}
	case len(groups) > 1 || len(cohosted) > 0 || e.otherUntil().After(at):
		return Result{Status: Ambiguous, Groups: groups}
	}
	return Result{Status: Strong, Groups: groups}
}

// live returns, in order, the groups whose expiry in m is after at.
func live(m map[domain.GroupID]time.Time, at time.Time) []domain.GroupID {
	var groups []domain.GroupID
	for g, exp := range m {
		if exp.After(at) {
			groups = append(groups, g)
		}
	}
	slices.Sort(groups)
	return groups
}

// Prune drops expired entries.
func (t *Tracker) Prune(at time.Time) {
	for k, e := range t.entries {
		for _, m := range []map[domain.GroupID]time.Time{e.strong, e.cohosted} {
			for g, exp := range m {
				if !exp.After(at) {
					delete(m, g)
				}
			}
		}
		e.causes.prune(at)
		if len(e.strong) == 0 && len(e.cohosted) == 0 && !e.otherUntil().After(at) {
			delete(t.entries, k)
		}
	}
}

// Len is the number of entries.
func (t *Tracker) Len() int { return len(t.entries) }

// Dropped is how many sightings were discarded because the table was full.
func (t *Tracker) Dropped() int { return t.dropped }

func (t *Tracker) makeRoom(at time.Time) bool {
	if len(t.entries) < t.maxEntries {
		return true
	}
	t.Prune(at)
	return len(t.entries) < t.maxEntries
}

// Stick merges a flow's remembered classification with a fresh lookup.
// The first result that is not Unknown sticks for the flow's lifetime, so a
// long-lived connection keeps counting after its DNS entry expires. A flow
// can move from Strong to Ambiguous (a later collision, or a second group)
// but never back. An Excluded flow stays Excluded; a later strong result of
// its own turns it Ambiguous (the client resolved the address both ways).
//
// A result from the device's own answers always wins over one from the
// shared table: it replaces a shared memo and is never replaced by a shared
// result. A shared Ambiguous result never classifies an Unknown flow: the
// device did not resolve the address, so the flow stays Unknown (and its
// bytes can still wait for a late answer of its own); it can only turn a
// shared Strong memo ambiguous.
func Stick(memo, now Result) Result {
	if memo.Status == Unknown && now.Source == SourceShared && now.Status == Ambiguous {
		return Result{}
	}
	switch {
	case memo.Status == Unknown:
		return now
	case now.Status == Unknown:
		return memo
	case memo.Source != now.Source:
		if memo.Source == SourceClient {
			return memo
		}
		return now
	case memo.Status == Strong && now.Status == Strong && memo.Groups[0] == now.Groups[0]:
		return memo
	case memo.Status == Excluded && now.Status == Excluded:
		return memo
	}
	groups := slices.Concat(memo.Groups, now.Groups)
	slices.Sort(groups)
	return Result{Status: Ambiguous, Groups: slices.Compact(groups), Source: memo.Source}
}
