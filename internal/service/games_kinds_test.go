package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/game"
)

var gameNames = []string{"multiplication", "flags", "capitals", "mixed"}

// Every game earns the same break.
func TestEveryGameGivesTheSameGrant(t *testing.T) {
	for _, name := range gameNames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newGameFixture(t)
			v := f.startGame(t, name, groupPtr(f.reddit.ID))
			if v.Game != name || !v.Rewarded || v.Total != game.RoundSize {
				t.Fatalf("round = %+v", v)
			}
			res := f.win(t, v.ID)
			if res.Grant == nil || !res.Grant.Start.Equal(f.now) || !res.Grant.Until.Equal(f.now.Add(5*time.Minute)) || f.runner.kicks != 1 {
				t.Fatalf("grant = %+v, %d kicks", res.Grant, f.runner.kicks)
			}
			over := res.Round
			if over.QuestionGame != "" || over.Kind != "" || over.Prompt != "" || over.Options != nil || over.HasImage {
				t.Fatalf("a finished round shows a question: %+v", over)
			}
		})
	}
}

func TestTheDailyMaximumCountsAllGamesTogether(t *testing.T) {
	f := newGameFixture(t)
	f.reddit.Reward = domain.Reward{Minutes: 1, Rounds: len(gameNames)}
	if err := f.s.UpdateGroup(context.Background(), f.reddit, t0); err != nil {
		t.Fatal(err)
	}
	for _, name := range gameNames {
		if res := f.win(t, f.startGame(t, name, groupPtr(f.reddit.ID)).ID); res.Grant == nil {
			t.Fatalf("%s earned nothing: %q", name, res.NoReward)
		}
	}
	for _, name := range gameNames {
		st, err := f.g.Status(context.Background(), name, f.person.ID, groupPtr(f.reddit.ID))
		if err != nil || st.Eligibility.Reason != NoRewardCapReached || st.Eligibility.RoundsToday != len(gameNames) {
			t.Fatalf("%s after the maximum: %+v %v", name, st.Eligibility, err)
		}
	}
}

func TestMixedAnswersCountForTheQuestionsOwnGame(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	v := f.startGame(t, "mixed", nil)
	asked := map[string]map[string]int{} // wrong answers by game and fact
	for miss := true; ; miss = false {
		_, it := f.question(t, v.ID)
		if asked[it.Game] == nil {
			asked[it.Game] = map[string]int{}
		}
		if miss {
			asked[it.Game][it.Fact]++
		} else {
			asked[it.Game][it.Fact] += 0
		}
		if f.answer(t, v.ID, miss).Won {
			break
		}
	}
	for _, name := range gameNames {
		rows, err := f.s.FactStats(ctx, f.person.ID, name)
		if err != nil || len(rows) != len(asked[name]) {
			t.Fatalf("%s: %d facts stored, %d asked (%v)", name, len(rows), len(asked[name]), err)
		}
		for _, r := range rows {
			if wrong, ok := asked[name][r.Fact]; !ok || r.Wrong != wrong || r.Attempts != wrong+1 {
				t.Fatalf("%s: stored %+v, wrong answers %d", name, r, wrong)
			}
		}
	}
	if len(asked) != 3 {
		t.Fatalf("games asked: %v", asked)
	}
	if st, err := f.g.Status(ctx, "mixed", f.person.ID, nil); err != nil || len(st.Mastery) != 0 {
		t.Fatalf("mixed mastery = %v %v", st.Mastery, err)
	}
}

