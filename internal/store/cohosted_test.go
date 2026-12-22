package store

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mrRedSun/focus/internal/domain"
)

// schema5 creates a database at version 5 (before the co-hosted class) and
// runs extra statements on it.
func schema5(t *testing.T, extra ...string) string {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "focus.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmts := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`}
	for _, name := range []string{"0001_init.sql", "0002_owner_devices_only.sql", "0003_shared_addresses.sql",
		"0004_collision_causes.sql", "0005_reddit_sibling_domains.sql"} {
		body, err := fs.ReadFile(migrations, "migrations/"+name)
		if err != nil {
			t.Fatal(err)
		}
		stmts = append(stmts, string(body))
	}
	stmts = append(stmts, `INSERT INTO schema_migrations VALUES (1, 0), (2, 0), (3, 0), (4, 0), (5, 0)`)
	for _, q := range append(stmts, extra...) {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

const schema5Groups = `INSERT INTO groups (id, name, active_bytes_per_min, audio_max_bytes_per_min, exempt_marker_window_min,
	foreground_window_min, gap_bridge_min, quota_model, limit_min, updated_at)
	VALUES (1, 'Reddit', 1, 0, 10, 3, 2, 'daily', 30, 0), (2, 'YouTube', 1, 2000000, 10, 3, 2, 'daily', 60, 0)`

func domainsByGroup(t *testing.T, s *Store) map[string][]string {
	t.Helper()
	groups, err := s.ListGroups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, g := range groups {
		for _, d := range g.Domains {
			out[g.Name] = append(out[g.Name], d.Suffix+" "+string(d.Class))
		}
	}
	return out
}

// TestMigrationAddsCohostedClassToAPopulatedDatabase opens a schema-5
// database with domains, usage and a poisoned shared address table: the
// rebuild of group_domains keeps every row, gvt1.com is added to YouTube
// once, and the shared table is left for the collector's heal.
func TestMigrationAddsCohostedClassToAPopulatedDatabase(t *testing.T) {
	ctx := context.Background()
	path := schema5(t, schema5Groups,
		`INSERT INTO group_domains (group_id, suffix, class) VALUES (1, 'reddit.com', 'strong'),
			(2, 'googlevideo.com', 'strong'), (2, 'youtube.com', 'shared'), (2, 'music.youtube.com', 'exempt_marker')`,
		`INSERT INTO devices (id, kind, ident, first_seen, last_seen) VALUES (1, 'wifi', '02:00:00:00:00:01', 0, 0)`,
		`INSERT INTO usage_minutes (device_id, group_id, minute, bytes) VALUES (1, 2, 100, 5000)`,
		`INSERT INTO shared_addresses VALUES ('203.0.113.11', 0, 0), ('203.0.113.14', 1766340000, 0)`,
		`INSERT INTO shared_address_groups VALUES ('203.0.113.11', 2, 1766330000, 1766335000, 1), ('203.0.113.14', 2, 1766330000, 1766335000, 2)`,
		`INSERT INTO shared_address_causes VALUES ('203.0.113.11', 'gvt1.com', 'other', 1766340000)`,
	)
	for range 2 { // the second open must not add anything again
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string][]string{
			"Reddit":  {"reddit.com strong"},
			"YouTube": {"gvt1.com cohosted", "music.youtube.com exempt_marker", "youtube.com shared", "googlevideo.com strong"},
		}
		if got := domainsByGroup(t, s); !reflect.DeepEqual(got, want) {
			t.Fatalf("domains = %v, want %v", got, want)
		}
		var usage int64
		if err := s.db.QueryRowContext(ctx, `SELECT bytes FROM usage_minutes`).Scan(&usage); err != nil || usage != 5000 {
			t.Fatalf("usage = %d %v", usage, err)
		}
		shared, err := s.SharedAddresses(ctx)
		if err != nil || len(shared) != 2 || len(shared[0].Causes) != 1 || shared[0].Causes[0].Domain != "gvt1.com" ||
			shared[1].OtherSeen.Unix() != 1766340000 {
			t.Fatalf("shared = %+v %v", shared, err)
		}
		// The rebuilt table keeps its constraints.
		if _, err := s.db.ExecContext(ctx, `INSERT INTO group_domains VALUES (1, 'x.example', 'weak')`); err == nil {
			t.Fatal("unknown class accepted")
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO group_domains VALUES (1, 'gvt1.com', 'strong')`); err == nil {
			t.Fatal("duplicate suffix accepted")
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO group_domains VALUES (99, 'x.example', 'strong')`); err == nil {
			t.Fatal("unknown group accepted")
		}
		_ = s.Close()
	}
}

func TestMigrationKeepsAnExistingGvt1Rule(t *testing.T) {
	ctx := context.Background()
	path := schema5(t, schema5Groups,
		`INSERT INTO group_domains (group_id, suffix, class) VALUES (2, 'googlevideo.com', 'strong'), (1, 'gvt1.com', 'shared')`)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := map[string][]string{"Reddit": {"gvt1.com shared"}, "YouTube": {"googlevideo.com strong"}}
	if got := domainsByGroup(t, s); !reflect.DeepEqual(got, want) {
		t.Fatalf("domains = %v, want %v", got, want)
	}
	// The new class can be stored.
	g, err := s.GetGroup(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	g.Domains = append(g.Domains, domain.DomainRule{Suffix: "download.example", Class: domain.ClassCohosted})
	if err := s.UpdateGroup(ctx, g, t0); err != nil {
		t.Fatal(err)
	}
}
