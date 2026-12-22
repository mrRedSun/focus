package collector

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/router/routertest"
	"github.com/mrRedSun/focus/internal/store"
)

// YouTube video cache addresses (documentation range).
const (
	cacheA = "203.0.113.11"
	cacheB = "203.0.113.12"
	cacheC = "203.0.113.13"
	cacheD = "203.0.113.14"
	cacheE = "203.0.113.15"
)

func videoAnswer(t *testing.T, at time.Time, client, addr string) string {
	t.Helper()
	const q = "rr1---sn-abc123.googlevideo.com"
	return logLine(at, client, q, answer(t, q, answerRR{name: q, a: addr}))
}

// downloadAnswer is a lookup on Google's download CDN, which answers from
// the same cache servers as googlevideo.com.
func downloadAnswer(t *testing.T, at time.Time, client, addr string) string {
	t.Helper()
	const q = "rr1---sn-abc123.gvt1.com"
	return logLine(at, client, q, answer(t, q, answerRR{name: q, a: addr}))
}

// The live miss: a device whose DNS the router never sees streamed YouTube
// from a cache address. Another client's gvt1.com lookups (outside the
// catalogue then) had made YouTube's cache addresses ambiguous in the shared
// table, so nothing was counted. The table is built at schema 5 as the
// deployed version stored it; opening it migrates (gvt1.com becomes a
// co-hosted YouTube name) and the first poll heals the gvt1.com causes, so
// the DNS-blind device is charged at once. Collisions with an unknown or a
// genuine third-party cause stay.
func TestCohostedPoisonedTableHealsAfterMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "focus.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`}
	for _, name := range []string{"0001_init.sql", "0002_owner_devices_only.sql", "0003_shared_addresses.sql",
		"0004_collision_causes.sql", "0005_reddit_sibling_domains.sql"} {
		body, err := os.ReadFile(filepath.Join("..", "store", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		stmts = append(stmts, string(body))
	}
	u := func(d time.Duration) int64 { return t0.Add(d).Unix() }
	googlevideo1, googlevideo2, gvt1 := u(-2*time.Hour), u(-time.Hour), u(-30*time.Minute)
	stmts = append(stmts,
		`INSERT INTO schema_migrations VALUES (1, 0), (2, 0), (3, 0), (4, 0), (5, 0)`,
		`INSERT INTO groups (id, name, active_bytes_per_min, audio_max_bytes_per_min, exempt_marker_window_min,
			foreground_window_min, gap_bridge_min, quota_model, limit_min, reset_at_min, updated_at)
			VALUES (1, 'Reddit', 300000, 0, 10, 3, 2, 'daily', 30, 240, 0),
			       (2, 'YouTube', 300000, 2000000, 10, 3, 2, 'daily', 60, 240, 0)`,
		`INSERT INTO group_domains (group_id, suffix, class) VALUES
			(1, 'reddit.com', 'strong'), (2, 'googlevideo.com', 'strong'), (2, 'youtube.com', 'shared'),
			(2, 'music.youtube.com', 'exempt_marker')`,
	)
	for _, q := range stmts {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	rows := []struct {
		q    string
		args []any
	}{
		// Two googlevideo.com sightings, then a gvt1.com cause.
		{`INSERT INTO shared_addresses VALUES (?, 0, 0)`, []any{cacheA}},
		{`INSERT INTO shared_address_groups VALUES (?, 2, ?, ?, 2)`, []any{cacheA, googlevideo1, googlevideo2}},
		{`INSERT INTO shared_address_causes VALUES (?, 'gvt1.com', 'other', ?)`, []any{cacheA, gvt1}},
		// One googlevideo.com sighting and a gvt1.com cause.
		{`INSERT INTO shared_addresses VALUES (?, 0, 0)`, []any{cacheB}},
		{`INSERT INTO shared_address_groups VALUES (?, 2, ?, ?, 1)`, []any{cacheB, googlevideo2, googlevideo2}},
		{`INSERT INTO shared_address_causes VALUES (?, 'gvt1.com', 'other', ?)`, []any{cacheB, gvt1}},
		// gvt1.com and a genuine third-party name.
		{`INSERT INTO shared_addresses VALUES (?, 0, 0)`, []any{cacheC}},
		{`INSERT INTO shared_address_groups VALUES (?, 2, ?, ?, 2)`, []any{cacheC, googlevideo1, googlevideo2}},
		{`INSERT INTO shared_address_causes VALUES (?, 'gvt1.com', 'other', ?)`, []any{cacheC, gvt1}},
		{`INSERT INTO shared_address_causes VALUES (?, 'example.net', 'other', ?)`, []any{cacheC, gvt1}},
		// An outside sighting whose cause was not recorded.
		{`INSERT INTO shared_addresses VALUES (?, ?, 0)`, []any{cacheD, gvt1}},
		{`INSERT INTO shared_address_groups VALUES (?, 2, ?, ?, 2)`, []any{cacheD, googlevideo1, googlevideo2}},
		// No YouTube sighting at all: only the time of an outside answer.
		{`INSERT INTO shared_addresses VALUES (?, ?, 0)`, []any{cacheE, gvt1}},
	}
	for _, r := range rows {
		if _, err := db.ExecContext(ctx, r.q, r.args...); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	s, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if seeded, err := s.SeedGroups(ctx, catalogue.Seed(), t0); err != nil || seeded {
		t.Fatalf("seeded an existing database: %v %v", seeded, err)
	}
	h := &harness{s: s, fake: routertest.New(), set: settings()}
	h.c = h.newCollector()
	h.claim(t)
	youtube := h.group(t, "YouTube")
	var f feed
	flows := func(reply int64) []string {
		return []string{flowLine(vpnIP, cacheA, 6001, reply), flowLine(vpnIP, cacheB, 6002, reply),
			flowLine(vpnIP, cacheC, 6003, reply), flowLine(vpnIP, cacheD, 6004, reply), flowLine(vpnIP, cacheE, 6005, reply)}
	}
	h.poll(t, f.snap(t0, "", flows(5000)...))
	h.poll(t, f.snap(t0.Add(time.Minute), "", flows(605_000)...))

	if b, sh, amb := sum(h.vpnUsage(t, youtube)); b != 1_200_000 || sh != 1_200_000 || amb != 0 {
		t.Fatalf("vpn: bytes %d shared %d ambiguous %d, want the two healed addresses", b, sh, amb)
	}
	stats, _ := h.s.SharedSummary(ctx)
	for _, st := range stats {
		if st.Name == "YouTube" && (st.Exclusive != 2 || st.Ambiguous != 2) {
			t.Fatalf("summary = %+v", stats)
		}
	}
	for _, cause := range collisions(t, h)["YouTube"] {
		if cause.Domain == "gvt1.com" {
			t.Fatalf("gvt1.com still a collision: %+v", cause)
		}
	}
	stored, _ := h.s.SharedAddresses(ctx)
	byAddr := map[string]domain.SharedAddress{}
	for _, a := range stored {
		byAddr[a.Addr.String()] = a
	}
	if a := byAddr[cacheA]; len(a.Causes) != 0 || a.Groups[0].Sightings != 3 {
		t.Fatalf("healed address = %+v", a)
	}
	if a := byAddr[cacheC]; len(a.Causes) != 1 || a.Causes[0].Domain != "example.net" {
		t.Fatalf("third-party collision = %+v", a)
	}
	// Sightings without a cause are not cleared.
	if a := byAddr[cacheD]; a.OtherSeen.Unix() != gvt1 {
		t.Fatalf("unknown cause = %+v", a)
	}
	if a := byAddr[cacheE]; a.OtherSeen.Unix() != gvt1 || len(a.Groups) != 0 {
		t.Fatalf("address without a group = %+v", a)
	}
}

// An address only ever answered for gvt1.com belongs to YouTube in the
// shared table, once it has the minimum sightings.
func TestAddressSeenOnlyThroughACohostedNameCounts(t *testing.T) {
	for _, tt := range []struct {
		name    string
		lookups int
		want    int64
	}{
		{"below the minimum sightings", 1, 0},
		{"at the minimum sightings", 2, 600_000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.claim(t)
			youtube := h.group(t, "YouTube")
			var lines string
			for i := range tt.lookups {
				lines += downloadAnswer(t, t0.Add(-time.Duration(tt.lookups-i)*time.Minute), strayIP, cacheA)
			}
			var f feed
			h.poll(t, f.snap(t0, lines, flowLine(vpnIP, cacheA, 6001, 5000)))
			h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(vpnIP, cacheA, 6001, 605_000)))
			if b, sh, amb := sum(h.vpnUsage(t, youtube)); b != tt.want || sh != tt.want || amb != 0 {
				t.Fatalf("vpn: bytes %d shared %d ambiguous %d", b, sh, amb)
			}
			for _, c := range collisions(t, h) {
				if len(c) != 0 {
					t.Fatalf("collisions = %+v", c)
				}
			}
		})
	}
}

