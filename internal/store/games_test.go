package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// A populated schema-6 database gets both phase 3 migrations: groups keep
// their settings, are in shadow mode and get the default reward.
func TestMigrationToEarnMinutesFromAPopulatedDatabase(t *testing.T) {
	ctx := context.Background()
	path := schemaAt(t, 6, schema5Groups,
		`INSERT INTO group_domains (group_id, suffix, class) VALUES (1, 'reddit.com', 'strong')`,
		`INSERT INTO people (id, name, created_at) VALUES (1, 'Sam', 0)`)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	groups, err := s.ListGroups(ctx)
	if err != nil || len(groups) != 2 {
		t.Fatalf("groups %v %v", groups, err)
	}
	for _, g := range groups {
		if g.Mode != domain.ModeShadow || g.Reward != domain.DefaultReward || g.Quota.LimitMin == 0 {
			t.Fatalf("%s = %+v", g.Name, g)
		}
	}
	g := groups[0]
	g.Reward = domain.Reward{Minutes: 5, Rounds: 0}
	if err := s.UpdateGroup(ctx, g, t0); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetGroup(ctx, g.ID); got.Reward != g.Reward {
		t.Fatalf("reward = %+v", got.Reward)
	}
}

func round(id string, person domain.PersonID) domain.GameRound {
	return domain.GameRound{ID: id, Person: person, Game: "multiplication", Status: domain.RoundActive, Rewarded: true,
		StartedAt: t0, ExpiresAt: t0.Add(15 * time.Minute), AskedAt: t0, Seq: 1, State: []byte(`{"seq":1}`)}
}

func TestRoundsGrantsAndFacts(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	p, _ := s.CreatePerson(ctx, "Sam", t0)
	r := round("a1", p.ID)
	r.Group = &groups[0].ID
	if err := s.CreateRound(ctx, r); err != nil {
		t.Fatal(err)
	}
	// One active round per person.
	if err := s.CreateRound(ctx, round("a2", p.ID)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second active round: %v", err)
	}
	got, ok, err := s.ActiveRound(ctx, p.ID)
	if err != nil || !ok || got.ID != "a1" || *got.Group != groups[0].ID || !got.AskedAt.Equal(t0) || string(got.State) != `{"seq":1}` {
		t.Fatalf("active = %+v %v %v", got, ok, err)
	}

	next := got
	next.Seq, next.State, next.Status, next.FinishedAt = 2, []byte(`{"seq":2}`), domain.RoundWon, t0.Add(time.Minute)
	grant := &domain.Grant{Person: p.ID, Group: groups[0].ID, RoundID: "a1", CreatedAt: t0, Start: t0, Until: t0.Add(3 * time.Minute)}
	fact := domain.FactStat{Fact: "3x7", Attempts: 1, Streak: 1, TotalMS: 2000, LastAt: t0}
	granted, err := s.SaveAnswer(ctx, AnswerCommit{Round: next, PrevSeq: 1, Fact: fact, Grant: grant, MaxGrants: 1, GrantsSince: t0.Add(-time.Hour)})
	if err != nil || !granted {
		t.Fatalf("granted %v err %v", granted, err)
	}
	// The same answer again: the round moved on, nothing is written.
	if _, err := s.SaveAnswer(ctx, AnswerCommit{Round: next, PrevSeq: 1, Fact: fact, Grant: grant}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("replay: %v", err)
	}
	if _, ok, _ := s.ActiveRound(ctx, p.ID); ok {
		t.Fatal("won round still active")
	}
	facts, err := s.FactStats(ctx, p.ID, "multiplication")
	if err != nil || len(facts) != 1 || facts[0] != fact {
		t.Fatalf("facts = %+v %v", facts, err)
	}
	grants, err := s.Grants(ctx, t0.Add(time.Minute))
	if err != nil || len(grants) != 1 || grants[0].RoundID != "a1" || !grants[0].Until.Equal(t0.Add(3*time.Minute)) {
		t.Fatalf("grants = %+v %v", grants, err)
	}
	if over, _ := s.GrantsOverlapping(ctx, t0.Add(3*time.Minute), t0.Add(time.Hour)); len(over) != 0 {
		t.Fatalf("overlapping after its end: %+v", over)
	}
	if n, _ := s.CountGrants(ctx, p.ID, groups[0].ID, t0); n != 1 {
		t.Fatalf("count = %d", n)
	}

	// A new round can start now; abandoning it twice is refused the second time.
	if err := s.CreateRound(ctx, round("a3", p.ID)); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.FinishRound(ctx, "a3", domain.RoundAbandoned, t0); err != nil || !ok {
		t.Fatalf("abandon %v %v", ok, err)
	}
	if ok, _ := s.FinishRound(ctx, "a3", domain.RoundAbandoned, t0); ok {
		t.Fatal("finished twice")
	}
	if _, err := s.GetRound(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}
