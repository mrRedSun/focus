package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/game"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/quota"
	"github.com/mrRedSun/focus/internal/store"
)

type gameFixture struct {
	s       *store.Store
	g       *Games
	runner  *fakeRunner
	person  domain.Person
	reddit  domain.Group
	youtube domain.Group
	led     *ledger.Ledger
	now     time.Time
}

// newGameFixture: Reddit is enforced and blocked until 04:00 Berlin
// (03:00 UTC on the 22nd); YouTube is in shadow mode.
func newGameFixture(t *testing.T) *gameFixture {
	t.Helper()
	s, led, alex, reddit, youtube := blockedReddit(t)
	reddit.Mode = domain.ModeEnforce
	if err := s.UpdateGroup(context.Background(), reddit, t0); err != nil {
		t.Fatal(err)
	}
	f := &gameFixture{s: s, runner: &fakeRunner{}, person: alex, reddit: reddit, youtube: youtube, led: led, now: t0}
	loc, _ := time.LoadLocation("Europe/Berlin")
	f.g = NewGames(s, led, f.runner, game.All(), loc,
		slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return f.now }, 1)
	return f
}

func (f *gameFixture) start(t *testing.T, group *domain.GroupID) RoundView {
	t.Helper()
	return f.startGame(t, "multiplication", group)
}

