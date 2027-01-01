package game

import (
	"slices"
	"time"

	"github.com/mrRedSun/focus/internal/countries"
)

// The numbers of the game rules. A round (one whole game) has Stages stages
// of StageSize questions, each stage harder than the one before.
const (
	Stages    = 3
	StageSize = 6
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
	{span{3, 9}, span{3, 9}, 8 * time.Second},
	{span{3, 9}, span{10, 12}, 10 * time.Second},
	{span{3, 6}, span{13, 19}, 12 * time.Second},
}

// The time limits of the country games, the same in every stage.
const (
	flagLimit    = 7 * time.Second
	capitalLimit = 8 * time.Second
)

// tierMix is how many countries of each familiarity tier, widely known first,
// each stage of a country game asks about, so that little-known ones are
// spread among familiar ones. The country games of a mixed round share one
// stage's mix.
var tierMix = [Stages][countries.LittleKnown]int{{4, 2, 0}, {3, 2, 1}, {2, 2, 2}}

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

// Earned is the whole minutes of a reward the stars give: each star an equal
// share, rounded up, because only whole minutes are charged.
func Earned(stars, rewardMin int) int {
	return (rewardMin*stars + MaxStars() - 1) / MaxStars()
}
