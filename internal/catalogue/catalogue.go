// Package catalogue matches DNS names against the groups' domain suffixes.
package catalogue

import (
	"strings"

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