// A device whose own DNS shows it looked the address up on the download CDN
// is downloading (Chrome, Play), not watching: it is not charged, not even
// as ambiguous, although the address is exclusive to YouTube in the shared
// table. A DNS-blind device on the same address is charged (the accepted
// trade-off).
func TestCohostedDownloadIsNotChargedToTheDeviceThatLookedItUp(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	youtube := h.group(t, "YouTube")
	lines := videoAnswer(t, t0.Add(-3*time.Minute), strayIP, cacheA) + videoAnswer(t, t0.Add(-2*time.Minute), strayIP, cacheA) +
		downloadAnswer(t, t0.Add(-time.Minute), phoneIP, cacheA)
	var f feed
	h.poll(t, f.snap(t0, lines, flowLine(phoneIP, cacheA, 6001, 5000), flowLine(vpnIP, cacheA, 6002, 5000)))
	h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(phoneIP, cacheA, 6001, 5_005_000), flowLine(vpnIP, cacheA, 6002, 605_000)))

	if b, sh, amb := sum(h.usage(t, youtube)); b != 600_000 || sh != 600_000 || amb != 0 {
		t.Fatalf("youtube: bytes %d shared %d ambiguous %d, want only the vpn peer's", b, sh, amb)
	}
	if b, _, _ := sum(h.vpnUsage(t, youtube)); b != 600_000 {
		t.Fatalf("vpn bytes %d", b)
	}
}

