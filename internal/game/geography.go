package game

import (
	"math/rand/v2"
	"slices"
	"time"

	"github.com/mrRedSun/focus/internal/countries"
)

// geography is what the country games share: a fact is a country (its
// code), each stage asks about a set mix of familiarity tiers (see tierMix),
// a question has four options, and the wrong ones come from the same region
// first.
type geography struct {
	name      string
	countries []countries.Country
	// prompt and answer are the question about a country and its answer.
	prompt, answer func(countries.Country) string
	// ambiguous reports whether the answers of two countries could both be
	// right for one question, so they are never offered together.
	ambiguous func(a, b countries.Country) bool
	// limit is the time limit of every question.
	limit time.Duration
	// similar, when set, lists the countries that are hardest to tell from
	// one: the wrong options in the last stage, once that one is known.
	similar func(countries.Country) []string
}

// Name implements Game.
func (g geography) Name() string { return g.name }

// Sources implements Game.
func (g geography) Sources() []string { return []string{g.name} }

// Facts implements Game: the countries by name.
func (g geography) Facts() []Fact {
	out := make([]Fact, 0, len(g.countries))
	for _, c := range g.countries {
		out = append(out, Fact{Key: c.Code, Label: c.Name, Answer: g.answer(c), Region: string(c.Region), Limit: g.limit})
	}
	return out
}

// NewItems implements Game: different countries, as many of each tier as
// tierShare says, drawn by weight within the tier.
func (g geography) NewItems(rng *rand.Rand, d Draw) []Item {
	seen, used := d.Stats[g.name], d.used(g.name)
	var byTier [countries.LittleKnown][]candidate[countries.Country]
	for _, c := range g.countries {
		if used[c.Code] {
			continue
		}
		weight := Weight(seen[c.Code], g.limit)
		if c.Tier == countries.LittleKnown && seen[c.Code].Attempts == 0 {
			weight = rareNewWeight
		}
		byTier[c.Tier-1] = append(byTier[c.Tier-1], candidate[countries.Country]{c, weight})
	}
	var picked []countries.Country
	for i, n := range tierShare(rng, d) {
		picked = append(picked, draw(rng, byTier[i], n)...)
	}
	shuffle(rng, picked)
	items := make([]Item, 0, d.N)
	for _, c := range picked {
		level := MasteryOf(seen[c.Code], g.limit)
		lookAlikes := d.Stage == Stages && (level == LevelGood || level == LevelMastered)
		items = append(items, Item{
			Game: g.name, Fact: c.Code, Kind: KindChoice, Prompt: g.prompt(c), Answer: g.answer(c), Options: g.options(rng, c, lookAlikes),
			Stage: d.Stage, Clock: Clock{Limit: g.limit},
		})
	}
	return items
}

// tierByCode is the familiarity tier of every country.
var tierByCode = func() map[string]countries.Tier {
	out := map[string]countries.Tier{}
	for _, c := range countries.All() {
		out[c.Code] = c.Tier
	}
	return out
}()

// tierShare is how many countries of each tier to ask about: d.N picked at
// random from what the stage's tierMix has left after the countries the round
// already asks about in that stage, of whichever game.
func tierShare(rng *rand.Rand, d Draw) (share [countries.LittleKnown]int) {
	left := tierMix[d.Stage-1]
	for _, it := range d.Asked {
		if tier, ok := tierByCode[it.Fact]; ok && it.Stage == d.Stage {
			left[tier-1]--
		}
	}
	var slots []int // one tier index for each country left
	for i, n := range left {
		for range n {
			slots = append(slots, i)
		}
	}
	shuffle(rng, slots)
	for _, i := range slots[:min(d.N, len(slots))] {
		share[i]++
	}
	return share
}

// options returns the answer for c and three wrong ones in random order:
// from c's region, and from the others only when that has too few. With
// lookAlikes, similar ones come first.
func (g geography) options(rng *rand.Rand, c countries.Country, lookAlikes bool) []string {
	picked := []countries.Country{c}
	pick := func(eligible func(countries.Country) bool) {
		for _, i := range rng.Perm(len(g.countries)) {
			o := g.countries[i]
			if len(picked) < OptionCount && eligible(o) && !g.clashes(o, picked) {
				picked = append(picked, o)
			}
		}
	}
	if lookAlikes && g.similar != nil {
		similar := g.similar(c)
		pick(func(o countries.Country) bool { return slices.Contains(similar, o.Code) })
	}
	pick(func(o countries.Country) bool { return o.Region == c.Region })
	pick(func(countries.Country) bool { return true })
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
		limit:     flagLimit,
		similar:   func(c countries.Country) []string { return countries.SimilarFlags(c.Code) },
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
		limit:     capitalLimit,
	}}
}

var (
	_ Pictured = Flags{}
	_ Game     = Capitals{}
)
