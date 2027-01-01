package store

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// schemaAt creates a database at the given migration version and runs
// extra statements on it.
func schemaAt(t *testing.T, version int, extra ...string) string {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "focus.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files, err := migrationFiles()
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`}
	for i, name := range files[:version] {
		body, err := fs.ReadFile(migrations, "migrations/"+name)
		if err != nil {
			t.Fatal(err)
		}
		stmts = append(stmts, string(body), fmt.Sprintf(`INSERT INTO schema_migrations VALUES (%d, 0)`, i+1))
	}
	for _, q := range append(stmts, extra...) {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return path
}

// TestMigrationToEnforcementFromAPopulatedDatabase opens a schema-6
// database with groups, people, devices, usage, would-be blocks and a
// shared address table: every group is in shadow mode, nothing else
// changes, and only groups without a co-hosted name keep their sightings as
// strong ones.
func TestMigrationToEnforcementFromAPopulatedDatabase(t *testing.T) {
	ctx := context.Background()
	path := schemaAt(t, 6, schema5Groups,
		`INSERT INTO group_domains (group_id, suffix, class) VALUES (1, 'reddit.com', 'strong'),
			(2, 'googlevideo.com', 'strong'), (2, 'gvt1.com', 'cohosted'), (2, 'youtube.com', 'shared')`,
		`INSERT INTO people (id, name, created_at) VALUES (1, 'Sam', 0)`,
		`INSERT INTO devices (id, kind, ident, person_id, first_seen, last_seen) VALUES (1, 'wifi', '02:00:00:00:00:01', 1, 0, 0)`,
		`INSERT INTO usage_minutes (device_id, group_id, minute, bytes) VALUES (1, 1, 100, 5000)`,
		`INSERT INTO charged_minutes VALUES (1, 1, 100)`,
		`INSERT INTO would_be_blocks (person_id, group_id, start_min, end_min, used_min, limit_min, model)
			VALUES (1, 1, 101, 200, 30, 30, 'daily')`,
		`INSERT INTO shared_addresses VALUES ('203.0.113.10', 0, 0), ('203.0.113.20', 0, 0)`,
		`INSERT INTO shared_address_groups VALUES ('203.0.113.10', 1, 1766330000, 1766335000, 7),
			('203.0.113.20', 2, 1766330000, 1766336000, 4)`,
	)
	for range 2 { // the second open must not change anything again
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		groups, err := s.ListGroups(ctx)
		if err != nil || len(groups) != 2 {
			t.Fatalf("groups %v %v", groups, err)
		}
		for _, g := range groups {
			if g.Mode != domain.ModeShadow {
				t.Fatalf("%s mode = %q, want shadow", g.Name, g.Mode)
			}
		}
		shared, err := s.SharedAddresses(ctx)
		if err != nil || len(shared) != 2 {
			t.Fatalf("shared %+v %v", shared, err)
		}
		reddit, youtube := shared[0].Groups[0], shared[1].Groups[0]
		if reddit.Sightings != 7 || reddit.StrongSightings != 7 || reddit.StrongLastSeen.Unix() != 1766335000 {
			t.Fatalf("reddit sightings = %+v", reddit)
		}
		if youtube.Sightings != 4 || youtube.StrongSightings != 0 || !youtube.StrongLastSeen.IsZero() {
			t.Fatalf("youtube sightings = %+v: a group with a co-hosted name must relearn strong ones", youtube)
		}
		var usage, charged, blocks int
		for q, dst := range map[string]*int{
			`SELECT COUNT(*) FROM usage_minutes`: &usage, `SELECT COUNT(*) FROM charged_minutes`: &charged,
			`SELECT COUNT(*) FROM would_be_blocks`: &blocks,
		} {
			if err := s.db.QueryRowContext(ctx, q).Scan(dst); err != nil {
				t.Fatal(err)
			}
		}
		if usage != 1 || charged != 1 || blocks != 1 {
			t.Fatalf("usage %d charged %d blocks %d", usage, charged, blocks)
		}
		st, err := s.EnforcementStatus(ctx)
		if err != nil || st != (domain.EnforcementStatus{}) {
			t.Fatalf("status = %+v %v", st, err)
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE groups SET mode = 'block' WHERE id = 1`); err == nil {
			t.Fatal("unknown mode accepted")
		}
		_ = s.Close()
	}
}

func TestGroupModeRoundTrip(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	g := groups[0]
	if g.Mode != domain.ModeShadow {
		t.Fatalf("seeded mode = %q", g.Mode)
	}
	g.Mode = domain.ModeEnforce
	if err := s.UpdateGroup(ctx, g, t0); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetGroup(ctx, g.ID)
	if err != nil || got.Mode != domain.ModeEnforce {
		t.Fatalf("mode = %q %v", got.Mode, err)
	}
}

func TestEnforcedBlocksAndStatus(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	p, err := s.CreatePerson(ctx, "Sam", t0)
	if err != nil {
		t.Fatal(err)
	}
	start := domain.MinuteOf(t0)
	b := domain.EnforcedBlock{Person: p.ID, Group: groups[0].ID, Start: start, End: start + 60, FirstApplied: t0, LastApplied: t0, Addresses: 4, Devices: 2}
	if err := s.RecordEnforcedBlocks(ctx, []domain.EnforcedBlock{b}, start); err != nil {
		t.Fatal(err)
	}
	later := b
	later.FirstApplied, later.LastApplied, later.Addresses = t0.Add(time.Minute), t0.Add(time.Minute), 5
	if err := s.RecordEnforcedBlocks(ctx, []domain.EnforcedBlock{later}, start+1); err != nil {
		t.Fatal(err)
	}
	got, err := s.EnforcedBlocks(ctx, domain.MinuteRange{From: start, To: start + 1})
	want := b
	want.LastApplied, want.Addresses = later.LastApplied, 5
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("enforced = %+v %v, want %+v", got, err, want)
	}

	// Once the router no longer holds it, it is over; blocking again later
	// the same day is another block.
	if err := s.RecordEnforcedBlocks(ctx, nil, start+10); err != nil {
		t.Fatal(err)
	}
	again := b
	again.Start = start + 20
	for _, at := range []domain.Minute{start + 20, start + 21} {
		if err := s.RecordEnforcedBlocks(ctx, []domain.EnforcedBlock{again}, at); err != nil {
			t.Fatal(err)
		}
	}
	got, err = s.EnforcedBlocks(ctx, domain.MinuteRange{From: start, To: start + 60})
	want.End = start + 10
	if err != nil || !slices.Equal(got, []domain.EnforcedBlock{want, again}) {
		t.Fatalf("enforced = %+v %v, want %+v and %+v", got, err, want, again)
	}

	st := domain.EnforcementStatus{State: domain.ApplyFailed, LastAttemptAt: t0, LastSuccessAt: t0.Add(-time.Minute), LastError: "nft failed", LANElements: 4, WGElements: 1}
	if err := s.SaveEnforcementStatus(ctx, st); err != nil {
		t.Fatal(err)
	}
	if got, err := s.EnforcementStatus(ctx); err != nil || got != st {
		t.Fatalf("status = %+v %v", got, err)
	}

	// Pruned with the charged minutes.
	if err := s.Prune(ctx, start+61, start+61); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.EnforcedBlocks(ctx, domain.MinuteRange{From: 0, To: start + 1000}); len(got) != 0 {
		t.Fatalf("not pruned: %+v", got)
	}
}
