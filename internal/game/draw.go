package game

import (
	"math/rand/v2"
	"time"
)

// newWeight is the weight of a fact that was never asked. A little-known
// country weighs only rareNewWeight until it was, so that those already met
// come back more often than new ones appear.
const (
	newWeight     = 3
	rareNewWeight = 1
)

// Weight is how strongly a fact is favoured: unseen facts and facts that
// are often wrong, slow for their time limit or recently wrong come up more.
func Weight(s Stat, limit time.Duration) float64 {
	if s.Attempts == 0 {
		return newWeight
	}
	w := 1 + 6*float64(s.Wrong)/float64(s.Attempts)
	w += min(4*float64(s.AvgMS())/float64(limit.Milliseconds()), 3) // slow: up to +3 at three quarters of the limit
	if s.Streak == 0 {
		w += 2 // the last answer was wrong
	}
	if MasteryOf(s, limit) == LevelMastered {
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
