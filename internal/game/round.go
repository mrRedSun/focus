package game

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"time"
)

// ErrStale is returned for a question that is not the current one (a
// replayed or duplicated request).
var ErrStale = errors.New("this is not the current question")

// ErrFinished is returned for an answer to a finished round.
var ErrFinished = errors.New("the round is over")

// ErrNoClock is returned when time is said to have run out on a question
// that has no time limit; it is not counted.
var ErrNoClock = errors.New("this question has no time limit")

// ErrOutdated is returned for a stored round that was started under other
// rules and cannot be played on.
var ErrOutdated = errors.New("the round was started by another version")

// rulesVersion marks stored rounds. Raise it when a stored round can no
// longer be played on by the code. Rounds before it had no mark.
const rulesVersion = 1

// Round is the server-side state of a round. The browser only ever sees the
// current question and the outcome of its answers.
type Round struct {
	Rules int `json:"rules"`
	// Items are the questions, stage by stage.
	Items []Item `json:"items"`
	// Queue holds the indexes of the items still to answer correctly; the
	// first is the current question.
	Queue []int `json:"queue"`
	// Seq numbers the questions asked so far; an answer must name the
	// current one.
	Seq      int `json:"seq"`
	Answered int `json:"answered"`
	Wrong    int `json:"wrong"`
	Score    int `json:"score"`
	// Missed holds the indexes of the items answered wrong and not yet
	// answered right. They come back without a clock and without points.
	Missed []int `json:"missed,omitempty"`
	// Started is when the current question was first reported to be on
	// screen, zero before that.
	Started time.Time `json:"started,omitzero"`
}

// NewRound starts a round over items.
func NewRound(items []Item) Round {
	r := Round{Rules: rulesVersion, Items: items, Queue: make([]int, len(items)), Seq: 1}
	for i := range items {
		r.Queue[i] = i
	}
	return r
}

// Play starts a round of a game: StageSize questions for each stage, none
// asked twice.
func Play(g Game, rng *rand.Rand, stats Stats) Round {
	var items []Item
	for stage := 1; stage <= Stages; stage++ {
		items = append(items, g.NewItems(rng, Draw{Stage: stage, N: StageSize, Stats: stats, Asked: items})...)
	}
	return NewRound(items)
}

