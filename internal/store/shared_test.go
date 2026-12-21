package store

import (
	"context"
	"database/sql"
	"io/fs"
	"net/netip"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

func TestSharedAddressesSurviveReopen(t *testing.T) {
	s, path := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	reddit, youtube := groups[0].ID, groups[1].ID
	a, b, c := netip.MustParseAddr("198.51.100.140"), netip.MustParseAddr("198.51.100.200"), netip.MustParseAddr("192.0.2.9")
	rows := []domain.SharedAddress{
		{Addr: b, OtherSeen: t0.Add(time.Hour), Groups: []domain.SharedSighting{
			{Group: reddit, FirstSeen: t0, LastSeen: t0.Add(time.Minute), Sightings: 2},
			{Group: youtube, FirstSeen: t0, LastSeen: t0, Sightings: 1},
		}, Causes: []domain.CollisionCause{
			{Domain: "devvit.net", Kind: domain.CollisionOther, LastSeen: t0},
			{Domain: "youtube.com", Kind: domain.CollisionShared, LastSeen: t0},
		}},
		{Addr: a, SharedSeen: t0, Groups: []domain.SharedSighting{{Group: youtube, FirstSeen: t0, LastSeen: t0, Sightings: 7}}},
		{Addr: c, OtherSeen: t0, Causes: []domain.CollisionCause{{Domain: "example.org", Kind: domain.CollisionOther, LastSeen: t0}}},
	}
	summary := []domain.SharedGroupCount{{Group: reddit, Exclusive: 3, Ambiguous: 1}}
	status := domain.CollectorStatus{LastPollAt: t0, LastSuccessAt: t0, SharedSize: 3, SharedDropped: 4, SharedBytes: 5}
	if err := s.CommitPoll(ctx, PollCommit{Shared: domain.SharedChanges{Upserts: rows}, SharedSummary: summary, Status: status}); err != nil {
		t.Fatal(err)
	}
	// A later poll rewrites b with fewer groups and deletes c.
	b2 := domain.SharedAddress{Addr: b, OtherSeen: t0.Add(2 * time.Hour), Groups: rows[0].Groups[:1],
		Causes: []domain.CollisionCause{{Domain: "devvit.net", Kind: domain.CollisionOther, LastSeen: t0.Add(time.Hour)}}}
	if err := s.CommitPoll(ctx, PollCommit{Shared: domain.SharedChanges{Upserts: []domain.SharedAddress{b2}, Deletes: []netip.Addr{c}}, SharedSummary: summary, Status: status}); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.SharedAddresses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.SharedAddress{rows[1], b2} // ordered by address text
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("after reopen:\n got %+v\nwant %+v", got, want)
	}
	for _, table := range []string{"shared_address_groups", "shared_address_causes"} {
		var orphans int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE addr = ?`, c.String()).Scan(&orphans); err != nil || orphans != 0 {
			t.Fatalf("%s rows of a deleted address: %d %v", table, orphans, err)
		}
	}
	stats, err := s.SharedSummary(ctx)
	if err != nil || len(stats) != 2 || stats[0].Name != "Reddit" || stats[0].Exclusive != 3 || stats[0].Ambiguous != 1 ||
		stats[1].Name != "YouTube" || stats[1].Exclusive != 0 {
		t.Fatalf("summary = %+v %v", stats, err)
	}
	st, _ := s.CollectorStatus(ctx)
	if st.SharedSize != 3 || st.SharedDropped != 4 || st.SharedBytes != 5 {
		t.Fatalf("status = %+v", st)
	}
}

func TestCollisionsAreReplacedEveryPoll(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	reddit := groups[0].ID
	first := []domain.GroupCollision{
		{Group: reddit, Domain: "example.org", Kind: domain.CollisionOther, Addresses: 1, LastSeen: t0.Add(time.Hour)},
		{Group: reddit, Domain: "devvit.net", Kind: domain.CollisionOther, Addresses: 4, LastSeen: t0},
		{Group: reddit, Domain: "", Kind: domain.CollisionShared, Addresses: 2, LastSeen: t0},
	}
	if err := s.CommitPoll(ctx, PollCommit{Collisions: first}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Collisions(ctx)
	if err != nil || len(got) != 2 || got[0].Name != "Reddit" || got[1].Name != "YouTube" || len(got[1].Causes) != 0 {
		t.Fatalf("collisions = %+v %v", got, err)
	}
	want := []domain.GroupCollision{first[1], first[2], first[0]} // most addresses first
	if !reflect.DeepEqual(got[0].Causes, want) {
		t.Fatalf("reddit causes:\n got %+v\nwant %+v", got[0].Causes, want)
	}
	if err := s.CommitPoll(ctx, PollCommit{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Collisions(ctx); len(got[0].Causes) != 0 {
		t.Fatalf("after an empty poll = %+v", got)
	}
}

// TestMigrationAddsRedditSiblingDomainsOnce opens a database at version 4
// (before the Reddit sibling domains) with the seeded groups as deployed.
func TestMigrationAddsRedditSiblingDomainsOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "focus.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`}
	for _, name := range []string{"0001_init.sql", "0002_owner_devices_only.sql", "0003_shared_addresses.sql", "0004_collision_causes.sql"} {
		body, err := fs.ReadFile(migrations, "migrations/"+name)
		if err != nil {
			t.Fatal(err)
		}
		stmts = append(stmts, string(body))
	}
	stmts = append(stmts,
		`INSERT INTO schema_migrations VALUES (1, 0), (2, 0), (3, 0), (4, 0)`,
		`INSERT INTO groups (id, name, active_bytes_per_min, audio_max_bytes_per_min, exempt_marker_window_min,
			foreground_window_min, gap_bridge_min, quota_model, limit_min, updated_at)
			VALUES (1, 'Reddit', 1, 0, 10, 3, 2, 'daily', 30, 0), (2, 'Gifts', 1, 0, 10, 3, 2, 'daily', 30, 0)`,
		`INSERT INTO group_domains (group_id, suffix, class) VALUES (1, 'reddit.com', 'strong'), (2, 'redditgifts.com', 'shared')`,
	)
	for _, q := range stmts {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	for range 2 { // the second open must not add anything again
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		groups, err := s.ListGroups(ctx)
		_ = s.Close()
		if err != nil {
			t.Fatal(err)
		}
		suffixes := map[string][]string{}
		for _, g := range groups {
			for _, d := range g.Domains {
				suffixes[g.Name] = append(suffixes[g.Name], d.Suffix+" "+string(d.Class))
			}
		}
		want := map[string][]string{
			"Reddit": {"devvit.net strong", "reddit.com strong", "redditblog.com strong", "reddithelp.com strong"},
			// A suffix another group already lists stays where it is.
			"Gifts": {"redditgifts.com shared"},
		}
		if !reflect.DeepEqual(suffixes, want) {
			t.Fatalf("domains = %v, want %v", suffixes, want)
		}
	}
}

func TestSharedBytesAreStoredPerMinute(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	alex, _ := s.CreatePerson(ctx, "Alex", t0)
	key := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}
	ip := netip.MustParseAddr("10.20.0.20")
	if _, err := s.ClaimDevice(ctx, Claim{Key: key, IP: ip, Person: alex.ID, At: t0.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	m := domain.MinuteOf(t0)
	for range 2 {
		err := s.CommitPoll(ctx, PollCommit{
			Sightings: []domain.DeviceSighting{{Key: key, IP: ip, At: t0}},
			Usage:     []domain.UsageDelta{{Device: key, Group: groups[0].ID, Minute: m, Bytes: 500, SharedBytes: 200}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	rows, _ := s.UsageMinutes(ctx, domain.MinuteRange{From: m, To: m + 1})
	if len(rows) != 1 || rows[0].Bytes != 1000 || rows[0].SharedBytes != 400 {
		t.Fatalf("rows = %+v", rows)
	}
	if err := s.SaveRecompute(ctx, Recomputed{Range: domain.MinuteRange{From: m, To: m + 1}, Outcomes: []domain.UsageMinute{{Device: rows[0].Device, Group: groups[0].ID, Minute: m, Active: true}}}); err != nil {
		t.Fatal(err)
	}
	totals, _ := s.UsageTotals(ctx, domain.MinuteRange{From: m, To: m + 1})
	if len(totals) != 1 || totals[0].SharedBytes != 400 || totals[0].SharedActiveMin != 1 {
		t.Fatalf("totals = %+v", totals)
	}
}

// TestMigrationFromVersion2 opens a database at the schema deployed before
// the shared address table, with usage already stored.
func TestMigrationFromVersion2(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "focus.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`}
	for _, name := range []string{"0001_init.sql", "0002_owner_devices_only.sql"} {
		body, err := fs.ReadFile(migrations, "migrations/"+name)
		if err != nil {
			t.Fatal(err)
		}
		stmts = append(stmts, string(body))
	}
	stmts = append(stmts,
		`INSERT INTO schema_migrations VALUES (1, 0), (2, 0)`,
		`INSERT INTO people (id, name, created_at) VALUES (1, 'Alex', 0)`,
		`INSERT INTO groups (id, name, active_bytes_per_min, audio_max_bytes_per_min, exempt_marker_window_min,
			foreground_window_min, gap_bridge_min, quota_model, limit_min, updated_at)
			VALUES (1, 'Reddit', 1, 0, 10, 3, 2, 'daily', 30, 0)`,
		`INSERT INTO devices (id, kind, ident, person_id, first_seen, last_seen) VALUES (1, 'wifi', 'a', 1, 0, 0)`,
		`INSERT INTO usage_minutes (device_id, group_id, minute, bytes, active) VALUES (1, 1, 100, 5, 1)`,
		`UPDATE collector_status SET cursor_inode = 42, cursor_offset = 1000, backfilled_bytes = 7`,
	)
	for _, q := range stmts {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, _ := s.UsageMinutes(ctx, domain.MinuteRange{From: 0, To: 1000})
	if len(rows) != 1 || rows[0].Bytes != 5 || rows[0].SharedBytes != 0 || !rows[0].Active {
		t.Fatalf("usage after migration = %+v", rows)
	}
	st, err := s.CollectorStatus(ctx)
	if err != nil || st.CursorInode != 42 || st.CursorOffset != 1000 || st.BackfilledBytes != 7 || st.SharedSize != 0 || st.SharedBytes != 0 {
		t.Fatalf("status after migration = %+v %v", st, err)
	}
	if shared, err := s.SharedAddresses(ctx); err != nil || len(shared) != 0 {
		t.Fatalf("shared after migration = %+v %v", shared, err)
	}
	files, _ := migrationFiles()
	var version int
	if err := s.db.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil || version != len(files) {
		t.Fatalf("version = %d %v", version, err)
	}
}
