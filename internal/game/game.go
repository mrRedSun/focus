// Package game holds the practice games that earn minutes during a block:
// a small Game interface, the round rules shared by every game, and the games
// themselves: multiplication, flags, capitals and a mix of the three.
// Everything here is pure; the service stores rounds and statistics and
// decides rewards.
package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
)

// RoundSize is the number of questions in a round.
const RoundSize = 10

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
}

// UnmarshalJSON also reads the questions of rounds stored when
// multiplication was the only game: without a game and a kind, and with a
// number as the answer.
func (it *Item) UnmarshalJSON(b []byte) error {
	*it = Item{} // a reused slice element still holds its old question
	type plain Item
	in := struct {
		*plain
		Answer json.RawMessage `json:"answer"`
	}{plain: (*plain)(it)}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	if it.Kind != "" {
		return json.Unmarshal(in.Answer, &it.Answer)
	}
	var n int
	if err := json.Unmarshal(in.Answer, &n); err != nil {
		return fmt.Errorf("answer of a question without a kind: %w", err)
	}
	it.Game, it.Kind, it.Answer = multiplicationName, KindNumber, strconv.Itoa(n)
	return nil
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
	// NewItems picks a round's questions, favouring facts the statistics
	// of the sources show as weak.
	NewItems(rng *rand.Rand, stats Stats, n int) []Item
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
// at four seconds or less on average, good after a correct last answer with
// at least 70% correct overall, learning otherwise.
func MasteryOf(s Stat) Level {
	switch {
	case s.Attempts == 0:
		return LevelNew
	case s.Streak >= 3 && s.AvgMS() <= 4000:
		return LevelMastered
	case s.Streak >= 1 && (s.Attempts-s.Wrong)*10 >= s.Attempts*7:
		return LevelGood
	}
	return LevelLearning
}

// ErrStale is returned for an answer to a question that is not the current
// one (a replayed or duplicated request).
var ErrStale = errors.New("this question was already answered")

// ErrFinished is returned for an answer to a finished round.
var ErrFinished = errors.New("the round is over")

// ErrBadAnswer is returned for a typed answer that is not a whole number;
// it is not counted.
var ErrBadAnswer = errors.New("type a whole number")

// ErrNotAnOption is returned for an answer to a choice question that is not
// one of its options; it is not counted.
var ErrNotAnOption = errors.New("pick one of the options")

// Round is the server-side state of a round. The browser only ever sees the
// current prompt and the outcome of its answers.
type Round struct {
	Items []Item `json:"items"`
	// Queue holds the indexes of the items still to answer correctly; the
	// first is the current question.
	Queue []int `json:"queue"`
	// Seq numbers the questions asked so far; an answer must name the
	// current one.
	Seq      int `json:"seq"`
	Answered int `json:"answered"`
	Wrong    int `json:"wrong"`
	// Missed holds the indexes of the items answered wrong and not yet
	// answered right.
	Missed []int `json:"missed,omitempty"`
}

// Retry is how many missed questions still wait to be answered right.
func (r Round) Retry() int { return len(r.Missed) }

// NewRound starts a round over items.
func NewRound(items []Item) Round {
	r := Round{Items: items, Queue: make([]int, len(items)), Seq: 1}
	for i := range items {
		r.Queue[i] = i
	}
	return r
}

// Done reports whether every item was answered correctly.
func (r Round) Done() bool { return len(r.Queue) == 0 }

// Current is the question being asked; ok is false when the round is done.
func (r Round) Current() (Item, bool) {
	if r.Done() {
		return Item{}, false
	}
	return r.Items[r.Queue[0]], true
}

// Correct counts the items answered correctly.
func (r Round) Correct() int { return len(r.Items) - len(r.Queue) }

// requeueGap is how many other questions come before a wrongly answered
// one is asked again (fewer when fewer are left).
const requeueGap = 2

// Outcome is the result of one answer.
type Outcome struct {
	Item    Item
	Correct bool
	// Won is set when this answer finished the round.
	Won bool
}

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

// Answer checks the answer to question seq. A wrong answer moves the
// question back by requeueGap so it comes back later in the round, with its
// options in a new order; the round is won when every question has been
// answered correctly.
func (r *Round) Answer(rng *rand.Rand, seq int, text string) (Outcome, error) {
	if r.Done() {
		return Outcome{}, ErrFinished
	}
	if seq != r.Seq {
		return Outcome{}, ErrStale
	}
	idx := r.Queue[0]
	it := r.Items[idx]
	correct, err := it.check(text)
	if err != nil {
		return Outcome{}, err
	}
	r.Seq++
	r.Answered++
	if correct {
		r.Queue = r.Queue[1:]
		r.Missed = slices.DeleteFunc(r.Missed, func(i int) bool { return i == idx })
		return Outcome{Item: it, Correct: true, Won: r.Done()}, nil
	}
	r.Wrong++
	if !slices.Contains(r.Missed, idx) {
		r.Missed = append(r.Missed, idx)
	}
	r.requeue(rng)
	return Outcome{Item: it}, nil
}

// requeue moves the current question back by requeueGap.
func (r *Round) requeue(rng *rand.Rand) {
	idx, rest := r.Queue[0], r.Queue[1:]
	r.Queue = slices.Insert(slices.Clone(rest), min(requeueGap, len(rest)), idx)
	options := slices.Clone(r.Items[idx].Options)
	shuffle(rng, options)
	r.Items[idx].Options = options
}

func shuffle[T any](rng *rand.Rand, s []T) {
	rng.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
}
