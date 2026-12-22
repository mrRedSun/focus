package enforce

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/quota"
	"github.com/mrRedSun/focus/internal/router"
)

type fakeStore struct {
	mu       sync.Mutex
	groups   []domain.Group
	devices  []domain.Device
	unblocks []domain.Unblock
	grants   []domain.Grant
	status   domain.EnforcementStatus
	enforced []domain.EnforcedBlock
}

func (f *fakeStore) ListGroups(context.Context) ([]domain.Group, error) { return f.groups, nil }
func (f *fakeStore) ListDevices(context.Context) ([]domain.Device, error) {
	return f.devices, nil
}
func (f *fakeStore) Unblocks(_ context.Context, at time.Time) ([]domain.Unblock, error) {
	var out []domain.Unblock
	for _, u := range f.unblocks {
		if u.Until.After(at) {
			out = append(out, u)
		}
	}
	return out, nil
}
func (f *fakeStore) Grants(_ context.Context, at time.Time) ([]domain.Grant, error) {
	var out []domain.Grant
	for _, g := range f.grants {
		if g.Until.After(at) {
			out = append(out, g)
		}
	}
	return out, nil
}
func (f *fakeStore) RecordEnforcedBlocks(_ context.Context, b []domain.EnforcedBlock) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enforced = append(f.enforced, b...)
	return nil
}
func (f *fakeStore) EnforcementStatus(context.Context) (domain.EnforcementStatus, error) {
	return f.status, nil
}
func (f *fakeStore) SaveEnforcementStatus(_ context.Context, st domain.EnforcementStatus) error {
	f.status = st
	return nil
}

type fakeQuotas struct{ states []ledger.State }

func (f *fakeQuotas) States(context.Context, domain.Minute) ([]ledger.State, error) {
	return f.states, nil
}

type fakeAddrs struct {
	m     map[domain.GroupID][]netip.Addr
	ready bool
}

func (f *fakeAddrs) Blockable() (map[domain.GroupID][]netip.Addr, bool) { return f.m, f.ready }

type fakeRouter struct {
	calls [][]router.Element
	err   error
	// lie makes the router confirm one element less than it was given.
	lie bool
}

func (f *fakeRouter) Apply(_ context.Context, e []router.Element) (router.ApplyResult, error) {
	f.calls = append(f.calls, e)
	if f.err != nil {
		return router.ApplyResult{}, f.err
	}
	var res router.ApplyResult
	for _, x := range e {
		if x.LAN() {
			res.LAN++
		} else {
			res.WG++
		}
	}
	if f.lie && res.LAN > 0 {
		res.LAN--
	}
	return res, nil
}

type fixture struct {
	store  *fakeStore
	quotas *fakeQuotas
	addrs  *fakeAddrs
	router *fakeRouter
	now    time.Time
	r      *Runner
}

func newFixture(mode domain.EnforcementMode) *fixture {
	person := domain.PersonID(1)
	f := &fixture{
		store: &fakeStore{
			groups: []domain.Group{{ID: 1, Name: "Reddit", Mode: mode}},
			devices: []domain.Device{
				{ID: 1, PersonID: &person, Key: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}},
				{ID: 2, Key: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:02"}}, // unassigned
				{ID: 3, PersonID: &person, Ignored: true, Key: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:03"}},
			},
		},
		quotas: &fakeQuotas{states: []ledger.State{{Person: 1, Group: 1, State: quota.State{
			Blocked: true, BlockedSince: domain.MinuteOf(t0.Add(-5 * time.Minute)), BlockedUntil: domain.MinuteOf(t0.Add(8 * time.Hour)),
		}}}},
		addrs:  &fakeAddrs{m: map[domain.GroupID][]netip.Addr{1: {addrA, addrB}}, ready: true},
		router: &fakeRouter{},
		now:    t0,
	}
	f.r = NewRunner(f.store, f.quotas, f.addrs, f.router, Settings{Refresh: 3 * time.Minute, Interval: time.Minute},
		slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return f.now })
	return f
}

func (f *fixture) sync(t *testing.T) error {
	t.Helper()
	_, err := f.r.Sync(context.Background())
	return err
}

func TestRunnerShadowNeverCallsTheRouter(t *testing.T) {
	f := newFixture(domain.ModeShadow)
	for range 3 {
		if err := f.sync(t); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(time.Minute)
	}
	if len(f.router.calls) != 0 {
		t.Fatalf("router called %d times", len(f.router.calls))
	}
	if v := f.r.View(); len(v.Blocks) != 0 || v.Status.State != domain.ApplyNever {
		t.Fatalf("view = %+v", v)
	}
}

func TestRunnerWaitsForTheFirstPoll(t *testing.T) {
	f := newFixture(domain.ModeEnforce)
	f.addrs.ready = false
	if err := f.sync(t); err != nil || len(f.router.calls) != 0 || f.r.View().Ready {
		t.Fatalf("err %v calls %d", err, len(f.router.calls))
	}
}

