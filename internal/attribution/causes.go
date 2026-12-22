package attribution

import (
	"slices"
	"time"
	"unique"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
)

// MaxCauses is how many distinct collision causes are kept per address in
// the shared table, and per client and address in the Tracker.
const MaxCauses = 4

// cause is the registrable domain of a non-strong name an address answered.
// at is the sighting's expiry in the Tracker and its last-seen time in the
// SharedTable.
type cause struct {
	domain unique.Handle[string]
	kind   domain.CollisionKind
	at     time.Time
}

// causeList holds at most MaxCauses causes, one per (domain, kind).
type causeList []cause

// add records a sighting of (d, kind) at at. When that makes more than
// MaxCauses causes, the oldest is removed and returned (ok is true) so the
// caller can fold its time into the sightings without a cause: the
// collision still holds, it just can no longer be explained or healed.
func (l *causeList) add(d string, kind domain.CollisionKind, at time.Time) (evicted cause, ok bool) {
	h := unique.Make(d)
	for i := range *l {
		if c := &(*l)[i]; c.domain == h && c.kind == kind {
			c.at = maxTime(c.at, at)
			return cause{}, false
		}
	}
	*l = append(*l, cause{domain: h, kind: kind, at: at})
	if len(*l) <= MaxCauses {
		return cause{}, false
	}
	i := 0
	for j, c := range *l {
		if c.at.Before((*l)[i].at) {
			i = j
		}
	}
	evicted = (*l)[i]
	*l = slices.Delete(*l, i, i+1)
	return evicted, true
}

// latest is the latest time among the causes of kind, or of any kind when
// kind is empty (zero when there is none).
func (l causeList) latest(kind domain.CollisionKind) time.Time {
	var t time.Time
	for _, c := range l {
		if kind == "" || c.kind == kind {
			t = maxTime(t, c.at)
		}
	}
	return t
}

// prune drops causes whose time is not after cutoff and reports whether it
// dropped any.
func (l *causeList) prune(cutoff time.Time) bool {
	n := len(*l)
	*l = slices.DeleteFunc(*l, func(c cause) bool { return !c.at.After(cutoff) })
	if len(*l) == 0 {
		*l = nil
	}
	return len(*l) != n
}

// healer decides which causes the catalogue now covers as sighting names
// (strong or co-hosted).
type healer struct {
	cat  *catalogue.Catalogue
	memo map[unique.Handle[string]]*catalogue.Match
}

func newHealer(cat *catalogue.Catalogue) *healer {
	return &healer{cat: cat, memo: map[unique.Handle[string]]*catalogue.Match{}}
}

// sighting returns the strong or co-hosted match that every name under d
// gets now, or nil.
func (h *healer) sighting(d unique.Handle[string]) *catalogue.Match {
	m, ok := h.memo[d]
	if !ok {
		if c, covered := h.cat.Covers(d.Value()); covered && c.Class.Sighting() {
			m = &c
		}
		h.memo[d] = m
	}
	return m
}

// heal removes the causes the catalogue now covers as strong or co-hosted
// names, calls fn with the match and time of each, and returns how many it
// removed.
func (h *healer) heal(l *causeList, fn func(m *catalogue.Match, at time.Time)) int {
	n := 0
	*l = slices.DeleteFunc(*l, func(c cause) bool {
		m := h.sighting(c.domain)
		if m == nil {
			return false
		}
		fn(m, c.at)
		n++
		return true
	})
	if len(*l) == 0 {
		*l = nil
	}
	return n
}

// causeOf returns the collision kind of a non-strong match (nil: a name
// outside the catalogue).
func causeOf(match *catalogue.Match) domain.CollisionKind {
	if match != nil && match.Class == domain.ClassShared {
		return domain.CollisionShared
	}
	return domain.CollisionOther
}
