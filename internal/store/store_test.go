package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
)

var t0 = time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "focus.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func seed(t *testing.T, s *Store) []domain.Group {
	t.Helper()
	ctx := context.Background()
	if ok, err := s.SeedGroups(ctx, catalogue.Seed(), t0); err != nil || !ok {
		t.Fatalf("seed: %v %v", ok, err)
	}
	groups, err := s.ListGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return groups
}

func TestMigrationsAreIdempotentAndRefuseNewerSchema(t *testing.T) {
	s, path := openTest(t)
	ctx := context.Background()
	_ = s.Close()
	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if _, err := s2.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (99, 0)`); err != nil {
		t.Fatal(err)
	}
	_ = s2.Close()
	if _, err := Open(ctx, path); err == nil {
		t.Fatal("opened a database with a newer schema")
	}
}

func TestGroups(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	if len(groups) != 2 || groups[0].Name != "Reddit" || groups[1].Name != "YouTube" {
		t.Fatalf("groups = %+v", groups)
	}
	yt := groups[1]
	if len(yt.Domains) != 8 || yt.Quota.ResetAt != 240 || yt.Detection.AudioMaxBytesPerMin != 2_000_000 {
		t.Fatalf("youtube = %+v", yt)
	}
	if again, err := s.SeedGroups(ctx, catalogue.Seed(), t0); err != nil || again {
		t.Fatalf("second seed: %v %v", again, err)
	}

	yt.Quota = domain.Quota{Model: domain.QuotaRolling, LimitMin: 20, WindowMin: 60, BlockMin: 30}
	yt.Domains = []domain.DomainRule{{Suffix: "googlevideo.com", Class: domain.ClassStrong}}
	if err := s.UpdateGroup(ctx, yt, t0); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetGroup(ctx, yt.ID)
	if err != nil || got.Quota != yt.Quota || len(got.Domains) != 1 {
		t.Fatalf("updated = %+v, %v", got, err)
	}

	// A suffix can belong to one group only.
	dup := groups[0]
	dup.Domains = append(dup.Domains, domain.DomainRule{Suffix: "googlevideo.com", Class: domain.ClassStrong})
	if err := s.UpdateGroup(ctx, dup, t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate suffix: %v", err)
	}
	// The failed update rolled back: Reddit keeps its domains.
	if r, _ := s.GetGroup(ctx, groups[0].ID); len(r.Domains) != len(catalogue.Seed()[0].Domains) {
		t.Fatalf("reddit domains after failed update = %d", len(r.Domains))
	}
	if _, err := s.CreateGroup(ctx, domain.Group{Name: "Reddit", Quota: yt.Quota, Detection: yt.Detection}, t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate name: %v", err)
	}
	if err := s.UpdateGroup(ctx, domain.Group{ID: 999, Name: "x", Quota: yt.Quota}, t0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing group: %v", err)
	}
}

func TestPeopleAndDevices(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	alex, err := s.CreatePerson(ctx, "Alex", t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePerson(ctx, "Alex", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate person: %v", err)
	}
	key := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}
	d, err := s.ClaimDevice(ctx, Claim{Key: key, IP: netip.MustParseAddr("10.20.0.20"), Person: alex.ID, Label: "Phone", ClaimedBy: "alex", At: t0})
	if err != nil {
		t.Fatal(err)
	}
	if d.Label != "Phone" || d.PersonID == nil || *d.PersonID != alex.ID || d.ClaimedBy != "alex" || d.LastIP.String() != "10.20.0.20" {
		t.Fatalf("claimed = %+v", d)
	}
	// Claiming again with an empty label keeps the label.
	d, _ = s.ClaimDevice(ctx, Claim{Key: key, IP: netip.MustParseAddr("10.20.0.30"), Person: alex.ID, ClaimedBy: "alex", At: t0.Add(time.Hour)})
	if d.Label != "Phone" || d.LastIP.String() != "10.20.0.30" || !d.LastSeen.Equal(t0.Add(time.Hour)) {
		t.Fatalf("reclaimed = %+v", d)
	}
	owners, _ := s.DeviceOwners(ctx)
	if owners[d.ID] != alex.ID {
		t.Fatalf("owners = %v", owners)
	}
	if err := s.UpdateDevice(ctx, d.ID, "Old phone", nil, t0); err != nil {
		t.Fatal(err)
	}
	d, _ = s.GetDevice(ctx, d.ID)
	if d.PersonID != nil || d.Label != "Old phone" {
		t.Fatalf("updated = %+v", d)
	}
	if err := s.UpdateDevice(ctx, 999, "", nil, t0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing device: %v", err)
	}
	if _, err := s.DeviceByKey(ctx, domain.DeviceKey{Kind: domain.DeviceWireGuard, Ident: "10.1.0.2"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing key: %v", err)
	}
}

// claim assigns a device to a person (created on first use) at at.
func claim(t *testing.T, s *Store, key domain.DeviceKey, at time.Time) domain.Device {
	t.Helper()
	ctx := context.Background()
	people, _ := s.ListPeople(ctx)
	var p domain.Person
	if len(people) > 0 {
		p = people[0]
	} else {
		var err error
		if p, err = s.CreatePerson(ctx, "Owner", at); err != nil {
			t.Fatal(err)
		}
	}
	d, err := s.ClaimDevice(ctx, Claim{Key: key, IP: netip.MustParseAddr("10.20.0.20"), Person: p.ID, At: at})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCommitPollAccumulatesUsage(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	key := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}
	claim(t, s, key, t0)
	m := domain.MinuteOf(t0)
	poll := func(at time.Time, host string, u domain.UsageDelta) {
		t.Helper()
		u.Device, u.Group, u.Minute = key, groups[0].ID, m
		err := s.CommitPoll(ctx, PollCommit{
			Sightings: []domain.DeviceSighting{{Key: key, IP: netip.MustParseAddr("10.20.0.20"), Hostname: host, At: at}},
			Usage:     []domain.UsageDelta{u},
			Status:    domain.CollectorStatus{LastPollAt: at, LastSuccessAt: at, CursorInode: 7, CursorOffset: 100},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	poll(t0, "phone", domain.UsageDelta{Bytes: 100, AmbiguousBytes: 5, AmbiguousAddrs: 2, SharedLookup: true})
	poll(t0.Add(20*time.Second), "", domain.UsageDelta{Bytes: 50, AmbiguousAddrs: 1, MarkerLookup: true})

	rows, err := s.UsageMinutes(ctx, domain.MinuteRange{From: m, To: m + 1})
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	u := rows[0]
	if u.Bytes != 150 || u.AmbiguousBytes != 5 || u.AmbiguousAddrs != 2 || !u.SharedLookup || !u.MarkerLookup {
		t.Fatalf("row = %+v", u)
	}
	d, _ := s.DeviceByKey(ctx, key)
	if d.Hostname != "phone" || !d.LastSeen.Equal(t0.Add(20*time.Second)) {
		t.Fatalf("hostname lost: %+v", d)
	}
	st, _ := s.CollectorStatus(ctx)
	if st.CursorInode != 7 || st.CursorOffset != 100 || !st.LastSuccessAt.Equal(t0.Add(20*time.Second)) {
		t.Fatalf("status = %+v", st)
	}

	// Usage for a device that was not sighted rolls the whole poll back.
	err = s.CommitPoll(ctx, PollCommit{
		Usage:  []domain.UsageDelta{{Device: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:09"}, Group: groups[0].ID, Minute: m}},
		Status: domain.CollectorStatus{CursorInode: 8},
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if st, _ := s.CollectorStatus(ctx); st.CursorInode != 7 {
		t.Fatalf("cursor advanced despite the failure: %+v", st)
	}

	if err := s.RecordPollFailure(ctx, t0.Add(time.Minute), time.Second, "router unreachable"); err != nil {
		t.Fatal(err)
	}
	st, _ = s.CollectorStatus(ctx)
	if st.LastError != "router unreachable" || !st.LastSuccessAt.Equal(t0.Add(20*time.Second)) || st.CursorOffset != 100 {
		t.Fatalf("status after failure = %+v", st)
	}
}

func TestSaveRecomputeReplacesRangeAndPrune(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	key := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}
	alex := domain.Person{ID: *claim(t, s, key, t0).PersonID}
	m := domain.MinuteOf(t0)
	g := groups[0].ID
	var usage []domain.UsageDelta
	for i := 0; i < 3; i++ {
		usage = append(usage, domain.UsageDelta{Device: key, Group: g, Minute: m.Add(i), Bytes: 1})
	}
	err := s.CommitPoll(ctx, PollCommit{
		Sightings: []domain.DeviceSighting{{Key: key, IP: netip.MustParseAddr("10.20.0.20"), At: t0}},
		Usage:     usage,
	})
	if err != nil {
		t.Fatal(err)
	}
	dev, _ := s.DeviceByKey(ctx, key)
	save := func(r domain.MinuteRange, active []domain.Minute, blocks []domain.WouldBeBlock) {
		t.Helper()
		rc := Recomputed{Range: r, Blocks: []BlockRewrite{{Person: alex.ID, Group: g, Starts: r, Blocks: blocks}}}
		for _, a := range active {
			rc.Outcomes = append(rc.Outcomes, domain.UsageMinute{Device: dev.ID, Group: g, Minute: a, Active: true})
			rc.Charged = append(rc.Charged, domain.ChargedMinute{Person: alex.ID, Group: g, Minute: a})
		}
		if err := s.SaveRecompute(ctx, rc); err != nil {
			t.Fatal(err)
		}
	}
	all := domain.MinuteRange{From: m, To: m + 3}
	block := domain.WouldBeBlock{Person: alex.ID, Group: g, Start: m + 1, End: m + 10, UsedMin: 1, LimitMin: 1, Model: domain.QuotaDaily}
	save(all, []domain.Minute{m, m + 1, m + 2}, []domain.WouldBeBlock{block})
	// A second recompute of the tail replaces only that part.
	save(domain.MinuteRange{From: m + 1, To: m + 3}, []domain.Minute{m + 2}, nil)

	charged, _ := s.ChargedMinutes(ctx, all)
	if len(charged) != 2 || charged[0].Minute != m || charged[1].Minute != m+2 {
		t.Fatalf("charged = %+v", charged)
	}
	rows, _ := s.UsageMinutes(ctx, all)
	if !rows[0].Active || rows[1].Active || !rows[2].Active {
		t.Fatalf("outcomes = %+v", rows)
	}
	if b, _ := s.Blocks(ctx, domain.MinuteRange{From: m, To: m + 100}); len(b) != 0 {
		t.Fatalf("block in the replaced range survived: %+v", b)
	}
	save(all, []domain.Minute{m}, []domain.WouldBeBlock{block})
	if b, _ := s.Blocks(ctx, domain.MinuteRange{From: m + 5, To: m + 6}); len(b) != 1 || b[0] != block {
		t.Fatalf("overlapping blocks = %+v", b)
	}

	if err := s.Prune(ctx, m+1, m+20); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.UsageMinutes(ctx, all)
	charged, _ = s.ChargedMinutes(ctx, all)
	b, _ := s.Blocks(ctx, domain.MinuteRange{From: m, To: m + 100})
	if len(rows) != 2 || len(charged) != 0 || len(b) != 0 {
		t.Fatalf("after prune: %d raw, %d charged, %d blocks", len(rows), len(charged), len(b))
	}
}

func TestCommitPollStoresUsageOnlyForAssignedDevices(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	groups := seed(t, s)
	m := domain.MinuteOf(t0)
	owner := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}
	other := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:02"}
	quiet := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:03"}
	claim(t, s, owner, t0)
	commit := func(at time.Time, minute domain.Minute) {
		t.Helper()
		var c PollCommit
		for i, k := range []domain.DeviceKey{owner, other, quiet} {
			c.Sightings = append(c.Sightings, domain.DeviceSighting{Key: k, IP: netip.AddrFrom4([4]byte{10, 20, 0, byte(20 + i)}), Hostname: "h", At: at})
			c.Usage = append(c.Usage, domain.UsageDelta{Device: k, Group: groups[i%2].ID, Minute: minute, Bytes: 900_000})
		}
		if err := s.CommitPoll(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	commit(t0, m-1) // the minute before the owner's claim is not stored either
	commit(t0.Add(time.Minute), m+1)
	q, _ := s.DeviceByKey(ctx, quiet)
	if err := s.SetDeviceIgnored(ctx, q.ID, true); err != nil {
		t.Fatal(err)
	}
	commit(t0.Add(2*time.Minute), m+2)

	rows, _ := s.UsageMinutes(ctx, domain.MinuteRange{From: m - 10, To: m + 10})
	own, _ := s.DeviceByKey(ctx, owner)
	if len(rows) != 2 || rows[0].Device != own.ID || rows[0].Minute != m+1 || rows[1].Minute != m+2 {
		t.Fatalf("usage rows = %+v", rows)
	}
	touched, _ := s.DeviceGroups(ctx)
	o, _ := s.DeviceByKey(ctx, other)
	if len(touched) != 1 || touched[0].Device != o.ID || touched[0].Group != groups[1].ID || !touched[0].LastSeen.Equal((m + 2).Time()) {
		t.Fatalf("touched = %+v", touched)
	}
	if o.LastIP.String() != "10.20.0.21" || !o.LastSeen.Equal(t0.Add(2*time.Minute)) {
		t.Fatalf("unassigned device = %+v", o)
	}
	q, _ = s.DeviceByKey(ctx, quiet)
	if !q.Ignored || q.Hostname != "" || q.LastIP.IsValid() || !q.LastSeen.IsZero() || !q.FirstSeen.IsZero() {
		t.Fatalf("ignored device = %+v", q)
	}
	if err := s.SetDeviceIgnored(ctx, own.ID, true); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("ignore an assigned device: %v", err)
	}

	// Claiming the ignored device starts its usage from the claim.
	claim(t, s, quiet, t0.Add(3*time.Minute))
	commit(t0.Add(3*time.Minute), m+3)
	if q, _ = s.DeviceByKey(ctx, quiet); q.Ignored || !q.FirstSeen.Equal(t0.Add(3*time.Minute)) {
		t.Fatalf("claimed device = %+v", q)
	}
	rows, _ = s.UsageMinutes(ctx, domain.MinuteRange{From: m + 3, To: m + 4})
	if len(rows) != 2 {
		t.Fatalf("rows after claim = %+v", rows)
	}

	// Old summaries are pruned with the raw data.
	if err := s.Prune(ctx, m+4, m-1000); err != nil {
		t.Fatal(err)
	}
	if touched, _ := s.DeviceGroups(ctx); len(touched) != 0 {
		t.Fatalf("touched after prune = %+v", touched)
	}
}

// TestMigrationDeletesUsageOfUnassignedDevices opens a database at schema
// version 1 that holds usage for an assigned and an unassigned device.
func TestMigrationDeletesUsageOfUnassignedDevices(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "focus.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	v1, err := fs.ReadFile(migrations, "migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`,
		string(v1),
		`INSERT INTO schema_migrations VALUES (1, 0)`,
		`INSERT INTO people (id, name, created_at) VALUES (1, 'Alex', 0)`,
		`INSERT INTO groups (id, name, active_bytes_per_min, audio_max_bytes_per_min, exempt_marker_window_min,
			foreground_window_min, gap_bridge_min, quota_model, limit_min, updated_at)
			VALUES (1, 'Reddit', 1, 0, 10, 3, 2, 'daily', 30, 0)`,
		`INSERT INTO devices (id, kind, ident, person_id, first_seen, last_seen) VALUES (1, 'wifi', 'a', 1, 0, 0), (2, 'wifi', 'b', NULL, 0, 0)`,
		`INSERT INTO usage_minutes (device_id, group_id, minute, bytes) VALUES (1, 1, 100, 5), (2, 1, 100, 5), (2, 1, 200, 5)`,
	} {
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
	if len(rows) != 1 || rows[0].Device != 1 {
		t.Fatalf("usage after migration = %+v", rows)
	}
	touched, _ := s.DeviceGroups(ctx)
	if len(touched) != 1 || touched[0].Device != 2 || touched[0].LastSeen.Unix() != 200*60 {
		t.Fatalf("summary after migration = %+v", touched)
	}
	d, _ := s.GetDevice(ctx, 1)
	if !d.AssignedAt.IsZero() || d.Ignored {
		t.Fatalf("assigned device after migration = %+v", d)
	}
}
