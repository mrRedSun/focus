package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/game"
	"github.com/mrRedSun/focus/internal/service"
)

type roundDTO struct {
	ID       string             `json:"id"`
	Game     string             `json:"game"`
	GroupID  *domain.GroupID    `json:"group_id"`
	Status   domain.RoundStatus `json:"status"`
	Rewarded bool               `json:"rewarded"`
	Seq      int                `json:"seq"`
	// The current question; empty when the round is over.
	QuestionGame string    `json:"question_game"`
	Kind         game.Kind `json:"kind"`
	Prompt       string    `json:"prompt"`
	Options      []string  `json:"options"`
	Image        *string   `json:"image"`
	LimitMS      *int64    `json:"limit_ms"`
	FullSpeedMS  *int64    `json:"full_speed_ms"`
	RemainingMS  *int64    `json:"remaining_ms"`

	Stage        int `json:"stage"`
	Stages       int `json:"stages"`
	StageCorrect int `json:"stage_correct"`
	StageTotal   int `json:"stage_total"`
	Score        int `json:"score"`
	MaxScore     int `json:"max_score"`

	Correct   int    `json:"correct"`
	Total     int    `json:"total"`
	Answered  int    `json:"answered"`
	Wrong     int    `json:"wrong"`
	Retry     int    `json:"retry"`
	ExpiresAt string `json:"expires_at"`
}

func toRound(v service.RoundView) roundDTO {
	out := roundDTO{
		ID: v.ID, Game: v.Game, GroupID: v.Group, Status: v.Status, Rewarded: v.Rewarded, Seq: v.Seq,
		QuestionGame: v.QuestionGame, Kind: v.Kind, Prompt: v.Prompt, Options: append([]string{}, v.Options...),
		Correct: v.Correct, Total: v.Total, Answered: v.Answered, Wrong: v.Wrong, Retry: v.Retry, ExpiresAt: v.ExpiresAt.UTC().Format(time.RFC3339),
		Stage: v.Stage, Stages: game.Stages, StageCorrect: v.StageCorrect, StageTotal: v.StageTotal, Score: v.Score, MaxScore: v.MaxScore,
	}
	if v.Clock != nil {
		out.LimitMS, out.FullSpeedMS = millis(v.Clock.Limit), millis(v.Clock.FullSpeed)
	}
	if v.Remaining != nil {
		out.RemainingMS = millis(*v.Remaining)
	}
	if v.HasImage {
		url := fmt.Sprintf("/api/games/rounds/%s/questions/%d/image", v.ID, v.Seq)
		out.Image = &url
	}
	return out
}

func millis(d time.Duration) *int64 {
	ms := d.Milliseconds()
	return &ms
}

// toActive is the round in progress, null without one.
func toActive(v *service.RoundView) *roundDTO {
	if v == nil {
		return nil
	}
	d := toRound(*v)
	return &d
}

type eligibilityDTO struct {
	Rewardable   bool            `json:"rewardable"`
	Reason       string          `json:"reason"`
	GroupName    string          `json:"group_name"`
	RewardMin    int             `json:"reward_min"`
	RoundsToday  int             `json:"rounds_today"`
	MaxRounds    int             `json:"max_rounds"`
	BlockedUntil *string         `json:"blocked_until"`
	Stars        []starRewardDTO `json:"stars"`
}

type starRewardDTO struct {
	Stars      int `json:"stars"`
	MinPercent int `json:"min_percent"`
	Seconds    int `json:"seconds"`
}

func toEligibility(e service.Eligibility) eligibilityDTO {
	out := eligibilityDTO{
		Rewardable: e.Rewardable, Reason: e.Reason, GroupName: e.GroupName, RewardMin: e.RewardMin,
		RoundsToday: e.RoundsToday, MaxRounds: e.MaxRounds, BlockedUntil: ts(e.BlockedUntil), Stars: []starRewardDTO{},
	}
	for _, s := range e.Stars() {
		out.Stars = append(out.Stars, starRewardDTO{Stars: s.Stars, MinPercent: s.MinPercent, Seconds: int(s.Break.Seconds())})
	}
	return out
}

type gameProgressDTO struct {
	Name     string `json:"name"`
	Total    int    `json:"total"`
	New      int    `json:"new"`
	Learning int    `json:"learning"`
	Good     int    `json:"good"`
	Mastered int    `json:"mastered"`
}

type gamesOverviewDTO struct {
	Eligibility eligibilityDTO    `json:"eligibility"`
	Active      *roundDTO         `json:"active"`
	Games       []gameProgressDTO `json:"games"`
}

type masteryDTO struct {
	Fact     string `json:"fact"`
	Label    string `json:"label"`
	Answer   string `json:"answer"`
	Region   string `json:"region"`
	Level    string `json:"level"`
	Attempts int    `json:"attempts"`
	Wrong    int    `json:"wrong"`
	AvgMS    int64  `json:"avg_ms"`
}

type gameStatusDTO struct {
	Eligibility eligibilityDTO `json:"eligibility"`
	Active      *roundDTO      `json:"active"`
	Mastery     []masteryDTO   `json:"mastery"`
}

type startRoundInput struct {
	PersonID domain.PersonID `json:"person_id"`
	GroupID  *domain.GroupID `json:"group_id"`
}

type answerInput struct {
	Seq      int    `json:"seq"`
	Answer   string `json:"answer"`
	TimedOut bool   `json:"timed_out"`
}

type grantDTO struct {
	Start string `json:"start"`
	Until string `json:"until"`
}

