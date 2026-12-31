package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/game"
)

// playFor plays a round to its end with exactly the given number of right
// first answers at once, 100 points each, and misses on the others.
func (f *gameFixture) playFor(t *testing.T, id string, right int) AnswerResult {
	t.Helper()
	first := map[string]bool{}
	for {
		seq, it := f.question(t, id)
		key := it.Game + it.Fact
		text := it.Answer
		if !first[key] {
			first[key] = true
			if len(first) > right {
				text = wrongText(it)
			}
		}
		res, err := f.g.Answer(context.Background(), id, Answer{Seq: seq, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		if res.Won {
			return res
		}
	}
}

func TestTheStarsDecideTheLengthOfTheBreak(t *testing.T) {
	// 8 of 18 are 44%, 9 are 50%, 11 are 61%, 13 are 72%, 16 are 89%.
	for stars, right := range []int{7, 8, 9, 11, 13, 16} {
		for _, reward := range []int{5, 3} {
			t.Run(fmt.Sprintf("%d stars of %d minutes", stars, reward), func(t *testing.T) {
				t.Parallel()
				f := newGameFixture(t)
				ctx := context.Background()
				f.reddit.Reward = domain.Reward{Minutes: reward, Rounds: 5}
				if err := f.s.UpdateGroup(ctx, f.reddit, t0); err != nil {
					t.Fatal(err)
				}
				res := f.playFor(t, f.start(t, groupPtr(f.reddit.ID)).ID, right)
				want := time.Duration(reward*stars) * time.Minute / 5
				if res.Result == nil || *res.Result != (RoundResult{Score: right * 100, MaxScore: 1800, Stars: stars, Earned: want}) {
					t.Fatalf("result = %+v, want %d stars and %v", res.Result, stars, want)
				}
				grants, err := f.s.Grants(ctx, f.now)
				if err != nil {
					t.Fatal(err)
				}
				st, err := f.g.Status(ctx, "multiplication", f.person.ID, groupPtr(f.reddit.ID))
				if err != nil {
					t.Fatal(err)
				}
				if stars == 0 {
					if res.Grant != nil || res.NoReward != NoRewardLowScore || len(grants) != 0 || st.Eligibility.RoundsToday != 0 || f.runner.kicks != 0 {
						t.Fatalf("without a star: grant %+v, reason %q, %d rounds today", res.Grant, res.NoReward, st.Eligibility.RoundsToday)
					}
					return
				}
				if res.Grant == nil || res.NoReward != "" || res.Grant.Until.Sub(res.Grant.Start) != want ||
					len(grants) != 1 || grants[0].Until.Sub(grants[0].Start) != want || st.Eligibility.RoundsToday != 1 {
					t.Fatalf("grant %+v, stored %+v, %d rounds today", res.Grant, grants, st.Eligibility.RoundsToday)
				}
			})
		}
	}
}

func TestAPracticeRoundHasStarsButNoBreak(t *testing.T) {
	f := newGameFixture(t)
	res := f.playFor(t, f.start(t, nil).ID, game.RoundSize)
	if *res.Result != (RoundResult{Score: 1800, MaxScore: 1800, Stars: 5}) || res.Grant != nil || res.NoReward != "" {
		t.Fatalf("result %+v, grant %+v, reason %q", res.Result, res.Grant, res.NoReward)
	}
}

// What was granted is reported, not what the stars are worth.
func TestTheEarnedTimeStopsAtTheBlockEnd(t *testing.T) {
	f := newGameFixture(t)
	f.now = time.Date(2026, 12, 22, 2, 58, 30, 0, time.UTC) // the block ends at 03:00
	res := f.playFor(t, f.start(t, groupPtr(f.reddit.ID)).ID, game.RoundSize)
	if res.Result.Stars != 5 || res.Result.Earned != 90*time.Second {
		t.Fatalf("result = %+v", res.Result)
	}
}

func TestTheStepsToTheRewardAreAlwaysListed(t *testing.T) {
	f := newGameFixture(t)
	for name, tc := range map[string]struct {
		group *domain.GroupID
		star  time.Duration
	}{
		"blocked": {groupPtr(f.reddit.ID), time.Minute}, "shadow": {groupPtr(f.youtube.ID), time.Minute}, "no group": {nil, 0},
	} {
		ov, err := f.g.Overview(context.Background(), f.person.ID, tc.group)
		if err != nil {
			t.Fatal(err)
		}
		steps := ov.Eligibility.Stars()
		for i, want := range []int{40, 50, 60, 70, 85} {
			if len(steps) != 5 || steps[i] != (StarReward{Stars: i + 1, MinPercent: want, Break: time.Duration(i+1) * tc.star}) {
				t.Fatalf("%s: steps = %+v", name, steps)
			}
		}
	}
}

func TestTheClockStartsWhenTheQuestionIsOnScreen(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	v := f.startGame(t, "flags", nil)
	if v.Clock == nil || v.Clock.Limit != 7*time.Second || v.Remaining != nil || v.Stage != 1 || v.StageTotal != 6 || v.Total != 18 || v.MaxScore != 1800 {
		t.Fatalf("round = %+v", v)
	}
	// Ten seconds pass before the question is on screen.
	f.now = f.now.Add(10 * time.Second)
	v, err := f.g.StartClock(ctx, v.ID, 1)
	if err != nil || v.Remaining == nil || *v.Remaining != 7*time.Second {
		t.Fatalf("started: %+v %v", v.Remaining, err)
	}
	f.now = f.now.Add(3 * time.Second)
	if v, err = f.g.StartClock(ctx, v.ID, 1); err != nil || *v.Remaining != 4*time.Second {
		t.Fatalf("a second report: %+v %v", v.Remaining, err)
	}
	if _, err := f.g.StartClock(ctx, v.ID, 2); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a report for another question: %v", err)
	}
	// Opened again, the round shows the running clock.
	if again := f.startGame(t, "flags", nil); again.ID != v.ID || *again.Remaining != 4*time.Second {
		t.Fatalf("resumed: %+v", again)
	}
	_, it := f.question(t, v.ID)
	res, err := f.g.Answer(ctx, v.ID, Answer{Seq: 1, Text: it.Answer})
	if err != nil || res.Points != 78 || res.SpeedPoints != 28 || res.Round.Score != 78 || res.Round.Remaining != nil || res.Result != nil {
		t.Fatalf("answer after 3 of 7 seconds: %+v %v", res, err)
	}
	if rows, _ := f.s.FactStats(ctx, f.person.ID, "flags"); len(rows) != 1 || rows[0].TotalMS != 3000 {
		t.Fatalf("the statistics count from the report: %+v", rows)
	}

	// Without a report the time counts from when the question was sent.
	f.now = f.now.Add(9 * time.Second)
	_, it = f.question(t, v.ID)
	res, err = f.g.Answer(ctx, v.ID, Answer{Seq: 2, Text: it.Answer})
	if err != nil || res.Correct || !res.TimedOut || res.Points != 0 || res.Expected != it.Answer || res.Round.Retry != 1 {
		t.Fatalf("a late answer: %+v %v", res, err)
	}
	res, err = f.g.Answer(ctx, v.ID, Answer{Seq: 3, TimedOut: true})
	if err != nil || res.Correct || !res.TimedOut || res.Round.Wrong != 2 {
		t.Fatalf("a clock that ran out: %+v %v", res, err)
	}

	if err := f.g.Abandon(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.g.StartClock(ctx, v.ID, 4); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a report for a finished round: %v", err)
	}
	if _, err := f.g.StartClock(ctx, "00000000000000000000000000000000", 1); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a report for an unknown round: %v", err)
	}
}

