package attribution

import (
	"net/netip"
	"slices"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/querylog"
)

// SharedSettings tune the shared address table.
type SharedSettings struct {
	// Retention is how long a sighting counts and is kept.
	Retention time.Duration
	// MinSightings is how many strong sightings for a group an address needs
	// before the table attributes flows to it.
	MinSightings int
	// MaxEntries bounds the number of addresses.
	MaxEntries int
}

type sharedEntry struct {
	groups map[domain.GroupID]*domain.SharedSighting
	other  time.Time // last outside-catalogue or exempt-marker sighting
	shared time.Time // last shared-class sighting
}

func (e *sharedEntry) empty() bool {
	return len(e.groups) == 0 && e.other.IsZero() && e.shared.IsZero()
}

// SharedTable is the long-lived address table shared by all clients: for
// each address, which groups' strong names it answered and whether it also
// answered other names. It holds address facts only, never which device
// looked an address up. The collector uses it when a device's own answers
// do not explain a flow (a device whose DNS bypasses AdGuard).
//
// An address is usable ("exclusive") for group G at time at when, within
// Retention before at, it has a G sighting, at least MinSightings G
// sightings in total, no sighting for another group, and no outside-catalogue,
// exempt-marker or shared-class sighting. Otherwise it is Ambiguous when it
// has any strong sighting, else Unknown.
//
// The table tracks which addresses changed so the caller can persist them
// (Changes, then Saved once they are stored). It is not safe for concurrent
// use; the collector owns it.
type SharedTable struct {
	settings SharedSettings
	entries  map[netip.Addr]*sharedEntry
	// dirty holds addresses changed since the last Saved; an address that is
	// dirty but not in entries was deleted.
	dirty   map[netip.Addr]bool
	dropped int
}

// NewShared returns an empty table.
func NewShared(s SharedSettings) *SharedTable {
	return &SharedTable{settings: s, entries: map[netip.Addr]*sharedEntry{}, dirty: map[netip.Addr]bool{}}
}

// Load replaces the table with stored rows. Rows beyond MaxEntries (after
// the limit was lowered) are not loaded and are reported as deletions.
func (t *SharedTable) Load(rows []domain.SharedAddress) {
	t.entries = make(map[netip.Addr]*sharedEntry, min(len(rows), t.settings.MaxEntries))
	t.dirty = map[netip.Addr]bool{}
	for _, r := range rows {
		if len(t.entries) >= t.settings.MaxEntries {
			t.dirty[r.Addr] = true
			continue
		}
		e := &sharedEntry{other: r.OtherSeen, shared: r.SharedSeen}
		for _, g := range r.Groups {
			if e.groups == nil {
				e.groups = map[domain.GroupID]*domain.SharedSighting{}
			}
			s := g
			e.groups[g.Group] = &s
		}
		t.entries[r.Addr] = e
	}
}

// Observe records the addresses of one answer. match is nil when no name on
// the chain is in the catalogue. Only strong matches add group sightings.
//
// Times are kept to the second, and a strong sighting adds to the count
// only when it is newer than the group's last sighting, so re-reading query
// log lines (after a restart or a failed poll) does not count them twice.
func (t *SharedTable) Observe(at time.Time, match *catalogue.Match, addrs []querylog.Address) {
	at = at.Truncate(time.Second)
	for _, a := range addrs {
		e, ok := t.entries[a.IP]
		if !ok {
			if len(t.entries) >= t.settings.MaxEntries {
				t.dropped++
				continue
			}
			e = &sharedEntry{}
			t.entries[a.IP] = e
		}
		switch {
		case match != nil && match.Class == domain.ClassStrong:
			if e.groups == nil {
				e.groups = map[domain.GroupID]*domain.SharedSighting{}
			}
			s, ok := e.groups[match.Group]
			switch {
			case !ok:
				e.groups[match.Group] = &domain.SharedSighting{Group: match.Group, FirstSeen: at, LastSeen: at, Sightings: 1}
			case at.After(s.LastSeen):
				s.LastSeen = at
				s.Sightings++
			case at.Before(s.FirstSeen):
				s.FirstSeen = at
			}
		case match != nil && match.Class == domain.ClassShared:
			e.shared = maxTime(e.shared, at)
		default:
			e.other = maxTime(e.other, at)
		}
		t.dirty[a.IP] = true
	}
}