func TestOverviewCountsWhatIsKnown(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	f.win(t, f.startGame(t, "flags", nil).ID)
	running := f.startGame(t, "capitals", nil)
	ov, err := f.g.Overview(ctx, f.person.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	total := map[string]int{}
	for _, g := range ov.Games {
		names = append(names, g.Name)
		total[g.Name] = g.Total
		sum := 0
		for _, n := range g.Levels {
			sum += n
		}
		if sum != g.Total {
			t.Errorf("%s: levels %v do not add up to %d", g.Name, g.Levels, g.Total)
		}
	}
	if !slices.Equal(names, gameNames) || total["multiplication"] != 55 || total["flags"] != 195 || total["capitals"] != 192 || total["mixed"] != 442 {
		t.Fatalf("games %v, totals %v", names, total)
	}
	if f, m := ov.Games[1].Levels, ov.Games[3].Levels; f[game.LevelGood] != 10 || f[game.LevelNew] != 185 || m[game.LevelGood] != 10 || m[game.LevelNew] != 432 {
		t.Fatalf("flags %v, mixed %v", f, m)
	}
	if ov.Active == nil || ov.Active.ID != running.ID || ov.Eligibility.Reason != NoRewardNoGroup {
		t.Fatalf("active %+v, eligibility %+v", ov.Active, ov.Eligibility)
	}
	// A round that can earn minutes would replace it, so it is not offered.
	if ov, _ = f.g.Overview(ctx, f.person.ID, groupPtr(f.reddit.ID)); ov.Active != nil || !ov.Eligibility.Rewardable {
		t.Fatalf("active %+v, eligibility %+v", ov.Active, ov.Eligibility)
	}
	if _, err := f.g.Overview(ctx, 999, nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown person: %v", err)
	}
}

// One round at a time: another game ends the round in progress, also one
// that could have earned minutes, and only the same game resumes it.
func TestStartingAnotherGameAbandonsTheRound(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	flags := f.startGame(t, "flags", groupPtr(f.reddit.ID))
	if st, _ := f.g.Status(ctx, "multiplication", f.person.ID, groupPtr(f.reddit.ID)); st.Active != nil {
		t.Fatalf("the multiplication page offers the flags round: %+v", st.Active)
	}
	if again := f.startGame(t, "flags", groupPtr(f.reddit.ID)); again.ID != flags.ID {
		t.Fatal("the same game did not resume the round")
	}
	mixed := f.startGame(t, "mixed", groupPtr(f.reddit.ID))
	if mixed.ID == flags.ID || mixed.Game != "mixed" || !mixed.Rewarded {
		t.Fatalf("round = %+v", mixed)
	}
	if r, _ := f.s.GetRound(ctx, flags.ID); r.Status != domain.RoundAbandoned {
		t.Fatalf("flags round is %s", r.Status)
	}
}

func TestOnlyTheCurrentFlagQuestionHasAPicture(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	refused := func(id string, seq int, why string) {
		t.Helper()
		if _, err := f.g.Picture(ctx, id, seq); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s: %v", why, err)
		}
	}
	v := f.startGame(t, "flags", nil)
	if img, err := f.g.Picture(ctx, v.ID, 1); err != nil || len(img) == 0 || !v.HasImage {
		t.Fatalf("current question: %v", err)
	}
	refused(v.ID, 2, "a later question")
	f.answer(t, v.ID, false)
	refused(v.ID, 1, "an earlier question")
	if _, err := f.g.Picture(ctx, v.ID, 2); err != nil {
		t.Fatalf("the next question: %v", err)
	}
	last := f.win(t, v.ID).Round
	refused(v.ID, last.Seq, "a finished round")

	c := f.startGame(t, "capitals", nil)
	if c.HasImage {
		t.Fatal("a capital question has an image")
	}
	refused(c.ID, 1, "another kind of question")

	e := f.startGame(t, "flags", nil)
	f.now = f.now.Add(RoundLifetime)
	refused(e.ID, 1, "an expired round")
	refused("00000000000000000000000000000000", 1, "an unknown round")
}

// A round the previous version left open is played to its end.
func TestARoundOfThePreviousVersionCanBeFinished(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	old := domain.GameRound{
		ID: "0123456789abcdef0123456789abcdef", Person: f.person.ID, Group: groupPtr(f.reddit.ID), Game: "multiplication",
		Status: domain.RoundActive, Rewarded: true, StartedAt: f.now, ExpiresAt: f.now.Add(RoundLifetime), AskedAt: f.now, Seq: 3,
		State: []byte(`{"items":[{"fact":"3x3","prompt":"3 × 3","answer":9},{"fact":"7x8","prompt":"8 × 7","answer":56},{"fact":"4x5","prompt":"4 × 5","answer":20}],"queue":[2,1],"seq":3,"answered":2,"wrong":1,"missed":[1]}`),
	}
	if err := f.s.CreateRound(ctx, old); err != nil {
		t.Fatal(err)
	}
	st, err := f.g.Status(ctx, "multiplication", f.person.ID, groupPtr(f.reddit.ID))
	if err != nil || st.Active == nil || st.Active.Prompt != "4 × 5" || st.Active.Kind != game.KindNumber ||
		st.Active.QuestionGame != "multiplication" || st.Active.Retry != 1 {
		t.Fatalf("active = %+v %v", st.Active, err)
	}
	res := f.win(t, old.ID)
	if res.Grant == nil || res.Expected != "56" || res.Round.Answered != 4 {
		t.Fatalf("win = %+v", res)
	}
	if rows, _ := f.s.FactStats(ctx, f.person.ID, "multiplication"); len(rows) != 2 {
		t.Fatalf("statistics = %+v", rows)
	}
}