// A genuine third-party name on the same address still blocks attribution,
// whatever co-hosted lookups there were.
func TestThirdPartyNameStillMakesACohostedAddressAmbiguous(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	youtube := h.group(t, "YouTube")
	lines := videoAnswer(t, t0.Add(-4*time.Minute), strayIP, cacheA) + videoAnswer(t, t0.Add(-3*time.Minute), strayIP, cacheA) +
		downloadAnswer(t, t0.Add(-2*time.Minute), strayIP, cacheA) +
		logLine(t0.Add(-time.Minute), strayIP, "cdn.example.com", answer(t, "cdn.example.com", answerRR{name: "cdn.example.com", a: cacheA}))
	var f feed
	h.poll(t, f.snap(t0, lines, flowLine(vpnIP, cacheA, 6001, 5000)))
	h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(vpnIP, cacheA, 6001, 605_000)))
	if rows := h.vpnUsage(t, youtube); len(rows) != 0 {
		t.Fatalf("vpn counted through an ambiguous address: %+v", rows)
	}
	if c := collisions(t, h)["YouTube"]; len(c) != 1 || c[0].Domain != "example.com" {
		t.Fatalf("collisions = %+v", c)
	}
}

// collisions returns the stored collision causes by group name.
func collisions(t *testing.T, h *harness) map[string][]domain.GroupCollision {
	t.Helper()
	cols, err := h.s.Collisions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]domain.GroupCollision{}
	for _, c := range cols {
		out[c.Name] = c.Causes
	}
	return out
}