func TestTimeCannotRunOutOnAReturningQuestion(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	v := f.startGame(t, "capitals", nil)
	res := f.answer(t, v.ID, true)
	for res.Round.Clock != nil {
		res = f.answer(t, v.ID, false)
	}
	if _, err := f.g.Answer(ctx, v.ID, Answer{Seq: res.Round.Seq, TimedOut: true}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("timed out without a clock: %v", err)
	}
	// Its report is accepted and starts no clock.
	started, err := f.g.StartClock(ctx, v.ID, res.Round.Seq)
	if err != nil || started.Remaining != nil || started.Clock != nil {
		t.Fatalf("started: %+v %v", started, err)
	}
	f.now = f.now.Add(time.Minute)
	if res := f.answer(t, v.ID, false); !res.Correct || res.Points != 0 {
		t.Fatalf("returning question: %+v", res)
	}
}

// Rounds the previous versions left open end without an error, wherever
// they are met first; statistics stay.
func TestRoundsOfEarlierVersionsAreAbandoned(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	ctx := context.Background()
	states := map[string]string{
		"numbers only": `{"items":[{"fact":"3x3","prompt":"3 × 3","answer":9}],"queue":[0],"seq":1,"answered":0,"wrong":0}`,
		"untimed":      `{"items":[{"game":"multiplication","fact":"3x3","kind":"number","prompt":"3 × 3","answer":"9"}],"queue":[0],"seq":1,"answered":0,"wrong":0}`,
	}
	for name, state := range states {
		for action, do := range map[string]func(f *gameFixture) error{
			"overview": func(f *gameFixture) error {
				ov, err := f.g.Overview(ctx, f.person.ID, nil)
				if ov.Active != nil {
					return errors.New("still offered")
				}
				return err
			},
			"start": func(f *gameFixture) error {
				v, err := f.g.Start(ctx, "multiplication", f.person.ID, nil)
				if v.ID == id || v.Total != game.RoundSize {
					return errors.New("resumed")
				}
				return err
			},
			"answer": func(f *gameFixture) error {
				if _, err := f.g.Answer(ctx, id, Answer{Seq: 1, Text: "9"}); !errors.Is(err, domain.ErrConflict) {
					return fmt.Errorf("answered: %w", err)
				}
				return nil
			},
			"image": func(f *gameFixture) error {
				if _, err := f.g.Picture(ctx, id, 1); !errors.Is(err, domain.ErrNotFound) {
					return fmt.Errorf("image: %w", err)
				}
				return nil
			},
		} {
			t.Run(name+", "+action, func(t *testing.T) {
				t.Parallel()
				f := newGameFixture(t)
				if err := f.s.CreateRound(ctx, domain.GameRound{
					ID: id, Person: f.person.ID, Game: "multiplication", Status: domain.RoundActive,
					StartedAt: f.now, ExpiresAt: f.now.Add(15 * time.Minute), AskedAt: f.now, Seq: 1, State: []byte(state),
				}); err != nil {
					t.Fatal(err)
				}
				if err := do(f); err != nil {
					t.Fatal(err)
				}
				if r, _ := f.s.GetRound(ctx, id); r.Status != domain.RoundAbandoned {
					t.Fatalf("the round is %s", r.Status)
				}
			})
		}
	}
}

