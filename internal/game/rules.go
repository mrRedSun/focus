package game

import (
	"slices"
	"time"
)

// The numbers of the game rules. A round (one whole game) has Stages stages
// of StageSize questions, each stage harder than the one before.
const (
	Stages    = 3
	StageSize = 10
	// RoundSize is the number of questions in a round.
	RoundSize = Stages * StageSize

	// Lifetime is how long a round can be played before it expires.
	Lifetime = 20 * time.Minute

	// A right first answer gives rightPoints, and up to speedPoints more
	// (see Clock).
	rightPoints = 50
	speedPoints = 50

	// tolerance is how long after the time limit an answer still counts,
	// for the network.
	tolerance = time.Second

	// Of ten countries in a stage, focusTenths have the stage's
	// familiarity; the others are from the other tiers.
	focusTenths = 8
)

// starPercents are the shares of the points that give 1, 2, … stars.
var starPercents = []int{40, 50, 60, 70, 85}

// Clock is the time for the first answer to a question. The points for
// speed are full up to FullSpeed, then fall evenly to none at Limit.
type Clock struct {
	Limit     time.Duration `json:"limit_ns"`
	FullSpeed time.Duration `json:"full_speed_ns"`
}

// speed is the points for the speed of a right answer.
func (c Clock) speed(took time.Duration) int {
	switch {
	case took <= c.FullSpeed:
		return speedPoints
	case took >= c.Limit:
		return 0
	}
	return int(speedPoints * (c.Limit - took) / (c.Limit - c.FullSpeed))
}

// multiplicationFullSpeed is the time for a product with full speed points,
// the same in every stage.
const multiplicationFullSpeed = 5 * time.Second

// span is a range of factors, both ends included.
type span struct{ from, to int }

// multiplicationStages are the factors and the time limit of each stage.
// The stages have no product in common.
var multiplicationStages = [Stages]struct {
	a, b  span
	limit time.Duration
}{
	{span{3, 12}, span{3, 12}, 8 * time.Second},
	{span{3, 9}, span{13, 19}, 12 * time.Second},
	{span{13, 19}, span{13, 19}, 25 * time.Second},
}

// The time limits of each stage of the country games. Stage n asks mostly
// about countries of familiarity tier n.
var (
	flagLimits    = [Stages]time.Duration{6 * time.Second, 6 * time.Second, 5 * time.Second}
	capitalLimits = [Stages]time.Duration{8 * time.Second, 7 * time.Second, 6 * time.Second}
)

// MaxStars is the number of stars for the whole reward.
func MaxStars() int { return len(starPercents) }

// StarPercents returns the shares of the points, in percent, that give 1, 2,
// … stars.
func StarPercents() []int { return slices.Clone(starPercents) }

// StarsFor is how many stars a score out of maxScore gives.
func StarsFor(score, maxScore int) int {
	n := 0
	for _, p := range starPercents {
		if maxScore > 0 && score*100 >= p*maxScore {
			n++
		}
	}
	return n
}

// Earned is the part of a reward the stars give: each an equal share.
func Earned(stars int, reward time.Duration) time.Duration {
	return reward * time.Duration(stars) / time.Duration(MaxStars())
}
