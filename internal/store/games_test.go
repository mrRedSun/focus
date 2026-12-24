package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// A populated schema-6 database gets both phase 3 migrations: groups keep
// their settings, are in shadow mode and get the reward migration 0008
// gave existing groups, not today's default for new ones.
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
		if g.Mode != domain.ModeShadow || g.Reward != (domain.Reward{Minutes: 3, Rounds: 5}) || g.Quota.LimitMin == 0 {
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

// The seed and a group saved without a reward get the default, written
// explicitly: the column default of migration 0008 is older.
func TestNewGroupsGetTheDefaultReward(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	g := groups[0]
	g.ID, g.Name, g.Domains, g.Reward = 0, "Other", nil, domain.Reward{}
	created, err := s.CreateGroup(ctx, g, t0)
	if err != nil {
		t.Fatal(err)
	}
	groups, err = s.ListGroups(ctx)
	if err != nil || created.ID == 0 || len(groups) != 3 {
		t.Fatalf("groups %v %v", groups, err)
	}
	for _, g := range groups {
		if g.Reward != (domain.Reward{Minutes: 5, Rounds: 5}) {
			t.Fatalf("%s reward = %+v", g.Name, g.Reward)
		}
	}
}

// A populated schema-8 database loses only the unblocks table: groups (with
// mode and reward), enforced blocks, rounds, facts and grants stay.
func TestMigrationRemovesUnblocksFromAPopulatedDatabase(t *testing.T) {
	ctx := context.Background()
	path := schemaAt(t, 8, schema5Groups,
		`UPDATE groups SET mode = 'enforce', reward_min = 7 WHERE id = 1`,
		`INSERT INTO people (id, name, created_at) VALUES (1, 'Sam', 0)`,
		`INSERT INTO unblocks (person_id, group_id, created_at, until, created_by) VALUES (1, 1, 1, 2, 'owner')`,
		`INSERT INTO enforced_blocks VALUES (1, 1, 100, 200, 6000, 6060, 4, 2)`,
		`INSERT INTO game_rounds VALUES ('a1', 1, 1, 'multiplication', 'won', 1, 6000, 6900, 6100, 6000000, 2, '{}')`,
		`INSERT INTO game_facts VALUES (1, 'multiplication', '3x7', 2, 1, 1, 4000, 6100)`,
		`INSERT INTO grants (person_id, group_id, round_id, created_at, start, until) VALUES (1, 1, 'a1', 6100, 6100, 6400)`,
	)
	for range 2 { // the second open must not change anything again
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		groups, err := s.ListGroups(ctx)
		if err != nil || len(groups) != 2 || groups[0].Mode != domain.ModeEnforce || groups[1].Mode != domain.ModeShadow ||
			groups[0].Reward.Minutes != 7 || groups[1].Reward.Minutes != 3 {
			t.Fatalf("groups %+v %v", groups, err)
		}
		if b, err := s.EnforcedBlocks(ctx, domain.MinuteRange{From: 0, To: 1000}); err != nil || len(b) != 1 || b[0].Devices != 2 {
			t.Fatalf("enforced %+v %v", b, err)
		}
		if r, err := s.GetRound(ctx, "a1"); err != nil || r.Status != domain.RoundWon {
			t.Fatalf("round %+v %v", r, err)
		}
		if f, err := s.FactStats(ctx, 1, "multiplication"); err != nil || len(f) != 1 || f[0].Attempts != 2 {
			t.Fatalf("facts %+v %v", f, err)
		}
		if g, err := s.Grants(ctx, time.Unix(6200, 0)); err != nil || len(g) != 1 || g[0].RoundID != "a1" {
			t.Fatalf("grants %+v %v", g, err)
		}
		var left int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name LIKE 'unblocks%'`).Scan(&left); err != nil || left != 0 {
			t.Fatalf("unblocks objects left: %d %v", left, err)
		}
		_ = s.Close()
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
	fact := domain.FactStat{Game: "multiplication", Fact: "3x7", Attempts: 1, Streak: 1, TotalMS: 2000, LastAt: t0}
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

func TestReplaceStateOnlyWritesOverTheStateItRead(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	p, _ := s.CreatePerson(ctx, "Sam", t0)
	if err := s.CreateRound(ctx, round("a1", p.ID)); err != nil {
		t.Fatal(err)
	}
	replace := func(id, old, state string) bool {
		t.Helper()
		ok, err := s.ReplaceState(ctx, id, []byte(old), []byte(state))
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !replace("a1", `{"seq":1}`, `{"seq":1,"started":1}`) {
		t.Fatal("not written")
	}
	if replace("a1", `{"seq":1}`, `{"seq":1,"started":2}`) || replace("a2", `{"seq":1}`, `{}`) {
		t.Fatal("written over another state or round")
	}
	if r, _ := s.GetRound(ctx, "a1"); string(r.State) != `{"seq":1,"started":1}` || r.Seq != 1 {
		t.Fatalf("round = %+v", r)
	}
	if _, err := s.FinishRound(ctx, "a1", domain.RoundAbandoned, t0); err != nil {
		t.Fatal(err)
	}
	if replace("a1", `{"seq":1,"started":1}`, `{}`) {
		t.Fatal("a finished round was changed")
	}
}