// ReadRound reads a stored round, or returns ErrOutdated.
func ReadRound(b []byte) (Round, error) {
	var mark struct {
		Rules int `json:"rules"`
	}
	if err := json.Unmarshal(b, &mark); err != nil {
		return Round{}, err
	}
	if mark.Rules != rulesVersion {
		return Round{}, ErrOutdated
	}
	var r Round
	err := json.Unmarshal(b, &r)
	return r, err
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

// Retry is how many missed questions still wait to be answered right.
func (r Round) Retry() int { return len(r.Missed) }

// MaxScore is the score of a round answered right and at once throughout.
func (r Round) MaxScore() int { return len(r.Items) * (rightPoints + speedPoints) }

// Stars is what the score is worth so far.
func (r Round) Stars() int { return StarsFor(r.Score, r.MaxScore()) }

// Stage is the current stage, the last one when the round is done, with how
// many of its questions were answered correctly and how many it has.
func (r Round) Stage() (stage, correct, total int) {
	if it, ok := r.Current(); ok {
		stage = it.Stage
	} else if len(r.Items) > 0 {
		stage = r.Items[len(r.Items)-1].Stage
	}
	for _, it := range r.Items {
		if it.Stage == stage {
			total++
		}
	}
	return stage, total - r.waiting(r.Queue, stage), total
}

// waiting counts the queued items of a stage.
func (r Round) waiting(queue []int, stage int) int {
	n := 0
	for _, i := range queue {
		if r.Items[i].Stage == stage {
			n++
		}
	}
	return n
}

// Clock is the time for the current question; ok is false when it has none:
// a missed question that came back is there to learn.
func (r Round) Clock() (c Clock, ok bool) {
	it, asking := r.Current()
	if !asking || slices.Contains(r.Missed, r.Queue[0]) {
		return Clock{}, false
	}
	return it.Clock, true
}

// Remaining is the time left for the current question; ok is false while
// its clock has not started and when it has none.
func (r Round) Remaining(now time.Time) (left time.Duration, ok bool) {
	c, ok := r.Clock()
	if !ok || r.Started.IsZero() {
		return 0, false
	}
	return min(max(c.Limit-now.Sub(r.Started), 0), c.Limit), true
}

// Start records that question seq is on screen, which starts its clock.
// Only the first report counts; changed says whether this was it.
func (r *Round) Start(seq int, now time.Time) (changed bool, err error) {
	if err := r.expects(seq); err != nil || !r.Started.IsZero() {
		return false, err
	}
	r.Started = now
	return true, nil
}

// Took is how long the current question has been open: since it was on
// screen, or without a report since it was sent.
func (r Round) Took(sent, now time.Time) time.Duration {
	if !r.Started.IsZero() {
		sent = r.Started
	}
	return now.Sub(sent)
}

func (r Round) expects(seq int) error {
	switch {
	case r.Done():
		return ErrFinished
	case seq != r.Seq:
		return ErrStale
	}
	return nil
}

// Reply is a player's answer to a question.
type Reply struct {
	Seq  int
	Text string
	// TimedOut says the clock ran out without an answer; Text is ignored.
	TimedOut bool
	// Took is how long the question was open.
	Took time.Duration
}

// Outcome is the result of one answer.
type Outcome struct {
	Item    Item
	Correct bool
	// TimedOut is set for a miss because the time was up, whatever the
	// answer was.
	TimedOut bool
	// Points is what the answer gave, SpeedPoints the part for speed.
	Points      int
	SpeedPoints int
	// Won is set when this answer finished the round.
	Won bool
}

// requeueGap is how many other questions come before a wrongly answered
// one is asked again (fewer when fewer are left in its stage).
const requeueGap = 2

// Answer checks the answer to the current question and gives the points for
// a right first answer. A wrong or late one is a miss: the question moves
// back by requeueGap within its stage and comes back with its options in a
// new order. The round is won when every question has been answered
// correctly, whatever the score.
func (r *Round) Answer(rng *rand.Rand, a Reply) (Outcome, error) {
	if err := r.expects(a.Seq); err != nil {
		return Outcome{}, err
	}
	idx := r.Queue[0]
	it := r.Items[idx]
	clock, timed := r.Clock()
	out := Outcome{Item: it}
	if a.TimedOut {
		if !timed {
			return Outcome{}, ErrNoClock
		}
		out.TimedOut = true
	} else {
		right, err := it.check(a.Text)
		if err != nil {
			return Outcome{}, err
		}
		out.TimedOut = timed && a.Took > clock.Limit+tolerance
		out.Correct = right && !out.TimedOut
	}
	r.Seq++
	r.Answered++
	r.Started = time.Time{}
	if !out.Correct {
		r.Wrong++
		if !slices.Contains(r.Missed, idx) {
			r.Missed = append(r.Missed, idx)
		}
		r.requeue(rng)
		return out, nil
	}
	if timed {
		out.SpeedPoints = clock.speed(a.Took)
		out.Points = rightPoints + out.SpeedPoints
		r.Score += out.Points
	}
	r.Queue = r.Queue[1:]
	r.Missed = slices.DeleteFunc(r.Missed, func(i int) bool { return i == idx })
	out.Won = r.Done()
	return out, nil
}

// requeue moves the current question back by requeueGap, but not into the
// next stage.
func (r *Round) requeue(rng *rand.Rand) {
	idx, rest := r.Queue[0], r.Queue[1:]
	at := min(requeueGap, r.waiting(rest, r.Items[idx].Stage))
	r.Queue = slices.Insert(slices.Clone(rest), at, idx)
	options := slices.Clone(r.Items[idx].Options)
	shuffle(rng, options)
	r.Items[idx].Options = options
}
