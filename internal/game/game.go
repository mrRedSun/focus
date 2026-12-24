// Package game holds the practice games that earn minutes during a block:
// a small Game interface, the round rules shared by every game, and the games
// themselves: multiplication, flags, capitals and a mix of the three.
// Everything here is pure; the service stores rounds and statistics and
// decides rewards.
package game

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Kind is how a question is answered.
type Kind string

const (
	// KindNumber questions are answered by typing a whole number.
	KindNumber Kind = "number"
	// KindChoice questions are answered by picking one of the options.
	KindChoice Kind = "choice"
)

// OptionCount is the number of options of a choice question.
const OptionCount = 4

// Item is one question of a round.
type Item struct {
	// Game is the game the question comes from, whose statistics it counts
	// for. In a mixed round it is not the round's game.
	Game string `json:"game"`
	// Fact identifies what is practised (for multiplication the unordered
	// pair, so 3×7 and 7×3 share statistics).
	Fact   string `json:"fact"`
	Kind   Kind   `json:"kind"`
	Prompt string `json:"prompt"`
	Answer string `json:"answer"`
	// Options are the texts to pick from, Answer among them, in the order
	// they are shown. Only for KindChoice.
	Options []string `json:"options,omitempty"`
	// Stage is the part of the round the question belongs to, from 1.
	Stage int `json:"stage"`
	// Clock times the first answer.
	Clock Clock `json:"clock"`
}

// check reports whether text answers the question; the error says why it
// is not an answer at all.
func (it Item) check(text string) (bool, error) {
	if it.Kind == KindChoice {
		if !slices.Contains(it.Options, text) {
			return false, ErrNotAnOption
		}
		return text == it.Answer, nil
	}
	n, err := ParseAnswer(text)
	return err == nil && strconv.Itoa(n) == it.Answer, err
}

// Stat is a person's record for one fact.
type Stat struct {
	Fact     string
	Attempts int
	Wrong    int
	// Streak is the number of correct answers in a row, latest last.
	Streak int
	// TotalMS is the summed answer time (each answer capped at MaxAnswerTime).
	TotalMS int64
	LastAt  time.Time
}

// MaxAnswerTime caps one answer's time in the statistics, so a question
// left open while the person did something else does not count as slow
// forever.
const MaxAnswerTime = 60 * time.Second

// AvgMS is the average answer time, 0 without attempts.
func (s Stat) AvgMS() int64 {
	if s.Attempts == 0 {
		return 0
	}
	return s.TotalMS / int64(s.Attempts)
}

// Record adds one answer to the statistics.
func (s Stat) Record(correct bool, took time.Duration, at time.Time) Stat {
	s.Attempts++
	if correct {
		s.Streak++
	} else {
		s.Wrong++
		s.Streak = 0
	}
	s.TotalMS += min(max(took, 0), MaxAnswerTime).Milliseconds()
	s.LastAt = at
	return s
}

// Stats are a person's records by game and fact.
type Stats map[string]map[string]Stat

// Fact is one thing a game practises.
type Fact struct {
	// Key identifies the fact within its game.
	Key string
	// Label and Answer are the fact in words: "France" and "Paris".
	Label  string
	Answer string
	// Region is the part of the world, "" when the game has none.
	Region string
	// Limit is the time limit of the stage the fact belongs to, against
	// which answers are fast or slow.
	Limit time.Duration
}

// Draw says which questions a stage of a round needs.
type Draw struct {
	// Stage is the difficulty, from 1 to Stages.
	Stage int
	// N is the number of questions.
	N     int
	Stats Stats
	// Asked are the questions of the round so far; their facts are not
	// asked again.
	Asked []Item
}

// used returns the facts of a game already asked.
func (d Draw) used(game string) map[string]bool {
	out := map[string]bool{}
	for _, it := range d.Asked {
		if it.Game == game {
			out[it.Fact] = true
		}
	}
	return out
}

// Game is a practice game. Implementations must be safe for concurrent use.
type Game interface {
	// Name identifies the game in URLs and storage.
	Name() string
	// Facts lists every fact the game keeps statistics for, in display
	// order. A game made of other games has none of its own.
	Facts() []Fact
	// Sources names the games its questions come from: itself, or the
	// games it is made of.
	Sources() []string
	// NewItems picks a stage's questions, favouring facts the statistics
	// of the sources show as weak.
	NewItems(rng *rand.Rand, d Draw) []Item
}

// Pictured is a Game whose questions show a picture.
type Pictured interface {
	Game
	// Picture is the SVG image shown with the question about a fact.
	Picture(fact string) ([]byte, error)
}

// All returns the games in display order.
func All() []Game {
	m, f, c := NewMultiplication(), NewFlags(), NewCapitals()
	return []Game{m, f, c, NewMixed(m, f, c)}
}

// Level is how well a fact is known.
type Level string

const (
	LevelNew      Level = "new"
	LevelLearning Level = "learning"
	LevelGood     Level = "good"
	LevelMastered Level = "mastered"
)

// MasteryOf grades a fact: mastered after three correct answers in a row
// in half its time limit or less on average, good after a correct last
// answer with at least 70% correct overall, learning otherwise.
func MasteryOf(s Stat, limit time.Duration) Level {
	switch {
	case s.Attempts == 0:
		return LevelNew
	case s.Streak >= 3 && s.AvgMS() <= limit.Milliseconds()/2:
		return LevelMastered
	case s.Streak >= 1 && (s.Attempts-s.Wrong)*10 >= s.Attempts*7:
		return LevelGood
	}
	return LevelLearning
}

// ErrBadAnswer is returned for a typed answer that is not a whole number;
// it is not counted.
var ErrBadAnswer = errors.New("type a whole number")

// ErrNotAnOption is returned for an answer to a choice question that is not
// one of its options; it is not counted.
var ErrNotAnOption = errors.New("pick one of the options")

// ParseAnswer reads a typed answer: digits only, at most four.
func ParseAnswer(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 4 || strings.Trim(s, "0123456789") != "" {
		return 0, ErrBadAnswer
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, ErrBadAnswer
	}
	return n, nil
}

func shuffle[T any](rng *rand.Rand, s []T) {
	rng.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
}
