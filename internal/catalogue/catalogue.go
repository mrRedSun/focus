// Package catalogue matches DNS names against the groups' domain suffixes.
package catalogue

import (
	"strings"

	"golang.org/x/net/publicsuffix"

	"github.com/mrRedSun/focus/internal/domain"
)

// Match is the catalogue entry a name matched.
type Match struct {
	Group  domain.GroupID
	Class  domain.Class
	Suffix string
}

// Catalogue is an immutable suffix index built from the groups.
type Catalogue struct {
	bySuffix map[string]Match
}

// New indexes the groups' domain rules. Suffixes are unique across groups
// (the store enforces it); if one repeats, the first group wins.
func New(groups []domain.Group) *Catalogue {
	c := &Catalogue{bySuffix: map[string]Match{}}
	for _, g := range groups {
		for _, d := range g.Domains {
			if _, dup := c.bySuffix[d.Suffix]; !dup {
				c.bySuffix[d.Suffix] = Match{Group: g.ID, Class: d.Class, Suffix: d.Suffix}
			}
		}
	}
	return c
}

// Match finds the longest suffix that equals name or is a parent domain of
// it, so music.youtube.com matches "music.youtube.com" before "youtube.com".
func (c *Catalogue) Match(name string) (Match, bool) {
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	for name != "" {
		if m, ok := c.bySuffix[name]; ok {
			return m, true
		}
		i := strings.IndexByte(name, '.')
		if i < 0 {
			break
		}
		name = name[i+1:]
	}
	return Match{}, false
}

// MatchChain returns the first match along a resolution chain (the question
// name, then each CNAME target in order).
func (c *Catalogue) MatchChain(chain []string) (Match, bool) {
	for _, n := range chain {
		if m, ok := c.Match(n); ok {
			return m, true
		}
	}
	return Match{}, false
}

// Covers returns the match that every name equal to or under name gets: the
// match of name itself, provided no more specific suffix below it belongs to
// another group or class. It reports false when name does not match, or
// when names under it would be classified differently (for example
// "youtube.com" while "music.youtube.com" is an exempt marker).
func (c *Catalogue) Covers(name string) (Match, bool) {
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	m, ok := c.Match(name)
	if !ok {
		return Match{}, false
	}
	for suffix, other := range c.bySuffix {
		if strings.HasSuffix(suffix, "."+name) && (other.Group != m.Group || other.Class != m.Class) {
			return Match{}, false
		}
	}
	return m, true
}

// Registrable returns the registrable domain (eTLD+1, per the public suffix
// list) of a DNS name, lower-cased: "webview.devvit.net" → "devvit.net". A
// name without one (a bare public suffix, a single label) is returned as
// is.
func Registrable(name string) string {
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	if d, err := publicsuffix.EffectiveTLDPlusOne(name); err == nil {
		return d
	}
	return name
}
