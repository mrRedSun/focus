package game

import "math/rand/v2"

// Mixed asks questions of several games in one round. Each question stays a
// question of its own game, with that game's statistics.
type Mixed struct{ parts []Game }

// NewMixed mixes the given games.
func NewMixed(parts ...Game) Mixed { return Mixed{parts} }

// Name implements Game.
func (Mixed) Name() string { return "mixed" }

// Facts implements Game: none, they belong to the parts.
func (Mixed) Facts() []Fact { return nil }

// Sources implements Game: the parts.
func (m Mixed) Sources() []string {
	out := make([]string, len(m.parts))
	for i, p := range m.parts {
		out[i] = p.Name()
	}
	return out
}

// NewItems implements Game: the same number of questions from every part,
// what is left over from random parts, all in random order.
func (m Mixed) NewItems(rng *rand.Rand, d Draw) []Item {
	items := make([]Item, 0, d.N)
	for i, p := range rng.Perm(len(m.parts)) {
		share := d
		share.N = d.N / len(m.parts)
		if i < d.N%len(m.parts) {
			share.N++
		}
		items = append(items, m.parts[p].NewItems(rng, share)...)
	}
	shuffle(rng, items)
	return items
}

var _ Game = Mixed{}
