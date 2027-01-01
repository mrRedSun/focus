package ledger

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/store"
)

// win stores a won round of Reddit, offset minutes after t0.
func (f *fixture) win(t *testing.T, offset, minutes int) {
	t.Helper()
	ctx := context.Background()
	at := t0.Add(time.Duration(offset) * time.Minute)
	r := domain.GameRound{
		ID: fmt.Sprintf("round%d", offset), Person: f.alex.ID, Group: &f.reddit.ID, Game: "flags", Status: domain.RoundActive,
		Rewarded: true, StartedAt: at, ExpiresAt: at.Add(time.Hour), AskedAt: at, Seq: 1, State: []byte("{}"),
	}
	if err := f.s.CreateRound(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.Status, r.FinishedAt = domain.RoundWon, at
	granted, err := f.s.SaveAnswer(ctx, store.AnswerCommit{
		Round: r, PrevSeq: 1, Fact: domain.FactStat{Game: "flags", Fact: "FR", LastAt: at},
		Grant: &domain.Grant{Person: f.alex.ID, Group: f.reddit.ID, RoundID: r.ID, CreatedAt: at, Minutes: minutes},
	})
	if err != nil || !granted {
		t.Fatalf("granted %v %v", granted, err)
	}
}

// poll recomputes the last hour, as the collector does.
func (f *fixture) poll(t *testing.T, offset int) {
	t.Helper()
	now := domain.MinuteOf(t0).Add(offset)
	if err := f.l.Recompute(context.Background(), domain.MinuteRange{From: now - 60, To: now + 1}, now); err != nil {
		t.Fatal(err)
	}
}

// recorded is the stored Reddit blocks as [start, end) after t0.
func (f *fixture) recorded(t *testing.T) string {
	t.Helper()
	m := domain.MinuteOf(t0)
	blocks, err := f.s.Blocks(context.Background(), domain.MinuteRange{From: m - 2000, To: m + 2000})
	if err != nil {
		t.Fatal(err)
	}
	out := ""
	for _, b := range blocks {
		if b.Group == f.reddit.ID {
			out += fmt.Sprintf("[%d,%d) %d/%d ", b.Start-m, b.End-m, b.UsedMin, b.LimitMin)
		}
	}
	return out
}

// The reset (04:00 UTC) is 600 minutes after t0.
func TestARecordedBlockEndsAtAWinAndStartsAgain(t *testing.T) {
	f := newFixture(t)
	f.usage(t, f.phone, f.reddit, span(0, 30, 500_000), nil)
	f.poll(t, 30)
	if got := f.recorded(t); got != "[30,600) 30/30 " {
		t.Fatalf("before the win: %s", got)
	}

	// Hours later, far outside the hour a poll recomputes.
	f.win(t, 300, 4)
	f.poll(t, 301)
	if got := f.recorded(t); got != "[30,300) 30/30 " {
		t.Fatalf("after the win: %s", got)
	}
	f.poll(t, 400)
	if got := f.recorded(t); got != "[30,300) 30/30 " {
		t.Fatalf("with unused minutes: %s", got)
	}

	f.usage(t, f.phone, f.reddit, span(410, 414, 500_000), nil)
	f.poll(t, 414)
	if got := f.recorded(t); got != "[30,300) 30/30 [414,600) 34/34 " {
		t.Fatalf("after the earned minutes: %s", got)
	}
}

// The first poll after the upgrade finds wins without a mark on the recorded
// blocks. It puts today's block right, however old, and leaves yesterday's.
func TestTheFirstPollCorrectsOnlyTheCurrentDay(t *testing.T) {
	for _, tt := range []struct {
		name   string
		offset int
		want   string
	}{
		{"on the day of the wins", 500, "[30,100) 30/30 "},
		{"on the next day", 700, "[30,600) 30/30 "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.usage(t, f.phone, f.reddit, span(0, 30, 500_000), nil)
			f.poll(t, 30)
			f.win(t, 100, 5)
			f.win(t, 120, 2)
			f.poll(t, tt.offset)
			if got := f.recorded(t); got != tt.want {
				t.Fatalf("recorded = %s, want %s", got, tt.want)
			}
		})
	}
}
