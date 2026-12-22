package attribution

import (
	"net/netip"
	"slices"
	"strings"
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
	// other and shared are the last outside-catalogue (or exempt-marker) and
	// shared-class sightings whose cause is not in causes: evicted, stored
	// before causes were recorded, or loaded for an address without group
	// sightings (see Changes).
	other  time.Time
	shared time.Time
	// causes are the latest distinct causes of other and shared sightings,
	// with their last-seen time.
	causes causeList
}

func (e *sharedEntry) empty() bool {
	return len(e.groups) == 0 && e.other.IsZero() && e.shared.IsZero() && len(e.causes) == 0
}

// otherSeen and sharedSeen are the last sightings of each kind, with or
// without a cause.
func (e *sharedEntry) otherSeen() time.Time {
	return maxTime(e.other, e.causes.latest(domain.CollisionOther))
}

func (e *sharedEntry) sharedSeen() time.Time {
	return maxTime(e.shared, e.causes.latest(domain.CollisionShared))
}

// addCause records an other or shared sighting with its cause.
func (e *sharedEntry) addCause(d string, kind domain.CollisionKind, at time.Time) {
	if d == "" {
		e.fold(kind, at)
		return
	}
	if old, evicted := e.causes.add(d, kind, at); evicted {
		e.fold(old.kind, old.at)
	}
}

// fold records a sighting without a cause.
func (e *sharedEntry) fold(kind domain.CollisionKind, at time.Time) {
	if kind == domain.CollisionShared {
		e.shared = maxTime(e.shared, at)
	} else {
		e.other = maxTime(e.other, at)
	}
}

// sight records a strong (strong is true) or co-hosted sighting for g at
// at (truncated to the second). Strong sightings are also counted apart.
func (e *sharedEntry) sight(g domain.GroupID, at time.Time, strong bool) {
	if e.groups == nil {
		e.groups = map[domain.GroupID]*domain.SharedSighting{}
	}
	s, ok := e.groups[g]
	switch {
	case !ok:
		s = &domain.SharedSighting{Group: g, FirstSeen: at, LastSeen: at, Sightings: 1}
		e.groups[g] = s
	case at.After(s.LastSeen):
		s.LastSeen = at
		s.Sightings++
	case at.Before(s.FirstSeen):
		s.FirstSeen = at
	}
	if strong && at.After(s.StrongLastSeen) {
		s.StrongLastSeen = at
		s.StrongSightings++
	}
}