// racingStore lets another request change the round between a read and the
// write that depends on it.
type racingStore struct {
	GameStore
	before func()
}

func (s *racingStore) ReplaceState(ctx context.Context, id string, old, state []byte) (bool, error) {
	if before := s.before; before != nil {
		s.before = nil
		before()
	}
	return s.GameStore.ReplaceState(ctx, id, old, state)
}

func TestConcurrentStartReportsKeepTheFirst(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	v := f.startGame(t, "flags", nil)
	race := &racingStore{GameStore: f.s}
	f.g.store = race
	race.before = func() {
		f.now = f.now.Add(-time.Second)
		if _, err := f.g.StartClock(ctx, v.ID, 1); err != nil {
			t.Error(err)
		}
		f.now = f.now.Add(2 * time.Second)
	}
	got, err := f.g.StartClock(ctx, v.ID, 1)
	if err != nil || *got.Remaining != 5*time.Second {
		t.Fatalf("remaining %+v %v, want the clock of the first report", got.Remaining, err)
	}
	r, _ := f.s.GetRound(ctx, v.ID)
	var state game.Round
	if err := json.Unmarshal(r.State, &state); err != nil || !state.Started.Equal(f.now.Add(-2*time.Second)) {
		t.Fatalf("started %v, now %v (%v)", state.Started, f.now, err)
	}
}
