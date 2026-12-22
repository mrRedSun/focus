package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/service"
)

type roundDTO struct {
	ID        string             `json:"id"`
	Game      string             `json:"game"`
	GroupID   *domain.GroupID    `json:"group_id"`
	Status    domain.RoundStatus `json:"status"`
	Rewarded  bool               `json:"rewarded"`
	Seq       int                `json:"seq"`
	Prompt    string             `json:"prompt"`
	Correct   int                `json:"correct"`
	Total     int                `json:"total"`
	Answered  int                `json:"answered"`
	Wrong     int                `json:"wrong"`
	Retry     int                `json:"retry"`
	ExpiresAt string             `json:"expires_at"`
}

func toRound(v service.RoundView) roundDTO {
	return roundDTO{
		ID: v.ID, Game: v.Game, GroupID: v.Group, Status: v.Status, Rewarded: v.Rewarded, Seq: v.Seq, Prompt: v.Prompt,
		Correct: v.Correct, Total: v.Total, Answered: v.Answered, Wrong: v.Wrong, Retry: v.Retry, ExpiresAt: v.ExpiresAt.UTC().Format(time.RFC3339),
	}
}

type eligibilityDTO struct {
	Rewardable   bool    `json:"rewardable"`
	Reason       string  `json:"reason"`
	GroupName    string  `json:"group_name"`
	RewardMin    int     `json:"reward_min"`
	RoundsToday  int     `json:"rounds_today"`
	MaxRounds    int     `json:"max_rounds"`
	BlockedUntil *string `json:"blocked_until"`
}

type masteryDTO struct {
	Fact     string `json:"fact"`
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
	Seq    int    `json:"seq"`
	Answer string `json:"answer"`
}

type grantDTO struct {
	Start string `json:"start"`
	Until string `json:"until"`
}

type answerDTO struct {
	Correct  bool      `json:"correct"`
	Prompt   string    `json:"prompt"`
	Expected int       `json:"expected"`
	Won      bool      `json:"won"`
	Round    roundDTO  `json:"round"`
	Grant    *grantDTO `json:"grant"`
	NoReward string    `json:"no_reward"`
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

func (a *api) gameStatus(w http.ResponseWriter, r *http.Request) {
	person, err := queryID(r, "person")
	if err != nil {
		writeError(w, r, err)
		return
	}
	group, err := optionalGroup(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	st, err := a.svc.Games.Status(r.Context(), r.PathValue("game"), domain.PersonID(person), group)
	if err != nil {
		writeError(w, r, err)
		return
	}
	e := st.Eligibility
	out := gameStatusDTO{
		Eligibility: eligibilityDTO{
			Rewardable: e.Rewardable, Reason: e.Reason, GroupName: e.GroupName, RewardMin: e.RewardMin,
			RoundsToday: e.RoundsToday, MaxRounds: e.MaxRounds, BlockedUntil: ts(e.BlockedUntil),
		},
		Mastery: []masteryDTO{},
	}
	if st.Active != nil {
		v := toRound(*st.Active)
		out.Active = &v
	}
	for _, c := range st.Mastery {
		out.Mastery = append(out.Mastery, masteryDTO{Fact: c.Fact, Level: string(c.Level), Attempts: c.Attempts, Wrong: c.Wrong, AvgMS: c.AvgMS})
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
	res, err := a.svc.Games.Answer(r.Context(), id, in.Seq, in.Answer)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := answerDTO{Correct: res.Correct, Prompt: res.Prompt, Expected: res.Expected, Won: res.Won, Round: toRound(res.Round), NoReward: res.NoReward}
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
