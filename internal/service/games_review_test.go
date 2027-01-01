package service

import (
	"context"
	"errors"
	"testing"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/store"
)

// A practice round left open is replaced when a rewarded round is asked
// for, and the page does not resume it.
func TestEarnReplacesAPracticeRound(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	practice := f.start(t, nil)
	if practice.Rewarded {
		t.Fatal("practice rewarded")
	}
	st, err := f.g.Status(ctx, "multiplication", f.person.ID, groupPtr(f.reddit.ID))
	if err != nil || st.Active != nil {
		t.Fatalf("status offers to resume the practice round: %+v %v", st.Active, err)
	}
	if st, _ := f.g.Status(ctx, "multiplication", f.person.ID, nil); st.Active == nil || st.Active.ID != practice.ID {
		t.Fatalf("practice page without a group should resume it: %+v", st.Active)
	}
	earn := f.start(t, groupPtr(f.reddit.ID))
	if earn.ID == practice.ID || !earn.Rewarded {
		t.Fatalf("earn round = %+v", earn)
	}
	if r, _ := f.s.GetRound(ctx, practice.ID); r.Status != domain.RoundAbandoned {
		t.Fatalf("old round status = %s", r.Status)
	}
	seq, ans := f.current(t, practice.ID)
	if _, err := f.g.Answer(ctx, practice.ID, Answer{Seq: seq, Text: ans}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("answer to the replaced round: %v", err)
	}
	// A rewarded round is resumed, never replaced, also from plain practice.
	if again := f.start(t, groupPtr(f.reddit.ID)); again.ID != earn.ID {
		t.Fatal("rewarded round replaced")
	}
	if again := f.start(t, nil); again.ID != earn.ID {
		t.Fatal("rewarded round replaced by practice")
	}
	if res := f.win(t, earn.ID); res.Grant == nil {
		t.Fatalf("win = %+v", res)
	}
}

// A rewarded round for another blocked group is replaced too: one active
// round, so still one reward at a time.
func TestEarnReplacesARoundForAnotherGroup(t *testing.T) {
	f := newGameFixture(t)
	ctx := context.Background()
	f.youtube.Mode = domain.ModeEnforce
	if err := f.s.UpdateGroup(ctx, f.youtube, t0); err != nil {
		t.Fatal(err)
	}
	m := domain.MinuteOf(t0)
	var usage []domain.UsageDelta
	for i := range 65 {
		usage = append(usage, domain.UsageDelta{Device: phoneKey, Group: f.youtube.ID, Minute: m - 65 + domain.Minute(i), Bytes: 4_000_000})
	}
	if err := f.s.CommitPoll(ctx, store.PollCommit{Sightings: []domain.DeviceSighting{{Key: phoneKey, IP: phoneIP, At: t0}}, Usage: usage}); err != nil {
		t.Fatal(err)
	}
	if err := f.led.Recompute(ctx, domain.MinuteRange{From: m - 24*60, To: m + 1}, m); err != nil {
		t.Fatal(err)
	}
	yt := f.start(t, groupPtr(f.youtube.ID))
	if !yt.Rewarded {
		t.Fatal("youtube round not rewarded")
	}
	rd := f.start(t, groupPtr(f.reddit.ID))
	if rd.ID == yt.ID || !rd.Rewarded || rd.Group == nil || *rd.Group != f.reddit.ID {
		t.Fatalf("reddit round = %+v", rd)
	}
	if r, _ := f.s.GetRound(ctx, yt.ID); r.Status != domain.RoundAbandoned {
		t.Fatalf("youtube round status = %s", r.Status)
	}
	if active, ok, _ := f.s.ActiveRound(ctx, f.person.ID); !ok || active.ID != rd.ID {
		t.Fatal("more than one round active")
	}
}

func TestRoundViewCountsMissedQuestionsStillWaiting(t *testing.T) {
	f := newGameFixture(t)
	v := f.start(t, nil)
	res := f.answer(t, v.ID, true)
	if res.Round.Retry != 1 || res.Round.Wrong != 1 {
		t.Fatalf("after a miss: retry %d wrong %d", res.Round.Retry, res.Round.Wrong)
	}
	for res.Round.Retry > 0 {
		res = f.answer(t, v.ID, false)
		if res.Round.Answered > 5 {
			t.Fatalf("missed question not cleared: %+v", res.Round)
		}
	}
	if res.Round.Wrong != 1 {
		t.Fatalf("mistakes = %d", res.Round.Wrong)
	}
}
