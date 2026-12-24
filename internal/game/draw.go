package game

import "math/rand/v2"

// newWeight is the weight of a fact that was never asked.
const newWeight = 3

// Weight is how strongly a fact is favoured: unseen facts and facts that
// are often wrong, slow or recently wrong come up more.
func Weight(s Stat) float64 {
	if s.Attempts == 0 {
		return newWeight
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

// candidate is a T that may be asked, and how strongly it is favoured.
type candidate[T any] struct {
	value  T
	weight float64
}

// draw picks n candidates at random by weight, without replacement. It
// uses up cs.
func draw[T any](rng *rand.Rand, cs []candidate[T], n int) []T {
	out := make([]T, 0, n)
	for len(out) < n && len(cs) > 0 {
		var total float64
		for _, c := range cs {
			total += c.weight
		}
		x := rng.Float64() * total
		i := 0
		for ; i < len(cs)-1; i++ {
			if x < cs[i].weight {
				break
			}
			x -= cs[i].weight
		}
		out = append(out, cs[i].value)
		cs = append(cs[:i], cs[i+1:]...)
	}
	return out
}
