package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/enforce"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/store"
)

type fakeRunner struct {
	view  enforce.View
	kicks int
}

func (f *fakeRunner) View() enforce.View { return f.view }
func (f *fakeRunner) Kick()              { f.kicks++ }

// blockedReddit sets up a person whose Reddit quota (daily 30 min, reset
// 04:00 Berlin) is used up at t0.
func blockedReddit(t *testing.T) (*store.Store, *ledger.Ledger, domain.Person, domain.Group, domain.Group) {
	t.Helper()
	s := openStore(t)
	ctx := context.Background()
	loc, _ := time.LoadLocation("Europe/Berlin")
	led := ledger.New(s, loc)
	alex, _ := s.CreatePerson(ctx, "Alex", t0)
	if _, err := s.ClaimDevice(ctx, store.Claim{Key: phoneKey, IP: phoneIP, Person: alex.ID, At: t0.Add(-72 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	groups, _ := s.ListGroups(ctx)
	reddit, youtube := groups[0], groups[1]
	m := domain.MinuteOf(t0)
	var usage []domain.UsageDelta
	for i := range 35 {
		usage = append(usage, domain.UsageDelta{Device: phoneKey, Group: reddit.ID, Minute: m - 35 + domain.Minute(i), Bytes: 400_000})
	}
	if err := s.CommitPoll(ctx, store.PollCommit{Sightings: []domain.DeviceSighting{{Key: phoneKey, IP: phoneIP, At: t0}}, Usage: usage}); err != nil {
		t.Fatal(err)
	}
	if err := led.Recompute(ctx, domain.MinuteRange{From: m - 24*60, To: m + 1}, m); err != nil {
		t.Fatal(err)
	}
	return s, led, alex, reddit, youtube
}

func TestUnblockForToday(t *testing.T) {
	s, led, alex, reddit, youtube := blockedReddit(t)
	ctx := context.Background()
	runner := &fakeRunner{}
	e := NewEnforcement(s, led, runner, slog.New(slog.NewTextHandler(io.Discard, nil)), clock)

	if _, err := e.Unblock(ctx, "owner", alex.ID, reddit.ID); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("shadow group: %v", err)
	}
	for _, g := range []domain.Group{reddit, youtube} {
		g.Mode = domain.ModeEnforce
		if err := s.UpdateGroup(ctx, g, t0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.Unblock(ctx, "owner", alex.ID, youtube.ID); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("not blocked: %v", err)
	}
	if _, err := e.Unblock(ctx, "owner", 999, reddit.ID); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown person: %v", err)
	}
	if _, err := e.Unblock(ctx, "owner", alex.ID, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown group: %v", err)
	}
	if runner.kicks != 0 {
		t.Fatalf("kicked %d times for refused unblocks", runner.kicks)
	}

	u, err := e.Unblock(ctx, "owner", alex.ID, reddit.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The next 04:00 in Berlin.
	if want := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC); !u.Until.Equal(want) || u.CreatedBy != "owner" || !u.CreatedAt.Equal(t0) {
		t.Fatalf("unblock = %+v", u)
	}
	if runner.kicks != 1 {
		t.Fatalf("kicks = %d, want an immediate apply", runner.kicks)
	}
	if _, err := e.Unblock(ctx, "owner", alex.ID, reddit.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second unblock: %v", err)
	}
	logged, _ := s.Unblocks(ctx, t0)
	if len(logged) != 1 {
		t.Fatalf("log = %+v", logged)
	}
}

func TestTodayShowsTheRouterState(t *testing.T) {
	s, led, alex, reddit, youtube := blockedReddit(t)
	ctx := context.Background()
	reddit.Mode = domain.ModeEnforce
	if err := s.UpdateGroup(ctx, reddit, t0); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{view: enforce.View{
		Status: domain.EnforcementStatus{State: domain.ApplyOK},
		Blocks: []enforce.BlockView{
			{Block: enforce.Block{Person: alex.ID, Group: reddit.ID, Status: enforce.StatusBlocking}, Router: enforce.RouterApplied},
			// A stale entry for a shadow group is never shown as enforced.
			{Block: enforce.Block{Person: alex.ID, Group: youtube.ID, Status: enforce.StatusBlocking}, Router: enforce.RouterApplied},
		},
	}}
	loc, _ := time.LoadLocation("Europe/Berlin")
	dash := NewDashboard(s, led, loc, clock).WithEnforcement(runner)
	today, err := dash.Today(ctx, alex.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range today.Groups {
		switch g.Group.ID {
		case reddit.ID:
			if g.Enforcement == nil || g.Enforcement.Router != enforce.RouterApplied {
				t.Fatalf("reddit = %+v", g.Enforcement)
			}
		case youtube.ID:
			if g.Enforcement != nil {
				t.Fatalf("shadow group shows enforcement: %+v", g.Enforcement)
			}
		}
	}
}

func TestDeviceAndGroupChangesKick(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	kicks := 0
	kick := func() { kicks++ }
	gs := NewGroups(s, clock)
	gs.OnChange(kick)
	groups, _ := gs.List(ctx)
	g := groups[0]
	g.Mode = domain.ModeEnforce
	if _, err := gs.Update(ctx, g.ID, g); err != nil {
		t.Fatal(err)
	}
	devs := NewDevices(s, fakeResolver{keys: map[netip.Addr]domain.DeviceKey{phoneIP: phoneKey}}, clientNets, clock)
	devs.OnChange(kick)
	alex, _ := s.CreatePerson(ctx, "Alex", t0)
	d, err := devs.Claim(ctx, "owner", phoneIP, alex.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := devs.Update(ctx, d.ID, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := devs.SetIgnored(ctx, d.ID, true); err != nil {
		t.Fatal(err)
	}
	if kicks != 4 {
		t.Fatalf("kicks = %d, want 4", kicks)
	}
	// A refused change does not kick.
	if _, err := gs.Update(ctx, g.ID, domain.Group{}); err == nil || kicks != 4 {
		t.Fatalf("err %v kicks %d", err, kicks)
	}
}
