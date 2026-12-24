package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"sync"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/game"
	"github.com/mrRedSun/focus/internal/quota"
	"github.com/mrRedSun/focus/internal/store"
)

// RoundLifetime is how long a round can be played before it expires.
const RoundLifetime = 15 * time.Minute

// GameStore is the persistence the games service needs.
type GameStore interface {
	GetGroup(ctx context.Context, id domain.GroupID) (domain.Group, error)
	PersonExists(ctx context.Context, id domain.PersonID) (bool, error)
	Grants(ctx context.Context, at time.Time) ([]domain.Grant, error)
	CountGrants(ctx context.Context, person domain.PersonID, group domain.GroupID, since time.Time) (int, error)
	CreateRound(ctx context.Context, r domain.GameRound) error
	GetRound(ctx context.Context, id string) (domain.GameRound, error)
	ActiveRound(ctx context.Context, person domain.PersonID) (domain.GameRound, bool, error)
	FinishRound(ctx context.Context, id string, status domain.RoundStatus, at time.Time) (bool, error)
	SaveAnswer(ctx context.Context, c store.AnswerCommit) (bool, error)
	FactStats(ctx context.Context, person domain.PersonID, game string) ([]domain.FactStat, error)
}

// Kicker asks the enforcement runner for a sync.
type Kicker interface{ Kick() }

// Games runs practice rounds. The server picks the questions and checks
// every answer; the browser only sees the current question. A won round that
// was started during a block of an enforced group lifts that block for the
// group's reward minutes (an exception to the block, never past its end),
// at most the group's rounds per quota day.
type Games struct {
	store  GameStore
	quotas QuotaStates
	runner Kicker
	games  []game.Game // in display order
	loc    *time.Location
	log    *slog.Logger
	now    func() time.Time

	mu  sync.Mutex
	rng *mrand.Rand
}