func (f *gameFixture) startGame(t *testing.T, name string, group *domain.GroupID) RoundView {
	t.Helper()
	v, err := f.g.Start(context.Background(), name, f.person.ID, group)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// question reads the current question with its answer from the server-side
// state, as only the server can.
func (f *gameFixture) question(t *testing.T, id string) (int, game.Item) {
	t.Helper()
	r, err := f.s.GetRound(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	var round game.Round
	if err := json.Unmarshal(r.State, &round); err != nil {
		t.Fatal(err)
	}
	it, _ := round.Current()
	return round.Seq, it
}

func (f *gameFixture) current(t *testing.T, id string) (int, string) {
	t.Helper()
	seq, it := f.question(t, id)
	return seq, it.Answer
}

// wrongText is an answer that counts and is not right.
func wrongText(it game.Item) string {
	for _, o := range it.Options {
		if o != it.Answer {
			return o
		}
	}
	return "0"
}

func (f *gameFixture) answer(t *testing.T, id string, wrong bool) AnswerResult {
	t.Helper()
	seq, it := f.question(t, id)
	text := it.Answer
	if wrong {
		text = wrongText(it)
	}
	f.now = f.now.Add(500 * time.Millisecond) // fast enough for all stars
	res, err := f.g.Answer(context.Background(), id, Answer{Seq: seq, Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (f *gameFixture) win(t *testing.T, id string) AnswerResult {
	t.Helper()
	for {
		res := f.answer(t, id, false)
		if res.Won {
			return res
		}
	}
}

// quota is the person's Reddit quota now.
func (f *gameFixture) quota(t *testing.T) quota.State {
	t.Helper()
	states, err := f.led.States(context.Background(), domain.MinuteOf(f.now))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range states {
		if s.Person == f.person.ID && s.Group == f.reddit.ID {
			return s.State
		}
	}
	t.Fatal("no Reddit quota")
	return quota.State{}
}

// charge lets a minute of Reddit pass.
func (f *gameFixture) charge(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	f.now = f.now.Add(time.Minute)
	m := domain.MinuteOf(f.now)
	if err := f.s.CommitPoll(ctx, store.PollCommit{
		Sightings: []domain.DeviceSighting{{Key: phoneKey, IP: phoneIP, At: f.now}},
		Usage:     []domain.UsageDelta{{Device: phoneKey, Group: f.reddit.ID, Minute: m, Bytes: 400_000}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.led.Recompute(ctx, domain.MinuteRange{From: m - 60, To: m + 1}, m); err != nil {
		t.Fatal(err)
	}
}

func groupPtr(id domain.GroupID) *domain.GroupID { return &id }

func TestWinningARewardedRoundLiftsTheBlock(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	st, err := f.g.Status(ctx, "multiplication", f.person.ID, groupPtr(f.reddit.ID))
	if err != nil || !st.Eligibility.Rewardable || st.Eligibility.RewardMin != 5 || st.Eligibility.MaxRounds != 5 || len(st.Mastery) != 77 {
		t.Fatalf("status = %+v %v", st.Eligibility, err)
	}
	v := f.start(t, groupPtr(f.reddit.ID))
	if !v.Rewarded || v.Total != game.RoundSize || v.Prompt == "" || v.Seq != 1 || !ValidRoundID(v.ID) {
		t.Fatalf("round = %+v", v)
	}
	// A wrong answer shows the right one and the round goes on.
	res := f.answer(t, v.ID, true)
	if res.Correct || res.Won || res.Expected == "" || res.Round.Correct != 0 || res.Round.Wrong != 1 {
		t.Fatalf("wrong = %+v", res)
	}
	res = f.win(t, v.ID)
	if res.Grant == nil || res.Round.Status != domain.RoundWon || res.Round.Answered != game.RoundSize+1 {
		t.Fatalf("win = %+v", res)
	}
	if res.Grant.Minutes != 5 || !res.Grant.CreatedAt.Equal(f.now) {
		t.Fatalf("grant = %+v, want 5 minutes won now", res.Grant)
	}
	if f.runner.kicks != 1 {
		t.Fatalf("kicks = %d, want the block lifted at once", f.runner.kicks)
	}
	grants, _ := f.s.GrantsSince(ctx, t0)
	if len(grants) != 1 || grants[0].RoundID != v.ID {
		t.Fatalf("grants = %+v", grants)
	}
	// Statistics are per fact; the missed fact has a wrong answer.
	st, _ = f.g.Status(ctx, "multiplication", f.person.ID, groupPtr(f.reddit.ID))
	learned, wrong := 0, 0
	for _, c := range st.Mastery {
		if c.Attempts > 0 {
			learned++
		}
		wrong += c.Wrong
	}
	if learned != game.RoundSize || wrong != 1 || st.Eligibility.RoundsToday != 1 || st.Active != nil {
		t.Fatalf("mastery: %d facts, %d wrong, rounds %d, active %v", learned, wrong, st.Eligibility.RoundsToday, st.Active)
	}
}

// A round stored when a game had 30 questions keeps them and can be
// finished.
func TestARoundOfThirtyQuestionsCanStillBeFinished(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	v := f.start(t, groupPtr(f.reddit.ID))
	stored, err := f.s.GetRound(ctx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	items := make([]game.Item, 30)
	for i := range items {
		a, b := 13+i%10/2, 14+i%2 // products that are no longer asked
		items[i] = game.Item{
			Game: "multiplication", Fact: game.FactKey(a, b), Kind: game.KindNumber, Prompt: "q", Answer: strconv.Itoa(a * b),
			Stage: i/10 + 1, Clock: game.Clock{Limit: 25 * time.Second, FullSpeed: 5 * time.Second},
		}
	}
	old := game.NewRound(items)
	old.Rules = 1 // the mark of the rounds stored then
	state, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := f.s.ReplaceState(ctx, v.ID, stored.State, state); err != nil || !ok {
		t.Fatalf("replace: %v %v", ok, err)
	}
	if again := f.start(t, groupPtr(f.reddit.ID)); again.ID != v.ID || again.Total != 30 || again.StageTotal != 10 || again.MaxScore != 3000 {
		t.Fatalf("resumed = %+v", again)
	}
	res := f.win(t, v.ID)
	if res.Grant == nil || res.Round.Answered != 30 || res.Result.Stars != 5 {
		t.Fatalf("win = %+v", res)
	}
}

func TestCheatingAttemptsChangeNothing(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	v := f.start(t, groupPtr(f.reddit.ID))

	// Starting again returns the same round: no parallel rounds.
	if again := f.start(t, groupPtr(f.reddit.ID)); again.ID != v.ID {
		t.Fatalf("second start = %s, want %s", again.ID, v.ID)
	}
	seq, ans := f.current(t, v.ID)
	if _, err := f.g.Answer(ctx, v.ID, Answer{Seq: seq + 1, Text: ans}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("answer to a future question: %v", err)
	}
	if _, err := f.g.Answer(ctx, v.ID, Answer{Seq: seq, Text: "not a number"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("garbage: %v", err)
	}
	if s2, _ := f.current(t, v.ID); s2 != seq {
		t.Fatal("a refused answer moved the round on")
	}
	if _, err := f.g.Answer(ctx, v.ID, Answer{Seq: seq, Text: ans}); err != nil {
		t.Fatal(err)
	}
	// Replaying the same request is refused.
	if _, err := f.g.Answer(ctx, v.ID, Answer{Seq: seq, Text: ans}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("replay: %v", err)
	}
	if _, err := f.g.Answer(ctx, "00000000000000000000000000000000", Answer{Seq: 1, Text: "9"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown round: %v", err)
	}
	res := f.win(t, v.ID)
	if res.Grant == nil {
		t.Fatal("no grant")
	}
	// A finished round takes no more answers and earns nothing again.
	if _, err := f.g.Answer(ctx, v.ID, Answer{Seq: res.Round.Seq, Text: "1"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("answer after the win: %v", err)
	}
	if grants, _ := f.s.GrantsSince(ctx, t0); len(grants) != 1 {
		t.Fatalf("grants = %d", len(grants))
	}
	// The stored round cannot be answered twice at the store level either.
	r, _ := f.s.GetRound(ctx, v.ID)
	r.Status = domain.RoundActive
	if _, err := f.s.SaveAnswer(ctx, store.AnswerCommit{Round: r, PrevSeq: r.Seq,
		Grant: &domain.Grant{Person: f.person.ID, Group: f.reddit.ID, RoundID: v.ID, CreatedAt: f.now, Minutes: 5}}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("store replay: %v", err)
	}
}

func TestRoundsExpireAndCanBeAbandoned(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	v := f.start(t, groupPtr(f.reddit.ID))
	seq, ans := f.current(t, v.ID)
	f.now = f.now.Add(RoundLifetime)
	if _, err := f.g.Answer(ctx, v.ID, Answer{Seq: seq, Text: ans}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expired: %v", err)
	}
	if r, _ := f.s.GetRound(ctx, v.ID); r.Status != domain.RoundExpired {
		t.Fatalf("status = %s", r.Status)
	}
	w := f.start(t, groupPtr(f.reddit.ID))
	if w.ID == v.ID {
		t.Fatal("expired round resumed")
	}
	if err := f.g.Abandon(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	seq, ans = f.current(t, w.ID)
	if _, err := f.g.Answer(ctx, w.ID, Answer{Seq: seq, Text: ans}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("abandoned: %v", err)
	}
	if err := f.g.Abandon(ctx, w.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("abandon twice: %v", err)
	}
}

func TestPracticeWithoutRewardIsAllowed(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	for name, tc := range map[string]struct {
		group  *domain.GroupID
		reason string
	}{
		"no group": {nil, NoRewardNoGroup},
		"shadow":   {groupPtr(f.youtube.ID), NoRewardShadow},
	} {
		st, err := f.g.Status(ctx, "multiplication", f.person.ID, tc.group)
		if err != nil || st.Eligibility.Rewardable || st.Eligibility.Reason != tc.reason {
			t.Fatalf("%s: %+v %v", name, st.Eligibility, err)
		}
	}
	v := f.start(t, nil)
	if v.Rewarded {
		t.Fatal("practice round rewarded")
	}
	if res := f.win(t, v.ID); res.Grant != nil || res.NoReward != "" {
		t.Fatalf("practice win = %+v", res)
	}
	if f.runner.kicks != 0 {
		t.Fatal("practice kicked the runner")
	}

	// YouTube is enforced but not blocked.
	f.youtube.Mode = domain.ModeEnforce
	_ = f.s.UpdateGroup(ctx, f.youtube, t0)
	if st, _ := f.g.Status(ctx, "multiplication", f.person.ID, groupPtr(f.youtube.ID)); st.Eligibility.Reason != NoRewardNotBlocked {
		t.Fatalf("not blocked: %+v", st.Eligibility)
	}
	if _, err := f.g.Status(ctx, "chess", f.person.ID, nil); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown game: %v", err)
	}
	if _, err := f.g.Start(ctx, "multiplication", 999, nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown person: %v", err)
	}
}

func TestRewardCapAndWinsInARow(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	f.reddit.Reward = domain.Reward{Minutes: 3, Rounds: 2}
	if err := f.s.UpdateGroup(ctx, f.reddit, t0); err != nil {
		t.Fatal(err)
	}
	first := f.win(t, f.start(t, groupPtr(f.reddit.ID)).ID).Grant
	// A second game can be won while the minutes of the first are unused.
	second := f.win(t, f.start(t, groupPtr(f.reddit.ID)).ID).Grant
	if first == nil || second == nil || first.Minutes != 3 || second.Minutes != 3 {
		t.Fatalf("grants %+v %+v", first, second)
	}
	if q := f.quota(t); q.Blocked || q.EarnedMin != 6 || q.RemainingMin != 6 {
		t.Fatalf("quota = %+v", q)
	}
	st, _ := f.g.Status(ctx, "multiplication", f.person.ID, groupPtr(f.reddit.ID))
	if st.Eligibility.Rewardable || st.Eligibility.Reason != NoRewardCapReached || st.Eligibility.RoundsToday != 2 {
		t.Fatalf("after the cap: %+v", st.Eligibility)
	}
	// Past the cap a round is practice, and says so.
	v := f.start(t, groupPtr(f.reddit.ID))
	if v.Rewarded {
		t.Fatal("rewarded past the cap")
	}
	if res := f.win(t, v.ID); res.Grant != nil {
		t.Fatalf("grant past the cap: %+v", res.Grant)
	}
}

// Eligibility is decided at the start and checked again at the win.
func TestTheRewardIsCheckedAgainAtTheWin(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	v := f.start(t, groupPtr(f.reddit.ID))
	if !v.Rewarded {
		t.Fatal("not rewarded")
	}
	f.reddit.Mode = domain.ModeShadow
	_ = f.s.UpdateGroup(ctx, f.reddit, t0)
	if res := f.win(t, v.ID); res.Grant != nil || res.NoReward != NoRewardShadow {
		t.Fatalf("win after the switch to shadow = %+v", res)
	}
}

// The store enforces the cap in the answer's transaction, so a race
// between two wins cannot pass it.
func TestTheStoreEnforcesTheCap(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	if res := f.win(t, f.start(t, groupPtr(f.reddit.ID)).ID); res.Grant == nil {
		t.Fatal("no first grant")
	}
	v := f.start(t, groupPtr(f.reddit.ID))
	r, _ := f.s.GetRound(ctx, v.ID)
	next := r
	next.Seq++
	granted, err := f.s.SaveAnswer(ctx, store.AnswerCommit{
		Round: next, PrevSeq: r.Seq, Fact: domain.FactStat{Game: "multiplication", Fact: "3x3"},
		Grant:     &domain.Grant{Person: f.person.ID, Group: f.reddit.ID, RoundID: v.ID, CreatedAt: f.now, Minutes: 1},
		MaxGrants: 1, GrantsSince: t0.Add(-time.Hour),
	})
	if err != nil || granted {
		t.Fatalf("granted %v err %v: the cap of 1 was already used", granted, err)
	}
}

// A win raises the allowance by its minutes: the block is gone, also an hour
// later, and its record ends at the win. It returns with the last earned
// minute that is charged.
func TestEarnedMinutesAreUsedUpOnlyByChargedOnes(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	f.now = t0.Add(3 * time.Hour)
	res := f.win(t, f.start(t, groupPtr(f.reddit.ID)).ID)
	if res.Grant == nil {
		t.Fatalf("no grant: %q", res.NoReward)
	}
	won := domain.MinuteOf(f.now)
	blocks, err := f.s.Blocks(ctx, domain.MinuteRange{From: won - 600, To: won + 600})
	if err != nil || len(blocks) != 1 || blocks[0].End != won {
		t.Fatalf("recorded blocks = %+v %v, want one that ends at the win", blocks, err)
	}
	f.now = f.now.Add(time.Hour)
	if q := f.quota(t); q.Blocked || q.AllowanceMin() != 35 || q.RemainingMin != 5 {
		t.Fatalf("an hour later = %+v", q)
	}
	for i := 1; i <= 5; i++ {
		f.charge(t)
		if q := f.quota(t); q.Blocked != (i == 5) || q.RemainingMin != 5-i {
			t.Fatalf("after %d more minutes = %+v", i, q)
		}
	}
}

// A game won in the last minute before the reset (03:00 UTC) counts for the
// day that ends, and the next one starts with the plain limit.
func TestAWinJustBeforeTheResetStaysInItsDay(t *testing.T) {
	f := newGameFixture(t)
	reset := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	f.now = reset.Add(-30 * time.Second)
	if res := f.win(t, f.start(t, groupPtr(f.reddit.ID)).ID); res.Grant == nil || res.Grant.Minutes != 5 || !f.now.Before(reset) {
		t.Fatalf("win = %+v at %v", res.Grant, f.now)
	}
	if q := f.quota(t); q.Blocked || q.EarnedMin != 5 {
		t.Fatalf("before the reset = %+v", q)
	}
	f.now = reset
	if q := f.quota(t); q.Blocked || q.EarnedMin != 0 || q.AllowanceMin() != 30 || q.UsedMin != 0 {
		t.Fatalf("after the reset = %+v", q)
	}
}
