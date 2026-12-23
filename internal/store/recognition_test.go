package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

func wifi(ident string) domain.DeviceKey {
	return domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: ident}
}

// TestMigrationToRecognition opens a populated schema-9 database: every row
// survives, and only unassigned devices nobody touched may be recognised.
func TestMigrationToRecognition(t *testing.T) {
	ctx := context.Background()
	path := schemaAt(t, 9, schema5Groups,
		`INSERT INTO people (id, name, created_at) VALUES (1, 'Sam', 0)`,
		`INSERT INTO devices (id, kind, ident, label, hostname, person_id, last_ip, first_seen, last_seen, claimed_by, ignored, assigned_at) VALUES
			(1, 'wifi', '02:00:00:00:00:01', 'Laptop', 'host', 1, '10.20.0.21', 100, 500, 'sam', 0, 100),
			(2, 'wifi', '02:00:00:00:00:02', '', 'tablet', NULL, '10.20.0.22', 100, 400, '', 0, 0),
			(3, 'wifi', '02:00:00:00:00:03', '', '', NULL, '10.20.0.23', 100, 300, 'sam', 0, 0),
			(4, 'wifi', '02:00:00:00:00:04', 'TV', '', NULL, '10.20.0.24', 100, 200, '', 0, 0),
			(5, 'wifi', '02:00:00:00:00:05', '', '', NULL, '', 0, 0, '', 1, 0)`,
		`INSERT INTO usage_minutes (device_id, group_id, minute, bytes) VALUES (1, 1, 100, 5000)`,
		`INSERT INTO device_groups VALUES (2, 1, 400)`,
	)
	for range 2 { // the second open must not change anything again
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		devices, err := s.ListDevices(ctx)
		if err != nil || len(devices) != 5 {
			t.Fatalf("devices = %+v, %v", devices, err)
		}
		want := map[domain.DeviceID]domain.AutoAssign{
			1: domain.AutoAssignAllowed, 2: domain.AutoAssignAllowed, // assigned; never touched
			3: domain.AutoAssignNever, 4: domain.AutoAssignNever, // claimed, or labelled, and left unassigned
			5: domain.AutoAssignAllowed, // ignored
		}
		for _, d := range devices {
			if d.AutoAssign != want[d.ID] || d.LearnedName != "" || d.LearnedModel != "" || d.Recognised != nil {
				t.Fatalf("device %d = %+v, want %s", d.ID, d, want[d.ID])
			}
		}
		d := devices[0]
		if d.ID != 1 || d.Label != "Laptop" || d.Hostname != "host" || *d.PersonID != 1 || d.LastIP.String() != "10.20.0.21" ||
			d.ClaimedBy != "sam" || d.AssignedAt.Unix() != 100 || d.LastSeen.Unix() != 500 || !devices[4].Ignored {
			t.Fatalf("devices = %+v", devices)
		}
		usage, _ := s.UsageMinutes(ctx, domain.MinuteRange{From: 0, To: 200})
		touched, _ := s.DeviceGroups(ctx)
		if len(usage) != 1 || usage[0].Bytes != 5000 || len(touched) != 1 {
			t.Fatalf("usage = %+v, touched = %+v", usage, touched)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// recognised returns a store where device b was recognised as device a.
func recognised(t *testing.T) (s *Store, a, b domain.Device) {
	t.Helper()
	ctx := context.Background()
	s, _ = openTest(t)
	groups := seed(t, s)
	a = claim(t, s, wifi("02:00:00:00:00:01"), t0)
	if err := s.UpdateDevice(ctx, a.ID, "Laptop", a.PersonID, t0); err != nil {
		t.Fatal(err)
	}
	key := wifi("02:00:00:00:00:02")
	err := s.CommitPoll(ctx, PollCommit{
		Sightings: []domain.DeviceSighting{{Key: key, IP: a.LastIP, At: t0}},
		Usage:     []domain.UsageDelta{{Device: key, Group: groups[0].ID, Minute: domain.MinuteOf(t0), Bytes: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	b, _ = s.DeviceByKey(ctx, key)
	if err := s.LearnDevice(ctx, b.ID, "Zephyr", "ExampleBook1,2"); err != nil {
		t.Fatal(err)
	}
	from, ok, err := s.RecogniseDevice(ctx, b.ID, t0.Add(time.Hour), func(all []domain.Device) (domain.DeviceID, bool) {
		if len(all) != 2 {
			t.Errorf("match saw %d devices", len(all))
		}
		return a.ID, true
	})
	if err != nil || !ok || from != a.ID {
		t.Fatalf("recognise = %d %v %v", from, ok, err)
	}
	a, _ = s.GetDevice(ctx, a.ID)
	b, _ = s.GetDevice(ctx, b.ID)
	return s, a, b
}

func TestRecogniseDevice(t *testing.T) {
	ctx := context.Background()
	s, a, b := recognised(t)
	if *b.PersonID != *a.PersonID || b.Label != "Laptop" || b.LearnedName != "Zephyr" || !b.AssignedAt.Equal(t0.Add(time.Hour)) ||
		b.Recognised == nil || *b.Recognised != (domain.Recognition{From: a.ID, At: t0.Add(time.Hour)}) {
		t.Fatalf("recognised = %+v", b)
	}
	if touched, _ := s.DeviceGroups(ctx); len(touched) != 0 {
		t.Fatalf("group sightings of an assigned device: %+v", touched)
	}
	// A matched device without an owner, or a device that has one, changes
	// nothing.
	third := claim(t, s, wifi("02:00:00:00:00:03"), t0)
	for name, c := range map[string][2]domain.DeviceID{"already assigned": {b.ID, a.ID}, "no such source": {third.ID, 99}} {
		_, ok, err := s.RecogniseDevice(ctx, c[0], t0, func([]domain.Device) (domain.DeviceID, bool) { return c[1], true })
		if ok || !errors.Is(err, domain.ErrConflict) {
			t.Errorf("%s: %v %v", name, ok, err)
		}
	}
	if d, _ := s.GetDevice(ctx, b.ID); !d.AssignedAt.Equal(b.AssignedAt) {
		t.Fatalf("a refused recognition changed the device: %+v", d)
	}
	if _, ok, err := s.RecogniseDevice(ctx, third.ID, t0, func([]domain.Device) (domain.DeviceID, bool) { return 0, false }); ok || err != nil {
		t.Fatalf("no match = %v %v", ok, err)
	}
}

func TestRejectRecognition(t *testing.T) {
	ctx := context.Background()
	s, a, b := recognised(t)
	groups, _ := s.ListGroups(ctx)
	m := domain.MinuteOf(t0.Add(2 * time.Hour))
	err := s.CommitPoll(ctx, PollCommit{
		Sightings: []domain.DeviceSighting{{Key: b.Key, IP: b.LastIP, At: m.Time()}},
		Usage:     []domain.UsageDelta{{Device: b.Key, Group: groups[0].ID, Minute: m, Bytes: 9}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RejectRecognition(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	d, _ := s.GetDevice(ctx, b.ID)
	if d.PersonID != nil || d.Label != "" || d.Recognised != nil || !d.AssignedAt.IsZero() || d.AutoAssign != domain.AutoAssignRejected || d.LearnedName != "Zephyr" {
		t.Fatalf("rejected = %+v", d)
	}
	if usage, _ := s.UsageMinutes(ctx, domain.MinuteRange{From: m - 200, To: m + 1}); len(usage) != 0 {
		t.Fatalf("usage kept: %+v", usage)
	}
	if err := s.RejectRecognition(ctx, b.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second rejection: %v", err)
	}
	if err := s.RejectRecognition(ctx, a.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("rejecting a claimed device: %v", err)
	}
	if err := s.RejectRecognition(ctx, 99); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing device: %v", err)
	}

	// Ignoring erases the learned name but not the owner's word.
	if err := s.SetDeviceIgnored(ctx, b.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.LearnDevice(ctx, b.ID, "Zephyr", ""); err != nil { // an answer that comes late
		t.Fatal(err)
	}
	if d, _ := s.GetDevice(ctx, b.ID); d.LearnedName != "" || d.LearnedModel != "" || d.AutoAssign != domain.AutoAssignRejected {
		t.Fatalf("ignored = %+v", d)
	}
	// Assigning it by hand works, but it is still never automatic.
	if err := s.UpdateDevice(ctx, b.ID, "Other", a.PersonID, t0); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.GetDevice(ctx, b.ID); d.PersonID == nil || d.Recognised != nil || d.AutoAssign != domain.AutoAssignNever {
		t.Fatalf("assigned by hand = %+v", d)
	}
}

func TestEditsOfARecognisedDevice(t *testing.T) {
	ctx := context.Background()
	t.Run("a new label keeps the recognition, and a rejection keeps the label", func(t *testing.T) {
		s, a, b := recognised(t)
		if err := s.UpdateDevice(ctx, b.ID, "Mine", a.PersonID, t0); err != nil {
			t.Fatal(err)
		}
		if d, _ := s.GetDevice(ctx, b.ID); d.Recognised == nil {
			t.Fatalf("device = %+v", d)
		}
		if err := s.RejectRecognition(ctx, b.ID); err != nil {
			t.Fatal(err)
		}
		if d, _ := s.GetDevice(ctx, b.ID); d.Label != "Mine" {
			t.Fatalf("device = %+v", d)
		}
	})
	t.Run("another owner replaces it", func(t *testing.T) {
		s, _, b := recognised(t)
		kim, _ := s.CreatePerson(ctx, "Kim", t0)
		if err := s.UpdateDevice(ctx, b.ID, "", &kim.ID, t0); err != nil {
			t.Fatal(err)
		}
		if d, _ := s.GetDevice(ctx, b.ID); d.Recognised != nil || *d.PersonID != kim.ID {
			t.Fatalf("device = %+v", d)
		}
	})
	t.Run("a claim confirms it", func(t *testing.T) {
		s, _, b := recognised(t)
		if d := claim(t, s, b.Key, t0); d.Recognised != nil || d.PersonID == nil {
			t.Fatalf("device = %+v", d)
		}
	})
	t.Run("unassigning rules it out", func(t *testing.T) {
		s, _, b := recognised(t)
		if err := s.UpdateDevice(ctx, b.ID, "", nil, t0); err != nil {
			t.Fatal(err)
		}
		if d, _ := s.GetDevice(ctx, b.ID); d.Recognised != nil || d.AutoAssign != domain.AutoAssignNever {
			t.Fatalf("device = %+v", d)
		}
	})
}