// NewGames returns the games service; seed seeds the question choice.
func NewGames(s GameStore, q QuotaStates, r Kicker, games []game.Game, loc *time.Location, log *slog.Logger,
	now func() time.Time, seed uint64) *Games {
	return &Games{store: s, quotas: q, runner: r, games: games, loc: loc, log: log, now: now, rng: mrand.New(mrand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
}

// Why a round would earn nothing.
const (
	NoRewardNoGroup    = "no_group"    // practice without a group
	NoRewardShadow     = "shadow"      // the group is not enforced
	NoRewardNotBlocked = "not_blocked" // the quota is not used up
	NoRewardCapReached = "cap_reached" // the rewarded rounds of the day are used
	NoRewardBlockEnds  = "block_ends"  // the block ends before the reward would start
)

// Eligibility says whether a round started now would earn minutes.
type Eligibility struct {
	Rewardable bool
	// Reason is one of the NoReward constants when not Rewardable.
	Reason      string
	GroupName   string
	RewardMin   int
	RoundsToday int
	// MaxRounds is 0 for no limit.
	MaxRounds    int
	BlockedUntil time.Time
	// dayStart is where the rewarded rounds of the day are counted from.
	dayStart time.Time
	// breaksEnd is when the person's earned breaks for the group (running
	// or queued) end, or now without any: where a new break would start.
	breaksEnd time.Time
}

// RoundView is what the browser may know about a round.
type RoundView struct {
	ID       string
	Game     string
	Group    *domain.GroupID
	Status   domain.RoundStatus
	Rewarded bool
	Seq      int
	// QuestionGame, Kind, Prompt, Options and HasImage describe the current
	// question; they are empty when the round is over.
	QuestionGame string
	Kind         game.Kind
	Prompt       string
	Options      []string
	HasImage     bool
	Correct      int
	Total        int
	Answered     int
	Wrong        int
	// Retry is how many missed questions still wait to be answered right.
	Retry     int
	ExpiresAt time.Time
}

// MasteryCell is a person's level for one fact.
type MasteryCell struct {
	Fact     game.Fact
	Level    game.Level
	Attempts int
	Wrong    int
	AvgMS    int64
}

// GameStatus is the game page: whether a round would earn minutes, the
// round of this game in progress and the mastery of every fact.
type GameStatus struct {
	Eligibility Eligibility
	Active      *RoundView
	Mastery     []MasteryCell
}

// GameProgress counts the facts of a game by how well they are known.
type GameProgress struct {
	Name   string
	Total  int
	Levels map[game.Level]int
}

// GamesOverview is the game picker: whether a round would earn minutes, the
// round of any game in progress and the progress in every game.
type GamesOverview struct {
	Eligibility Eligibility
	Active      *RoundView
	Games       []GameProgress
}

// AnswerResult is the outcome of one answer.
type AnswerResult struct {
	Correct bool
	// Prompt and Expected are the answered question and its answer.
	Prompt   string
	Expected string
	Won      bool
	Round    RoundView
	// Grant is set when the win lifted the block.
	Grant *domain.Grant
	// NoReward explains a rewarded round's win that earned nothing.
	NoReward string
}

func (g *Games) game(name string) (game.Game, error) {
	for _, gm := range g.games {
		if gm.Name() == name {
			return gm, nil
		}
	}
	return nil, fmt.Errorf("game %q: %w", name, domain.ErrNotFound)
}

// Overview returns the game picker for a person and, optionally, the
// blocked group a round would earn minutes for.
func (g *Games) Overview(ctx context.Context, person domain.PersonID, group *domain.GroupID) (GamesOverview, error) {
	el, active, err := g.situation(ctx, person, group)
	if err != nil {
		return GamesOverview{}, err
	}
	out := GamesOverview{Eligibility: el}
	if active != nil {
		v, err := g.view(*active)
		if err != nil {
			return GamesOverview{}, err
		}
		out.Active = &v
	}
	own := map[string]GameProgress{}
	for _, gm := range g.games {
		if own[gm.Name()], err = g.progress(ctx, person, gm); err != nil {
			return GamesOverview{}, err
		}
	}
	for _, gm := range g.games {
		sum := GameProgress{Name: gm.Name(), Levels: map[game.Level]int{}}
		for _, src := range gm.Sources() {
			sum.Total += own[src].Total
			for level, n := range own[src].Levels {
				sum.Levels[level] += n
			}
		}
		out.Games = append(out.Games, sum)
	}
	return out, nil
}

// progress counts a game's own facts by level.
func (g *Games) progress(ctx context.Context, person domain.PersonID, gm game.Game) (GameProgress, error) {
	p := GameProgress{Name: gm.Name(), Levels: map[game.Level]int{}}
	cells, err := g.mastery(ctx, person, gm)
	for _, c := range cells {
		p.Total++
		p.Levels[c.Level]++
	}
	return p, err
}

// mastery grades every fact of a game.
func (g *Games) mastery(ctx context.Context, person domain.PersonID, gm game.Game) ([]MasteryCell, error) {
	facts := gm.Facts()
	if len(facts) == 0 {
		return nil, nil
	}
	stats, err := g.stats(ctx, person, gm.Name())
	if err != nil {
		return nil, err
	}
	out := make([]MasteryCell, 0, len(facts))
	for _, f := range facts {
		s := stats[f.Key]
		out = append(out, MasteryCell{Fact: f, Level: game.MasteryOf(s), Attempts: s.Attempts, Wrong: s.Wrong, AvgMS: s.AvgMS()})
	}
	return out, nil
}

// situation is what a person can play for now: whether a round would earn
// minutes for the group, and the round in progress unless a new one for the
// group would replace it.
func (g *Games) situation(ctx context.Context, person domain.PersonID, group *domain.GroupID) (Eligibility, *domain.GameRound, error) {
	if err := g.checkPerson(ctx, person); err != nil {
		return Eligibility{}, nil, err
	}
	now := g.now()
	el, err := g.eligibility(ctx, person, group, now)
	if err != nil {
		return Eligibility{}, nil, err
	}
	active, err := g.active(ctx, person, now)
	if err != nil {
		return Eligibility{}, nil, err
	}
	if active != nil && replaces(el, group, *active) {
		active = nil
	}
	return el, active, nil
}

// Status returns the game page for a person and, optionally, the blocked
// group the round would earn minutes for.
func (g *Games) Status(ctx context.Context, name string, person domain.PersonID, group *domain.GroupID) (GameStatus, error) {
	gm, err := g.game(name)
	if err != nil {
		return GameStatus{}, err
	}
	el, active, err := g.situation(ctx, person, group)
	if err != nil {
		return GameStatus{}, err
	}
	out := GameStatus{Eligibility: el}
	if active != nil && active.Game == gm.Name() {
		v, err := g.view(*active)
		if err != nil {
			return GameStatus{}, err
		}
		out.Active = &v
	}
	out.Mastery, err = g.mastery(ctx, person, gm)
	return out, err
}

// Start begins a round, or returns the person's round of this game in
// progress (one at a time, so two rounds cannot be played in parallel for a
// double reward). A round of another game in progress is abandoned.
// Whether the round can earn minutes is decided now and checked again at
// the win.
func (g *Games) Start(ctx context.Context, name string, person domain.PersonID, group *domain.GroupID) (RoundView, error) {
	gm, err := g.game(name)
	if err != nil {
		return RoundView{}, err
	}
	if err := g.checkPerson(ctx, person); err != nil {
		return RoundView{}, err
	}
	now := g.now()
	el, err := g.eligibility(ctx, person, group, now)
	if err != nil {
		return RoundView{}, err
	}
	active, err := g.active(ctx, person, now)
	if err != nil {
		return RoundView{}, err
	}
	if active != nil {
		if active.Game == gm.Name() && !replaces(el, group, *active) {
			return g.view(*active)
		}
		// A round of another game gives way to this one; a practice round,
		// or one for another group, to a round that can earn minutes. Only
		// one round is ever active, so this cannot give two rewards.
		if _, err := g.store.FinishRound(ctx, active.ID, domain.RoundAbandoned, now); err != nil {
			return RoundView{}, err
		}
	}
	stats := game.Stats{}
	for _, src := range gm.Sources() {
		if stats[src], err = g.stats(ctx, person, src); err != nil {
			return RoundView{}, err
		}
	}
	g.mu.Lock()
	items := gm.NewItems(g.rng, stats, game.RoundSize)
	g.mu.Unlock()
	state, err := json.Marshal(game.NewRound(items))
	if err != nil {
		return RoundView{}, err
	}
	id, err := newRoundID()
	if err != nil {
		return RoundView{}, err
	}
	r := domain.GameRound{
		ID: id, Person: person, Group: group, Game: gm.Name(), Status: domain.RoundActive, Rewarded: el.Rewardable,
		StartedAt: now, ExpiresAt: now.Add(RoundLifetime), AskedAt: now, Seq: 1, State: state,
	}
	if err := g.store.CreateRound(ctx, r); errors.Is(err, domain.ErrConflict) {
		// Another request started one at the same moment: use it if it is
		// the same game.
		if active, aerr := g.active(ctx, person, now); aerr == nil && active != nil && active.Game == gm.Name() {
			return g.view(*active)
		}
		return RoundView{}, err
	} else if err != nil {
		return RoundView{}, err
	}
	return g.view(r)
}

// Picture returns the image of question seq of a round. Only the current
// question of an active round has one, so it cannot be used to look at
// questions ahead or to go through old ones.
func (g *Games) Picture(ctx context.Context, id string, seq int) ([]byte, error) {
	r, err := g.store.GetRound(ctx, id)
	if err != nil {
		return nil, err
	}
	round, err := decodeRound(r)
	if err != nil {
		return nil, err
	}
	it, ok := round.Current()
	if ok && round.Seq == seq && r.Status == domain.RoundActive && g.now().Before(r.ExpiresAt) {
		if p, ok := g.pictured(it); ok {
			return p.Picture(it.Fact)
		}
	}
	return nil, fmt.Errorf("image of question %d: %w", seq, domain.ErrNotFound)
}

// pictured returns the game that has the picture of a question.
func (g *Games) pictured(it game.Item) (game.Pictured, bool) {
	gm, err := g.game(it.Game)
	if err != nil {
		return nil, false
	}
	p, ok := gm.(game.Pictured)
	return p, ok
}

// Answer checks the answer to question seq of a round. A stale seq (a
// replay or a second tab) and a finished or expired round are conflicts and
// change nothing. The win is decided here, never by the browser.
func (g *Games) Answer(ctx context.Context, id string, seq int, text string) (AnswerResult, error) {
	r, err := g.store.GetRound(ctx, id)
	if err != nil {
		return AnswerResult{}, err
	}
	now := g.now()
	if r.Status != domain.RoundActive {
		return AnswerResult{}, fmt.Errorf("the round is over: %w", domain.ErrConflict)
	}
	if !now.Before(r.ExpiresAt) {
		if _, err := g.store.FinishRound(ctx, r.ID, domain.RoundExpired, now); err != nil {
			return AnswerResult{}, err
		}
		return AnswerResult{}, fmt.Errorf("the round expired: %w", domain.ErrConflict)
	}
	round, err := decodeRound(r)
	if err != nil {
		return AnswerResult{}, err
	}
	prevSeq := round.Seq
	g.mu.Lock()
	out, err := round.Answer(g.rng, seq, text)
	g.mu.Unlock()
	switch {
	case errors.Is(err, game.ErrStale), errors.Is(err, game.ErrFinished):
		return AnswerResult{}, fmt.Errorf("%w: %w", err, domain.ErrConflict)
	case errors.Is(err, game.ErrBadAnswer), errors.Is(err, game.ErrNotAnOption):
		return AnswerResult{}, domain.Problems{"answer": err.Error()}.Err()
	case err != nil:
		return AnswerResult{}, err
	}
	stats, err := g.stats(ctx, r.Person, out.Item.Game)
	if err != nil {
		return AnswerResult{}, err
	}
	stat := stats[out.Item.Fact]
	stat.Fact = out.Item.Fact // zero for a fact never asked before
	stat = stat.Record(out.Correct, now.Sub(r.AskedAt), now)
	state, err := json.Marshal(round)
	if err != nil {
		return AnswerResult{}, err
	}
	next := r
	next.Seq, next.AskedAt, next.State = round.Seq, now, state
	if out.Won {
		next.Status, next.FinishedAt = domain.RoundWon, now
	}
	commit := store.AnswerCommit{
		Round: next, PrevSeq: prevSeq,
		Fact: domain.FactStat{Game: out.Item.Game, Fact: stat.Fact, Attempts: stat.Attempts, Wrong: stat.Wrong, Streak: stat.Streak, TotalMS: stat.TotalMS, LastAt: stat.LastAt},
	}
	res := AnswerResult{Correct: out.Correct, Prompt: out.Item.Prompt, Expected: out.Item.Answer, Won: out.Won}
	if out.Won && r.Rewarded && r.Group != nil {
		grant, el, reason, err := g.grantFor(ctx, r, now)
		if err != nil {
			return AnswerResult{}, err
		}
		res.NoReward = reason
		if grant != nil {
			commit.Grant, commit.MaxGrants, commit.GrantsSince = grant, el.MaxRounds, el.dayStart
		}
	}
	granted, err := g.store.SaveAnswer(ctx, commit)
	if err != nil {
		return AnswerResult{}, err
	}
	if commit.Grant != nil {
		if granted {
			res.Grant = commit.Grant
			g.log.Info("earned break", "person", r.Person, "group", *r.Group, "until", commit.Grant.Until.UTC().Format(time.RFC3339))
			g.runner.Kick()
		} else {
			res.NoReward = NoRewardCapReached
		}
	}
	res.Round, err = g.view(next)
	return res, err
}

// Abandon ends a round in progress without a reward.
func (g *Games) Abandon(ctx context.Context, id string) error {
	r, err := g.store.GetRound(ctx, id)
	if err != nil {
		return err
	}
	ok, err := g.store.FinishRound(ctx, r.ID, domain.RoundAbandoned, g.now())
	if err == nil && !ok {
		return fmt.Errorf("the round is over: %w", domain.ErrConflict)
	}
	return err
}

// grantFor checks a won round's reward again and returns the grant: from
// now, or from the end of the person's breaks already earned for the group
// (running or queued), for the reward minutes, never past the block's end.
func (g *Games) grantFor(ctx context.Context, r domain.GameRound, now time.Time) (*domain.Grant, Eligibility, string, error) {
	el, err := g.eligibility(ctx, r.Person, r.Group, now)
	if err != nil || !el.Rewardable {
		return nil, el, el.Reason, err
	}
	start := el.breaksEnd
	until := start.Add(time.Duration(el.RewardMin) * time.Minute)
	if until.After(el.BlockedUntil) {
		until = el.BlockedUntil
	}
	if !until.After(start) {
		return nil, el, NoRewardBlockEnds, nil
	}
	return &domain.Grant{Person: r.Person, Group: *r.Group, RoundID: r.ID, CreatedAt: now, Start: start, Until: until}, el, "", nil
}

func (g *Games) eligibility(ctx context.Context, person domain.PersonID, group *domain.GroupID, now time.Time) (Eligibility, error) {
	if group == nil {
		return Eligibility{Reason: NoRewardNoGroup}, nil
	}
	grp, err := g.store.GetGroup(ctx, *group)
	if err != nil {
		return Eligibility{}, err
	}
	el := Eligibility{GroupName: grp.Name, RewardMin: grp.Reward.Minutes, MaxRounds: grp.Reward.Rounds}
	el.dayStart = g.dayStart(grp.Quota, now)
	if el.RoundsToday, err = g.store.CountGrants(ctx, person, grp.ID, el.dayStart); err != nil {
		return el, err
	}
	if grp.Mode != domain.ModeEnforce {
		el.Reason = NoRewardShadow
		return el, nil
	}
	states, err := g.quotas.States(ctx, domain.MinuteOf(now))
	if err != nil {
		return el, err
	}
	for _, s := range states {
		if s.Person == person && s.Group == grp.ID && s.Blocked {
			el.BlockedUntil = s.BlockedUntil.Time()
		}
	}
	if !el.BlockedUntil.After(now) {
		el.Reason = NoRewardNotBlocked
		return el, nil
	}
	if el.MaxRounds > 0 && el.RoundsToday >= el.MaxRounds {
		el.Reason = NoRewardCapReached
		return el, nil
	}
	grants, err := g.store.Grants(ctx, now)
	if err != nil {
		return el, err
	}
	el.breaksEnd = now
	for _, gr := range grants {
		if gr.Person == person && gr.Group == grp.ID && gr.Until.After(el.breaksEnd) {
			el.breaksEnd = gr.Until
		}
	}
	if !el.breaksEnd.Before(el.BlockedUntil) {
		el.Reason = NoRewardBlockEnds
		return el, nil
	}
	el.Rewardable = true
	return el, nil
}

// dayStart is where a group's rewarded rounds are counted from: the quota
// day for daily quotas, the local calendar day for rolling ones.
func (g *Games) dayStart(q domain.Quota, now time.Time) time.Time {
	if q.Model == domain.QuotaDaily {
		return quota.DayStart(q.ResetAt, g.loc, domain.MinuteOf(now)).Time()
	}
	y, m, d := now.In(g.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, g.loc)
}

// active returns the person's round in progress, expiring it when its time
// is up.
func (g *Games) active(ctx context.Context, person domain.PersonID, now time.Time) (*domain.GameRound, error) {
	r, ok, err := g.store.ActiveRound(ctx, person)
	if err != nil || !ok {
		return nil, err
	}
	if !now.Before(r.ExpiresAt) {
		_, err := g.store.FinishRound(ctx, r.ID, domain.RoundExpired, now)
		return nil, err
	}
	return &r, nil
}

func (g *Games) stats(ctx context.Context, person domain.PersonID, gameName string) (map[string]game.Stat, error) {
	rows, err := g.store.FactStats(ctx, person, gameName)
	if err != nil {
		return nil, err
	}
	out := make(map[string]game.Stat, len(rows))
	for _, f := range rows {
		out[f.Fact] = game.Stat{Fact: f.Fact, Attempts: f.Attempts, Wrong: f.Wrong, Streak: f.Streak, TotalMS: f.TotalMS, LastAt: f.LastAt}
	}
	return out, nil
}

func (g *Games) checkPerson(ctx context.Context, person domain.PersonID) error {
	ok, err := g.store.PersonExists(ctx, person)
	if err != nil {
		return err
	}
	if !ok {
		return domain.Problems{"person_id": "unknown person"}.Err()
	}
	return nil
}

// replaces reports whether a round that can earn minutes for group (as el
// says) should replace the active one instead of resuming it: the active
// one is practice, or is for another group.
func replaces(el Eligibility, group *domain.GroupID, active domain.GameRound) bool {
	if !el.Rewardable || group == nil {
		return false
	}
	return !active.Rewarded || active.Group == nil || *active.Group != *group
}

func decodeRound(r domain.GameRound) (game.Round, error) {
	var round game.Round
	if err := json.Unmarshal(r.State, &round); err != nil {
		return round, fmt.Errorf("round %s state: %w", r.ID, err)
	}
	return round, nil
}

func (g *Games) view(r domain.GameRound) (RoundView, error) {
	round, err := decodeRound(r)
	if err != nil {
		return RoundView{}, err
	}
	v := RoundView{
		ID: r.ID, Game: r.Game, Group: r.Group, Status: r.Status, Rewarded: r.Rewarded, Seq: round.Seq,
		Correct: round.Correct(), Total: len(round.Items), Answered: round.Answered, Wrong: round.Wrong, Retry: round.Retry(),
		ExpiresAt: r.ExpiresAt,
	}
	if it, ok := round.Current(); ok && r.Status == domain.RoundActive {
		v.QuestionGame, v.Kind, v.Prompt, v.Options = it.Game, it.Kind, it.Prompt, it.Options
		_, v.HasImage = g.pictured(it)
	}
	return v, nil
}

// newRoundID is a random 128-bit token: knowing it is what allows
// answering the round.
func newRoundID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ValidRoundID reports whether s looks like a round ID.
func ValidRoundID(s string) bool {
	if len(s) != 32 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