// SharedTable is the long-lived address table shared by all clients: for
// each address, which groups' strong or co-hosted names it answered and
// whether it also answered other names. It holds address facts only, never which device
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
		for _, c := range r.Causes {
			e.addCause(c.Domain, c.Kind, c.LastSeen)
		}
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
// the chain is in the catalogue. Only strong and co-hosted matches add group
// sightings (the table does not tell them apart: a co-hosted name answers
// the group's own servers); other and shared sightings keep cause (the
// registrable domain of the question name) so a later catalogue change can
// heal them (see Heal).
//
// Times are kept to the second, and a strong sighting adds to the count
// only when it is newer than the group's last sighting, so re-reading query
// log lines (after a restart or a failed poll) does not count them twice.
func (t *SharedTable) Observe(at time.Time, match *catalogue.Match, cause string, addrs []querylog.Address) {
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
		if match != nil && match.Class.Sighting() {
			e.sight(match.Group, at, match.Class == domain.ClassStrong)
		} else {
			e.addCause(cause, causeOf(match), at)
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
	if len(groups) > 1 || !enough || e.otherSeen().After(cutoff) || e.sharedSeen().After(cutoff) {
		return Result{Status: Ambiguous, Groups: groups, Source: SourceShared}
	}
	return Result{Status: Strong, Groups: groups, Source: SourceShared}
}

// Blockable lists, per group, the addresses that may be blocked for it at
// at: within Retention, the address answered only that group (no other
// group, no name outside the catalogue, no shared-class name), with at
// least minStrong strong-class sightings (co-hosted ones do not count, so
// an address known only through a co-hosted name is never listed) and at
// least MinSightings sightings in total. Each group's list holds at most
// limit addresses, most strong sightings first, then by address.
func (t *SharedTable) Blockable(at time.Time, minStrong, limit int) map[domain.GroupID][]netip.Addr {
	cutoff := at.Add(-t.settings.Retention)
	type cand struct {
		addr   netip.Addr
		strong int
	}
	per := map[domain.GroupID][]cand{}
	for addr, e := range t.entries {
		r := t.Lookup(addr, at)
		if r.Status != Strong {
			continue
		}
		s := e.groups[r.Groups[0]]
		if s.StrongSightings < max(minStrong, 1) || !s.StrongLastSeen.After(cutoff) {
			continue
		}
		per[s.Group] = append(per[s.Group], cand{addr, s.StrongSightings})
	}
	out := make(map[domain.GroupID][]netip.Addr, len(per))
	for g, cs := range per {
		slices.SortFunc(cs, func(a, b cand) int {
			if a.strong != b.strong {
				return b.strong - a.strong
			}
			return a.addr.Compare(b.addr)
		})
		addrs := make([]netip.Addr, 0, min(len(cs), limit))
		for _, c := range cs[:min(len(cs), limit)] {
			addrs = append(addrs, c.addr)
		}
		out[g] = addrs
	}
	return out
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
		if e.causes.prune(cutoff) {
			changed = true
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

// Heal applies a catalogue change to the table: an other or shared sighting
// whose cause the catalogue now covers as a strong or co-hosted name of
// group G becomes a
// G sighting at the same time, as if it had been answered after the change.
// So adding a missing domain to its group makes the address usable again at
// once instead of after the retention. Sightings without a kept cause (rows
// stored before causes were recorded, evicted causes) stay as they are. It
// returns how many causes were healed.
func (t *SharedTable) Heal(cat *catalogue.Catalogue) int {
	h := newHealer(cat)
	n := 0
	for addr, e := range t.entries {
		healed := h.heal(&e.causes, func(m *catalogue.Match, at time.Time) {
			e.sight(m.Group, at, m.Class == domain.ClassStrong)
		})
		if healed > 0 {
			n += healed
			t.dirty[addr] = true
		}
	}
	return n
}

// Collisions lists, per group, the causes that make the group's addresses
// ambiguous within Retention before at: for each cause, how many addresses
// with a recent sighting for the group also answered it, and when it was
// last seen. Sightings without a kept cause are counted under an empty
// domain. At most perGroup causes are returned per group, most addresses
// first; groups are in ID order.
func (t *SharedTable) Collisions(at time.Time, perGroup int) []domain.GroupCollision {
	cutoff := at.Add(-t.settings.Retention)
	type ck struct {
		group  domain.GroupID
		domain string
		kind   domain.CollisionKind
	}
	agg := map[ck]*domain.GroupCollision{}
	add := func(g domain.GroupID, d string, kind domain.CollisionKind, seen time.Time) {
		k := ck{g, d, kind}
		c, ok := agg[k]
		if !ok {
			c = &domain.GroupCollision{Group: g, Domain: d, Kind: kind}
			agg[k] = c
		}
		c.Addresses++
		c.LastSeen = maxTime(c.LastSeen, seen)
	}
	for _, e := range t.entries {
		for g, s := range e.groups {
			if !s.LastSeen.After(cutoff) {
				continue
			}
			for _, c := range e.causes {
				if c.at.After(cutoff) {
					add(g, c.domain.Value(), c.kind, c.at)
				}
			}
			if e.other.After(cutoff) {
				add(g, "", domain.CollisionOther, e.other)
			}
			if e.shared.After(cutoff) {
				add(g, "", domain.CollisionShared, e.shared)
			}
		}
	}
	out := make([]domain.GroupCollision, 0, len(agg))
	for _, c := range agg {
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b domain.GroupCollision) int {
		if a.Group != b.Group {
			return int(a.Group - b.Group)
		}
		if a.Addresses != b.Addresses {
			return b.Addresses - a.Addresses
		}
		if c := b.LastSeen.Compare(a.LastSeen); c != 0 {
			return c
		}
		if a.Domain != b.Domain {
			return strings.Compare(a.Domain, b.Domain)
		}
		return strings.Compare(string(a.Kind), string(b.Kind))
	})
	kept := make([]domain.GroupCollision, 0, len(out))
	per := map[domain.GroupID]int{}
	for _, c := range out {
		if per[c.Group] < perGroup {
			kept = append(kept, c)
			per[c.Group]++
		}
	}
	return kept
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
		if len(row.Groups) == 0 {
			// Names are stored only for addresses in a group's footprint:
			// for any other address the row keeps just the times, as before.
			row.OtherSeen, row.SharedSeen = e.otherSeen(), e.sharedSeen()
		} else {
			for _, c := range e.causes {
				row.Causes = append(row.Causes, domain.CollisionCause{Domain: c.domain.Value(), Kind: c.kind, LastSeen: c.at})
			}
			slices.SortFunc(row.Causes, func(x, y domain.CollisionCause) int {
				if x.Domain != y.Domain {
					return strings.Compare(x.Domain, y.Domain)
				}
				return strings.Compare(string(x.Kind), string(y.Kind))
			})
		}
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