// Lookup classifies a flow to addr at time at. Results carry SourceShared.
func (t *SharedTable) Lookup(addr netip.Addr, at time.Time) Result {
	e, ok := t.entries[addr]
	if !ok {
		return Result{}
	}
	cutoff := at.Add(-t.settings.Retention)
	var groups []domain.GroupID
	enough := true
	for g, s := range e.groups {
		if s.LastSeen.After(cutoff) {
			groups = append(groups, g)
			enough = enough && s.Sightings >= t.settings.MinSightings
		}
	}
	if len(groups) == 0 {
		return Result{}
	}
	slices.Sort(groups)
	if len(groups) > 1 || !enough || e.other.After(cutoff) || e.shared.After(cutoff) {
		return Result{Status: Ambiguous, Groups: groups, Source: SourceShared}
	}
	return Result{Status: Strong, Groups: groups, Source: SourceShared}
}

// Prune drops sightings older than Retention before at, and addresses left
// without any.
func (t *SharedTable) Prune(at time.Time) {
	cutoff := at.Add(-t.settings.Retention)
	for addr, e := range t.entries {
		changed := false
		for g, s := range e.groups {
			if !s.LastSeen.After(cutoff) {
				delete(e.groups, g)
				changed = true
			}
		}
		if !e.other.IsZero() && !e.other.After(cutoff) {
			e.other, changed = time.Time{}, true
		}
		if !e.shared.IsZero() && !e.shared.After(cutoff) {
			e.shared, changed = time.Time{}, true
		}
		if e.empty() {
			delete(t.entries, addr)
		}
		if changed {
			t.dirty[addr] = true
		}
	}
}

// Forget drops every sighting of a group, for example after its strong
// names changed: what was learned from the old names no longer holds.
func (t *SharedTable) Forget(group domain.GroupID) {
	for addr, e := range t.entries {
		if _, ok := e.groups[group]; !ok {
			continue
		}
		delete(e.groups, group)
		if e.empty() {
			delete(t.entries, addr)
		}
		t.dirty[addr] = true
	}
}

// Summary counts, per group, the addresses with a sighting for the group
// within Retention before at: exclusive (usable for the group) or ambiguous.
// Groups are in ID order.
func (t *SharedTable) Summary(at time.Time) []domain.SharedGroupCount {
	counts := map[domain.GroupID]*domain.SharedGroupCount{}
	get := func(g domain.GroupID) *domain.SharedGroupCount {
		c, ok := counts[g]
		if !ok {
			c = &domain.SharedGroupCount{Group: g}
			counts[g] = c
		}
		return c
	}
	for addr := range t.entries {
		r := t.Lookup(addr, at)
		switch r.Status {
		case Strong:
			get(r.Groups[0]).Exclusive++
		case Ambiguous:
			for _, g := range r.Groups {
				get(g).Ambiguous++
			}
		}
	}
	out := make([]domain.SharedGroupCount, 0, len(counts))
	for _, c := range counts {
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b domain.SharedGroupCount) int { return int(a.Group - b.Group) })
	return out
}

// Changes returns the addresses changed since the last Saved, in address
// order: the full current state of each, or its deletion.
func (t *SharedTable) Changes() domain.SharedChanges {
	var c domain.SharedChanges
	addrs := make([]netip.Addr, 0, len(t.dirty))
	for a := range t.dirty {
		addrs = append(addrs, a)
	}
	slices.SortFunc(addrs, netip.Addr.Compare)
	for _, a := range addrs {
		e, ok := t.entries[a]
		if !ok {
			c.Deletes = append(c.Deletes, a)
			continue
		}
		row := domain.SharedAddress{Addr: a, OtherSeen: e.other, SharedSeen: e.shared}
		for _, s := range e.groups {
			row.Groups = append(row.Groups, *s)
		}
		slices.SortFunc(row.Groups, func(x, y domain.SharedSighting) int { return int(x.Group - y.Group) })
		c.Upserts = append(c.Upserts, row)
	}
	return c
}

// Saved marks the changes returned by the last Changes as stored. Call it
// only after they were written, so a failed write is retried next time.
func (t *SharedTable) Saved() { t.dirty = map[netip.Addr]bool{} }

// Len is the number of addresses.
func (t *SharedTable) Len() int { return len(t.entries) }

// Dropped is how many sightings were discarded because the table was full.
func (t *SharedTable) Dropped() int { return t.dropped }

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