func TestRunnerAppliesRefreshesAndRecords(t *testing.T) {
	f := newFixture(domain.ModeEnforce)
	if err := f.sync(t); err != nil {
		t.Fatal(err)
	}
	if len(f.router.calls) != 1 || len(f.router.calls[0]) != 2 {
		t.Fatalf("calls = %+v", f.router.calls)
	}
	for _, e := range f.router.calls[0] {
		if e.MAC != "02:00:00:00:00:01" || e.TTL != 3*time.Minute {
			t.Fatalf("element %+v: only the assigned, not ignored device, for Refresh", e)
		}
	}
	v := f.r.View()
	if len(v.Blocks) != 1 || v.Blocks[0].Router != RouterApplied || len(v.Blocks[0].Applied) != 2 || !v.Blocks[0].ConfirmedAt.Equal(t0) {
		t.Fatalf("view = %+v", v)
	}
	if v.Status.State != domain.ApplyOK || v.Status.LANElements != 2 || f.store.status.State != domain.ApplyOK {
		t.Fatalf("status = %+v", v.Status)
	}
	if len(f.store.enforced) != 1 || f.store.enforced[0].Start != domain.MinuteOf(t0.Add(-5*time.Minute)) || f.store.enforced[0].Addresses != 2 {
		t.Fatalf("enforced = %+v", f.store.enforced)
	}

	// Each sync re-applies, which refreshes the lifetimes.
	f.now = f.now.Add(time.Minute)
	if err := f.sync(t); err != nil || len(f.router.calls) != 2 {
		t.Fatalf("refresh: err %v calls %d", err, len(f.router.calls))
	}
	// Without confirmation the block stops counting as applied once its
	// elements may have expired on the router.
	f.router.err = errors.New("connect to router: timeout")
	f.now = f.now.Add(time.Minute)
	if err := f.sync(t); err == nil {
		t.Fatal("no error")
	}
	if b := f.r.View().Blocks[0]; b.Router != RouterApplied {
		t.Fatalf("still live after one failure: %+v", b)
	}
	f.now = f.now.Add(3 * time.Minute)
	if err := f.sync(t); err == nil {
		t.Fatal("no error")
	}
	if b := f.r.View().Blocks[0]; b.Router != RouterFailed {
		t.Fatalf("after Refresh = %+v", b)
	}
	if st := f.r.View().Status; st.State != domain.ApplyFailed || !strings.Contains(st.LastError, "timeout") || st.LANElements != 2 {
		t.Fatalf("status = %+v", st)
	}
}

func TestRunnerFailureIsNeverReportedAsApplied(t *testing.T) {
	f := newFixture(domain.ModeEnforce)
	f.router.err = errors.New("agent exited with status 4: nft failed")
	if err := f.sync(t); err == nil {
		t.Fatal("no error")
	}
	b := f.r.View().Blocks[0]
	if b.Router != RouterFailed || len(b.Applied) != 0 || !b.ConfirmedAt.IsZero() {
		t.Fatalf("block = %+v", b)
	}
	if len(f.store.enforced) != 0 {
		t.Fatalf("recorded a block the router did not confirm: %+v", f.store.enforced)
	}

	f2 := newFixture(domain.ModeEnforce)
	f2.router.lie = true
	if err := f2.sync(t); err == nil || !strings.Contains(err.Error(), "expected") {
		t.Fatalf("err = %v", err)
	}
	if b := f2.r.View().Blocks[0]; b.Router != RouterFailed {
		t.Fatalf("miscounted apply shown as %s", b.Router)
	}
}