type resultDTO struct {
	Score         int `json:"score"`
	MaxScore      int `json:"max_score"`
	Stars         int `json:"stars"`
	MaxStars      int `json:"max_stars"`
	EarnedSeconds int `json:"earned_seconds"`
}

type answerDTO struct {
	Correct     bool       `json:"correct"`
	Prompt      string     `json:"prompt"`
	Expected    string     `json:"expected"`
	TimedOut    bool       `json:"timed_out"`
	Points      int        `json:"points"`
	SpeedPoints int        `json:"speed_points"`
	Won         bool       `json:"won"`
	Round       roundDTO   `json:"round"`
	Result      *resultDTO `json:"result"`
	Grant       *grantDTO  `json:"grant"`
	NoReward    string     `json:"no_reward"`
}

func optionalGroup(r *http.Request) (*domain.GroupID, error) {
	if r.URL.Query().Get("group") == "" {
		return nil, nil
	}
	id, err := queryID(r, "group")
	if err != nil {
		return nil, err
	}
	g := domain.GroupID(id)
	return &g, nil
}

func roundID(r *http.Request) (string, error) {
	id := r.PathValue("id")
	if !service.ValidRoundID(id) {
		return "", fmt.Errorf("round %q: %w", id, domain.ErrNotFound)
	}
	return id, nil
}

// player reads who plays and, optionally, for which blocked group.
func player(r *http.Request) (domain.PersonID, *domain.GroupID, error) {
	person, err := queryID(r, "person")
	if err != nil {
		return 0, nil, err
	}
	group, err := optionalGroup(r)
	return domain.PersonID(person), group, err
}

func (a *api) gamesOverview(w http.ResponseWriter, r *http.Request) {
	person, group, err := player(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	ov, err := a.svc.Games.Overview(r.Context(), person, group)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := gamesOverviewDTO{Eligibility: toEligibility(ov.Eligibility), Active: toActive(ov.Active), Games: []gameProgressDTO{}}
	for _, g := range ov.Games {
		out.Games = append(out.Games, gameProgressDTO{
			Name: g.Name, Total: g.Total, New: g.Levels[game.LevelNew], Learning: g.Levels[game.LevelLearning],
			Good: g.Levels[game.LevelGood], Mastered: g.Levels[game.LevelMastered],
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) gameStatus(w http.ResponseWriter, r *http.Request) {
	person, group, err := player(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	st, err := a.svc.Games.Status(r.Context(), r.PathValue("game"), person, group)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := gameStatusDTO{Eligibility: toEligibility(st.Eligibility), Active: toActive(st.Active), Mastery: []masteryDTO{}}
	for _, c := range st.Mastery {
		out.Mastery = append(out.Mastery, masteryDTO{Fact: c.Fact.Key, Label: c.Fact.Label, Answer: c.Fact.Answer, Region: c.Fact.Region, Level: string(c.Level), Attempts: c.Attempts, Wrong: c.Wrong, AvgMS: c.AvgMS})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) startRound(w http.ResponseWriter, r *http.Request) {
	var in startRoundInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	v, err := a.svc.Games.Start(r.Context(), r.PathValue("game"), in.PersonID, in.GroupID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toRound(v))
}

// question reads which question of which round is meant.
func question(r *http.Request) (id string, seq int, err error) {
	if id, err = roundID(r); err != nil {
		return "", 0, err
	}
	n, err := pathID(r, "seq")
	return id, int(n), err
}

// startQuestion is called when a question is on screen; the body is ignored.
func (a *api) startQuestion(w http.ResponseWriter, r *http.Request) {
	id, seq, err := question(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	v, err := a.svc.Games.StartClock(r.Context(), id, seq)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toRound(v))
}

// questionImage serves the picture of the current question. Nothing in the
// response names what it shows. The browser may keep it: the address is of
// one question of one round, and loading it ahead must not load it twice.
func (a *api) questionImage(w http.ResponseWriter, r *http.Request) {
	id, seq, err := question(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	img, err := a.svc.Games.Picture(r.Context(), id, seq)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/svg+xml")
	h.Set("Content-Length", strconv.Itoa(len(img)))
	h.Set("Cache-Control", fmt.Sprintf("private, max-age=%d", int(service.RoundLifetime.Seconds())))
	// Opened on its own, an SVG is a document: it may not load or run
	// anything.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; sandbox")
	_, _ = w.Write(img)
}

func (a *api) answerRound(w http.ResponseWriter, r *http.Request) {
	id, err := roundID(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in answerInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := a.svc.Games.Answer(r.Context(), id, service.Answer{Seq: in.Seq, Text: in.Answer, TimedOut: in.TimedOut})
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := answerDTO{
		Correct: res.Correct, Prompt: res.Prompt, Expected: res.Expected, TimedOut: res.TimedOut,
		Points: res.Points, SpeedPoints: res.SpeedPoints, Won: res.Won, Round: toRound(res.Round), NoReward: res.NoReward,
	}
	if s := res.Result; s != nil {
		out.Result = &resultDTO{Score: s.Score, MaxScore: s.MaxScore, Stars: s.Stars, MaxStars: game.MaxStars(), EarnedSeconds: int(s.Earned.Seconds())}
	}
	if res.Grant != nil {
		out.Grant = &grantDTO{Start: res.Grant.Start.UTC().Format(time.RFC3339), Until: res.Grant.Until.UTC().Format(time.RFC3339)}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) abandonRound(w http.ResponseWriter, r *http.Request) {
	id, err := roundID(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.svc.Games.Abandon(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "abandoned"})
}
