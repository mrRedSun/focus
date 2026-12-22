package game

import (
	"fmt"
	"math/rand/v2"
)

// Multiplication asks a×b for factors From to To. A fact is the unordered
// pair ("3x7"), shown in a random order.
type Multiplication struct {
	From, To int
}

// NewMultiplication is the built game: 3×3 to 12×12.
func NewMultiplication() Multiplication { return Multiplication{From: 3, To: 12} }

// Name implements Game.
func (Multiplication) Name() string { return "multiplication" }

// FactKey is the fact of a×b.
func FactKey(a, b int) string {
	if a > b {
		a, b = b, a
	}
	return fmt.Sprintf("%dx%d", a, b)
}

// Facts implements Game: every pair a ≤ b, by a then b.
func (m Multiplication) Facts() []string {
	var out []string
	for a := m.From; a <= m.To; a++ {
		for b := a; b <= m.To; b++ {
			out = append(out, FactKey(a, b))
		}
	}
	return out
}

// Weight is how strongly a fact is favoured: unseen facts and facts that
// are often wrong, slow or recently wrong come up more.
func Weight(s Stat) float64 {
	if s.Attempts == 0 {
		return 3
	}
	w := 1 + 6*float64(s.Wrong)/float64(s.Attempts)
	w += min(float64(s.AvgMS())/2000, 3) // slow: up to +3 at 6 s
	if s.Streak == 0 {
		w += 2 // the last answer was wrong
	}
	if MasteryOf(s) == LevelMastered {
		w /= 2
	}
	return w
}

// NewItems implements Game: n distinct facts drawn by Weight without
// replacement, each shown in a random order.
func (m Multiplication) NewItems(rng *rand.Rand, stats map[string]Stat, n int) []Item {
	type cand struct {
		a, b int
		w    float64
	}
	var cs []cand
	for a := m.From; a <= m.To; a++ {
		for b := a; b <= m.To; b++ {
			cs = append(cs, cand{a, b, Weight(stats[FactKey(a, b)])})
		}
	}
	items := make([]Item, 0, n)
	for len(items) < n && len(cs) > 0 {
		var total float64
		for _, c := range cs {
			total += c.w
		}
		x := rng.Float64() * total
		i := 0
		for ; i < len(cs)-1; i++ {
			if x < cs[i].w {
				break
			}
			x -= cs[i].w
		}
		c := cs[i]
		cs = append(cs[:i], cs[i+1:]...)
		a, b := c.a, c.b
		if rng.IntN(2) == 1 {
			a, b = b, a
		}
		items = append(items, Item{Fact: FactKey(a, b), Prompt: fmt.Sprintf("%d × %d", a, b), Answer: a * b})
	}
	return items
}

var _ Game = Multiplication{}