func TestRunnerWithAnOldAgent(t *testing.T) {
	f := newFixture(domain.ModeEnforce)
	f.router.err = router.ErrUnsupported
	if err := f.sync(t); !errors.Is(err, router.ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	v := f.r.View()
	if v.Status.State != domain.ApplyUnavailable || v.Blocks[0].Router != RouterUnavailable {
		t.Fatalf("view = %+v", v)
	}
}

func TestRunnerClearsOnceAfterTheLastBlock(t *testing.T) {
	f := newFixture(domain.ModeEnforce)
	if err := f.sync(t); err != nil {
		t.Fatal(err)
	}
	// Unblocked from the dashboard.
	f.store.unblocks = []domain.Unblock{{Person: 1, Group: 1, CreatedAt: t0, Until: t0.Add(8 * time.Hour)}}
	next, err := f.r.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(f.router.calls) != 2 || len(f.router.calls[1]) != 0 {
		t.Fatalf("calls = %+v", f.router.calls)
	}
	if b := f.r.View().Blocks[0]; b.Status != StatusExcepted || b.Router != RouterApplied {
		t.Fatalf("block = %+v", b)
	}
	if !next.Equal(t0.Add(8 * time.Hour)) {
		t.Fatalf("next = %v", next)
	}
	// Nothing to hold any more: no further calls.
	for range 3 {
		if err := f.sync(t); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.router.calls) != 2 {
		t.Fatalf("calls = %d", len(f.router.calls))
	}
}

func TestRunnerSwitchingToShadowLiftsTheBlock(t *testing.T) {
	f := newFixture(domain.ModeEnforce)
	if err := f.sync(t); err != nil {
		t.Fatal(err)
	}
	f.store.groups[0].Mode = domain.ModeShadow
	if err := f.sync(t); err != nil {
		t.Fatal(err)
	}
	if len(f.router.calls) != 2 || len(f.router.calls[1]) != 0 {
		t.Fatalf("calls = %+v", f.router.calls)
	}
	if v := f.r.View(); len(v.Blocks) != 0 {
		t.Fatalf("view = %+v", v)
	}
}

func TestRunnerClearsWhatAnEarlierRunLeft(t *testing.T) {
	f := newFixture(domain.ModeShadow)
	f.store.status = domain.EnforcementStatus{State: domain.ApplyOK, LANElements: 3}
	for range 2 {
		if err := f.sync(t); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.router.calls) != 1 || len(f.router.calls[0]) != 0 {
		t.Fatalf("calls = %+v", f.router.calls)
	}
	if f.store.status.LANElements != 0 {
		t.Fatalf("status = %+v", f.store.status)
	}
}

func TestRunnerKickAndRun(t *testing.T) {
	f := newFixture(domain.ModeEnforce)
	f.r.settings.Interval = time.Hour
	f.r.now = time.Now
	f.quotas.states[0].BlockedUntil = domain.MinuteOf(time.Now().Add(2 * time.Hour))
	called := make(chan struct{}, 10)
	wrapped := &signalRouter{fakeRouter: f.router, called: called}
	f.r.router = wrapped
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { f.r.Run(ctx); close(done) }()
	f.r.Kick()
	f.r.Kick() // coalesced, never blocks
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("kick did not sync")
	}
	cancel()
	<-done
}

type signalRouter struct {
	*fakeRouter
	called chan struct{}
}

func (s *signalRouter) Apply(ctx context.Context, e []router.Element) (router.ApplyResult, error) {
	res, err := s.fakeRouter.Apply(ctx, e)
	s.called <- struct{}{}
	return res, err
}

// An earned break lifts the block at once and the plan's next change is its
// end, when the runner blocks again.
func TestRunnerEarnedBreakLiftsAndReturns(t *testing.T) {
	f := newFixture(domain.ModeEnforce)
	if err := f.sync(t); err != nil {
		t.Fatal(err)
	}
	f.store.grants = []domain.Grant{{Person: 1, Group: 1, Start: t0, Until: t0.Add(3 * time.Minute)}}
	next, err := f.r.Sync(context.Background())
	if err != nil || len(f.router.calls) != 2 || len(f.router.calls[1]) != 0 {
		t.Fatalf("err %v calls %+v", err, f.router.calls)
	}
	if !next.Equal(t0.Add(3 * time.Minute)) {
		t.Fatalf("next = %v, want the break's end", next)
	}
	b := f.r.View().Blocks[0]
	if b.Status != StatusExcepted || b.Exception.Kind != ExceptionEarned || b.Router != RouterApplied {
		t.Fatalf("block = %+v", b)
	}
	f.now = t0.Add(3 * time.Minute)
	if err := f.sync(t); err != nil || len(f.router.calls[2]) != 2 {
		t.Fatalf("re-block: err %v calls %+v", err, f.router.calls)
	}
}

// Back-to-back breaks never re-block the router in between.
func TestRunnerBackToBackBreaksStayLifted(t *testing.T) {
	f := newFixture(domain.ModeEnforce)
	f.store.grants = []domain.Grant{
		{Person: 1, Group: 1, Start: t0, Until: t0.Add(3 * time.Minute)},
		{Person: 1, Group: 1, Start: t0.Add(3 * time.Minute), Until: t0.Add(6 * time.Minute)},
	}
	for _, at := range []time.Duration{0, 3 * time.Minute, 3*time.Minute + time.Second, 5 * time.Minute} {
		f.now = t0.Add(at)
		next, err := f.r.Sync(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range f.router.calls {
			if len(c) != 0 {
				t.Fatalf("at +%v apply %d blocked again: %+v", at, i, c)
			}
		}
		if b := f.r.View().Blocks[0]; b.Status != StatusExcepted || !b.Exception.Until.Equal(t0.Add(6*time.Minute)) || !next.Equal(t0.Add(6*time.Minute)) {
			t.Fatalf("at +%v: block %+v next %v", at, b, next)
		}
	}
	f.now = t0.Add(6 * time.Minute)
	if err := f.sync(t); err != nil || len(f.router.calls[len(f.router.calls)-1]) == 0 {
		t.Fatalf("not blocked again after the last break: %v", err)
	}
}
