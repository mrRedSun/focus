package game

import (
	"fmt"
	"math/rand/v2"
	"strconv"
)

const multiplicationName = "multiplication"

// Multiplication asks a×b, with harder products in each stage. A fact is the
// unordered pair ("3x7"), shown in a random order.
type Multiplication struct{}

// NewMultiplication is the game over multiplicationStages.
func NewMultiplication() Multiplication { return Multiplication{} }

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

// pairs lists the pairs a ≤ b of a stage, by a then b.
func (Multiplication) pairs(stage int) [][2]int {
	st := multiplicationStages[stage-1]
	var out [][2]int
	for a := st.a.from; a <= st.a.to; a++ {
		for b := max(a, st.b.from); b <= st.b.to; b++ {
			out = append(out, [2]int{a, b})
		}
	}
	return out
}

// Facts implements Game: every pair, by stage.
func (m Multiplication) Facts() []Fact {
	var out []Fact
	for stage := 1; stage <= Stages; stage++ {
		for _, p := range m.pairs(stage) {
			out = append(out, Fact{
				Key: FactKey(p[0], p[1]), Label: product(p[0], p[1]), Answer: strconv.Itoa(p[0] * p[1]),
				Limit: multiplicationStages[stage-1].limit,
			})
		}
	}
	return out
}

// NewItems implements Game: distinct pairs of the stage drawn by Weight, each
// shown in a random order.
func (m Multiplication) NewItems(rng *rand.Rand, d Draw) []Item {
	limit := multiplicationStages[d.Stage-1].limit
	seen, used := d.Stats[m.Name()], d.used(m.Name())
	var cs []candidate[[2]int]
	for _, p := range m.pairs(d.Stage) {
		if key := FactKey(p[0], p[1]); !used[key] {
			cs = append(cs, candidate[[2]int]{p, Weight(seen[key], limit)})
		}
	}
	items := make([]Item, 0, d.N)
	for _, p := range draw(rng, cs, d.N) {
		a, b := p[0], p[1]
		if rng.IntN(2) == 1 {
			a, b = b, a
		}
		items = append(items, Item{
			Game: m.Name(), Fact: FactKey(a, b), Kind: KindNumber, Prompt: product(a, b), Answer: strconv.Itoa(a * b),
			Stage: d.Stage, Clock: Clock{Limit: limit, FullSpeed: multiplicationFullSpeed},
		})
	}
	return items
}

var _ Game = Multiplication{}
