package game

import (
	"fmt"
	"math/rand/v2"
	"strconv"
)

const multiplicationName = "multiplication"

// Multiplication asks a×b for factors From to To. A fact is the unordered
// pair ("3x7"), shown in a random order.
type Multiplication struct {
	From, To int
}

// NewMultiplication is the built game: 3×3 to 12×12.
func NewMultiplication() Multiplication { return Multiplication{From: 3, To: 12} }

// Name implements Game.
func (Multiplication) Name() string { return multiplicationName }

// Sources implements Game.
func (m Multiplication) Sources() []string { return []string{m.Name()} }

// FactKey is the fact of a×b.
func FactKey(a, b int) string {
	if a > b {
		a, b = b, a
	}
	return fmt.Sprintf("%dx%d", a, b)
}

func product(a, b int) string { return fmt.Sprintf("%d × %d", a, b) }

// pairs lists every pair a ≤ b, by a then b.
func (m Multiplication) pairs() [][2]int {
	var out [][2]int
	for a := m.From; a <= m.To; a++ {
		for b := a; b <= m.To; b++ {
			out = append(out, [2]int{a, b})
		}
	}
	return out
}

// Facts implements Game: every pair a ≤ b, by a then b.
func (m Multiplication) Facts() []Fact {
	var out []Fact
	for _, p := range m.pairs() {
		out = append(out, Fact{Key: FactKey(p[0], p[1]), Label: product(p[0], p[1]), Answer: strconv.Itoa(p[0] * p[1])})
	}
	return out
}

// NewItems implements Game: n distinct facts drawn by Weight, each shown in
// a random order.
func (m Multiplication) NewItems(rng *rand.Rand, stats Stats, n int) []Item {
	seen := stats[m.Name()]
	var cs []candidate[[2]int]
	for _, p := range m.pairs() {
		cs = append(cs, candidate[[2]int]{p, Weight(seen[FactKey(p[0], p[1])])})
	}
	items := make([]Item, 0, n)
	for _, p := range draw(rng, cs, n) {
		a, b := p[0], p[1]
		if rng.IntN(2) == 1 {
			a, b = b, a
		}
		items = append(items, Item{
			Game: m.Name(), Fact: FactKey(a, b), Kind: KindNumber, Prompt: product(a, b), Answer: strconv.Itoa(a * b),
		})
	}
	return items
}

var _ Game = Multiplication{}
