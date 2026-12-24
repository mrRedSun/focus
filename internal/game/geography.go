package game

import (
	"math/rand/v2"

	"github.com/mrRedSun/focus/internal/countries"
)

// geography is what the country games share: a fact is a country (its
// code), a question has four options, and the wrong ones come from the same
// region first.
type geography struct {
	name      string
	countries []countries.Country
	// prompt and answer are the question about a country and its answer.
	prompt, answer func(countries.Country) string
	// ambiguous reports whether the answers of two countries could both be
	// right for one question, so they are never offered together.
	ambiguous func(a, b countries.Country) bool
}

// Name implements Game.
func (g geography) Name() string { return g.name }

// Sources implements Game.
func (g geography) Sources() []string { return []string{g.name} }

// Facts implements Game: the countries by name.
func (g geography) Facts() []Fact {
	out := make([]Fact, 0, len(g.countries))
	for _, c := range g.countries {
		out = append(out, Fact{Key: c.Code, Label: c.Name, Answer: g.answer(c), Region: string(c.Region)})
	}
	return out
}

// countryWeight is Weight, except that countries never asked come in by
// familiarity: a first round is mostly widely known ones. The others keep a
// share, which grows as the known ones are learned and lose weight.
func countryWeight(c countries.Country, s Stat) float64 {
	if s.Attempts > 0 {
		return Weight(s)
	}
	switch c.Tier {
	case countries.WidelyKnown:
		return newWeight
	case countries.Known:
		return 0.5
	default:
		return 0.2
	}
}

// NewItems implements Game: n different countries drawn by weight.
func (g geography) NewItems(rng *rand.Rand, stats Stats, n int) []Item {
	seen := stats[g.name]
	cs := make([]candidate[countries.Country], 0, len(g.countries))
	for _, c := range g.countries {
		cs = append(cs, candidate[countries.Country]{c, countryWeight(c, seen[c.Code])})
	}
	items := make([]Item, 0, n)
	for _, c := range draw(rng, cs, n) {
		items = append(items, Item{
			Game: g.name, Fact: c.Code, Kind: KindChoice, Prompt: g.prompt(c), Answer: g.answer(c), Options: g.options(rng, c),
		})
	}
	return items
}

// options returns the answer for c and three wrong ones in random order:
// from c's region, and from the others only when that has too few.
func (g geography) options(rng *rand.Rand, c countries.Country) []string {
	picked := []countries.Country{c}
	pick := func(sameRegion bool) {
		for _, i := range rng.Perm(len(g.countries)) {
			o := g.countries[i]
			if len(picked) < OptionCount && (o.Region == c.Region) == sameRegion && !g.clashes(o, picked) {
				picked = append(picked, o)
			}
		}
	}
	pick(true)
	pick(false)
	out := make([]string, len(picked))
	for i, o := range picked {
		out[i] = g.answer(o)
	}
	shuffle(rng, out)
	return out
}

func (g geography) clashes(o countries.Country, picked []countries.Country) bool {
	for _, p := range picked {
		if o.Code == p.Code || g.ambiguous(o, p) {
			return true
		}
	}
	return false
}

// Flags shows a flag and asks for its country.
type Flags struct{ geography }

// NewFlags is the game over all countries.
func NewFlags() Flags {
	return Flags{geography{
		name:      "flags",
		countries: countries.All(),
		prompt:    func(countries.Country) string { return "Which country's flag is this?" },
		answer:    func(c countries.Country) string { return c.Name },
		ambiguous: func(a, b countries.Country) bool { return countries.FlagsLookAlike(a.Code, b.Code) },
	}}
}

// Picture implements Pictured: the flag of the country.
func (Flags) Picture(fact string) ([]byte, error) { return countries.Flag(fact) }

// Capitals names a country and asks for its capital.
type Capitals struct{ geography }

// NewCapitals is the game over the countries with an agreed capital.
func NewCapitals() Capitals {
	var cs []countries.Country
	for _, c := range countries.All() {
		if c.Capital != "" {
			cs = append(cs, c)
		}
	}
	return Capitals{geography{
		name:      "capitals",
		countries: cs,
		prompt:    func(c countries.Country) string { return c.Name },
		answer:    func(c countries.Country) string { return c.Capital },
		ambiguous: func(a, b countries.Country) bool { return a.Capital == b.Capital },
	}}
}

var (
	_ Pictured = Flags{}
	_ Game     = Capitals{}
)
