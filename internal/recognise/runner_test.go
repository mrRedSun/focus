package recognise

import (
	"bytes"
	"context"
	"log/slog"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/enforce"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/mdns"
	"github.com/mrRedSun/focus/internal/presence"
	"github.com/mrRedSun/focus/internal/router"
	"github.com/mrRedSun/focus/internal/service"
	"github.com/mrRedSun/focus/internal/store"
)

type fakeProber struct {
	mu      sync.Mutex
	names   map[netip.Addr]mdns.Identity
	asked   []netip.Addr
	running int
	most    int
	// hold, when set, keeps every probe open until it is closed.
	hold chan struct{}
}

func (f *fakeProber) Probe(ctx context.Context, ip netip.Addr) (mdns.Identity, error) {
	f.mu.Lock()
	f.asked = append(f.asked, ip)
	f.running++
	f.most = max(f.most, f.running)
	id, ok := f.names[ip]
	f.mu.Unlock()
	defer func() { f.mu.Lock(); f.running--; f.mu.Unlock() }()
	if f.hold != nil {
		select {
		case <-f.hold:
		case <-ctx.Done():
			return mdns.Identity{}, ctx.Err()
		}
	}
	if !ok {
		return mdns.Identity{}, mdns.ErrNoAnswer
	}
	return id, nil
}

func (f *fakeProber) takeAsked() []netip.Addr {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.asked
	f.asked = nil
	return out
}

type fakePresence struct {
	mu   sync.Mutex
	snap presence.Snapshot
}

func (f *fakePresence) Presence() presence.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap
}

var zephyr = mdns.Identity{Name: "Zephyr", Model: "ExampleBook1,2"}

type fixture struct {
	t        *testing.T
	s        *store.Store
	now      time.Time
	devices  *service.Devices
	prober   *fakeProber
	presence *fakePresence
	r        *Runner
	kicks    int
	log      bytes.Buffer
	alex     domain.Person
	reddit   domain.Group
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "focus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.SeedGroups(ctx, catalogue.Seed(), t0); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, s: s, now: t0, prober: &fakeProber{names: map[netip.Addr]mdns.Identity{}}, presence: &fakePresence{}}
	groups, _ := s.ListGroups(ctx)
	f.reddit = groups[0]
	f.alex, _ = s.CreatePerson(ctx, "Alex", t0)
	f.devices = service.NewDevices(s, nil, nil, func() time.Time { return f.now })
	f.devices.OnChange(func() { f.kicks++ })
	f.r = NewRunner(s, f.devices, f.prober, f.presence, slog.New(slog.NewTextHandler(&f.log, nil)))
	return f
}

// poll stores that the devices used Reddit in the current minute, and shows
// them as the only ones on the network.
func (f *fixture) poll(used map[domain.DeviceKey]netip.Addr) {
	f.t.Helper()
	c := store.PollCommit{}
	live := map[domain.DeviceKey]presence.Sighting{}
	for key, ip := range used {
		c.Sightings = append(c.Sightings, domain.DeviceSighting{Key: key, IP: ip, At: f.now})
		c.Usage = append(c.Usage, domain.UsageDelta{Device: key, Group: f.reddit.ID, Minute: domain.MinuteOf(f.now), Bytes: 5_000_000})
		live[key] = presence.Sighting{IP: ip, At: f.now, Known: true}
	}
	if err := f.s.CommitPoll(context.Background(), c); err != nil {
		f.t.Fatal(err)
	}
	f.presence.mu.Lock()
	f.presence.snap = presence.Snapshot{At: f.now, Since: t0.Add(-time.Hour), Live: live}
	f.presence.mu.Unlock()
}

func (f *fixture) round() {
	f.t.Helper()
	if err := f.r.Round(context.Background()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) device(key domain.DeviceKey) domain.Device {
	f.t.Helper()
	d, err := f.s.DeviceByKey(context.Background(), key)
	if err != nil {
		f.t.Fatal(err)
	}
	return d
}

func (f *fixture) assign(key domain.DeviceKey, label string) {
	f.t.Helper()
	if _, err := f.devices.Update(context.Background(), f.device(key).ID, label, &f.alex.ID); err != nil {
		f.t.Fatal(err)
	}
}

// laptopComesBack has the assigned laptop learn its name at mac(1), leave,
// and use Reddit from mac(2) twenty minutes later.
func laptopComesBack(t *testing.T) *fixture {
	f := newFixture(t)
	f.prober.names[ipA], f.prober.names[ipB] = zephyr, zephyr
	f.poll(map[domain.DeviceKey]netip.Addr{mac(1): ipA})
	f.assign(mac(1), "Laptop")
	f.round()
	if d := f.device(mac(1)); d.LearnedName != "Zephyr" || d.LearnedModel != "ExampleBook1,2" || d.Recognised != nil {
		t.Fatalf("assigned device = %+v", d)
	}
	f.kicks = 0
	f.now = t0.Add(20 * time.Minute)
	f.poll(map[domain.DeviceKey]netip.Addr{mac(2): ipB})
	return f
}

func TestRecognisesADeviceWithANewAddress(t *testing.T) {
	f := laptopComesBack(t)
	f.round()
	d, old := f.device(mac(2)), f.device(mac(1))
	if d.PersonID == nil || *d.PersonID != f.alex.ID || d.Label != "Laptop" || !d.AssignedAt.Equal(f.now) {
		t.Fatalf("device = %+v", d)
	}
	if d.Recognised == nil || d.Recognised.From != old.ID || !d.Recognised.At.Equal(f.now) {
		t.Fatalf("recognition = %+v", d.Recognised)
	}
	if f.kicks != 1 {
		t.Fatalf("enforcement kicked %d times, want once", f.kicks)
	}
	log := f.log.String()
	if !strings.Contains(log, "level=INFO") || !strings.Contains(log, "device=2 recognised_as=1") ||
		strings.Contains(log, "Zephyr") || strings.Contains(log, "Laptop") {
		t.Fatalf("log = %s", log)
	}
	f.round()
	if f.kicks != 1 {
		t.Fatal("recognised twice")
	}
}

func TestWaitsUntilTheOldAddressIsSilent(t *testing.T) {
	f := laptopComesBack(t)
	both := map[domain.DeviceKey]netip.Addr{mac(1): ipA, mac(2): ipB}
	f.poll(both)
	f.round()
	if d := f.device(mac(2)); d.PersonID != nil || d.LearnedName != "Zephyr" {
		t.Fatalf("assigned next to the live original: %+v", d)
	}
	// Once the old address counts as gone, no new question is needed.
	f.prober.takeAsked()
	f.now = f.now.Add(presence.Window)
	f.poll(map[domain.DeviceKey]netip.Addr{mac(2): ipB})
	f.round()
	if d := f.device(mac(2)); d.PersonID == nil {
		t.Fatalf("not recognised after the old address went silent: %+v", d)
	}
	if asked := f.prober.takeAsked(); len(asked) != 0 {
		t.Fatalf("asked again: %v", asked)
	}
}

// TestAnAnswerIsEvidence: a device that answers but has no connections is
// on the network.
func TestAnAnswerIsEvidence(t *testing.T) {
	f := laptopComesBack(t)
	f.r.answered[mac(1)] = f.now.Add(-presence.Window + time.Minute)
	f.round()
	if d := f.device(mac(2)); d.PersonID != nil {
		t.Fatalf("assigned although the original answered: %+v", d)
	}
}

func TestOwnersDecisionIsNotOverruled(t *testing.T) {
	ctx := context.Background()
	later := func(f *fixture) {
		f.now = f.now.Add(time.Minute)
		f.poll(map[domain.DeviceKey]netip.Addr{mac(2): ipB})
		f.round()
	}
	t.Run("not this device", func(t *testing.T) {
		f := laptopComesBack(t)
		f.round()
		if _, err := f.devices.RejectRecognition(ctx, f.device(mac(2)).ID); err != nil {
			t.Fatal(err)
		}
		later(f)
		if d := f.device(mac(2)); d.PersonID != nil || d.Label != "" || d.AutoAssign != domain.AutoAssignRejected {
			t.Fatalf("device = %+v", d)
		}
		// A person can still assign it, and that is not a recognition.
		f.assign(mac(2), "")
		if d := f.device(mac(2)); d.PersonID == nil || d.Recognised != nil {
			t.Fatalf("assigned by a person = %+v", d)
		}
	})
	t.Run("plain unassign", func(t *testing.T) {
		f := laptopComesBack(t)
		f.round()
		if _, err := f.devices.Update(ctx, f.device(mac(2)).ID, "", nil); err != nil {
			t.Fatal(err)
		}
		later(f)
		if d := f.device(mac(2)); d.PersonID != nil || d.Recognised != nil {
			t.Fatalf("assigned again: %+v", d)
		}
	})
	t.Run("edited between the decision and the assignment", func(t *testing.T) {
		f := laptopComesBack(t)
		f.r.assigner = editFirst{f.devices, func() { // the original loses its owner
			if _, err := f.devices.Update(ctx, f.device(mac(1)).ID, "", nil); err != nil {
				t.Error(err)
			}
		}}
		f.round()
		if d := f.device(mac(2)); d.PersonID != nil {
			t.Fatalf("assigned on an old picture: %+v", d)
		}
	})
}

type editFirst struct {
	Assigner
	edit func()
}

func (e editFirst) Recognise(ctx context.Context, id domain.DeviceID, m store.Match) (domain.DeviceID, bool, error) {
	e.edit()
	return e.Assigner.Recognise(ctx, id, m)
}

func TestIgnoredDevicesAreLeftAlone(t *testing.T) {
	f := laptopComesBack(t)
	if _, err := f.devices.SetIgnored(context.Background(), f.device(mac(2)).ID, true); err != nil {
		t.Fatal(err)
	}
	f.prober.takeAsked()
	f.round()
	if d := f.device(mac(2)); d.PersonID != nil || d.LearnedName != "" || len(f.prober.takeAsked()) != 0 {
		t.Fatalf("ignored device = %+v", d)
	}
}

func TestSilentDevicesAreNormal(t *testing.T) {
	f := newFixture(t)
	f.poll(map[domain.DeviceKey]netip.Addr{mac(1): ipA})
	f.round()
	f.round()
	if asked := f.prober.takeAsked(); len(asked) != 1 || f.log.Len() != 0 {
		t.Fatalf("asked %v, log %q", asked, f.log.String())
	}
}

// TestSlowDevicesOnlyDelayTheRunner: with every probe hanging, at most
// maxProbes run, kicks return at once and shutdown is prompt.
func TestSlowDevicesOnlyDelayTheRunner(t *testing.T) {
	f := newFixture(t)
	f.prober.hold = make(chan struct{})
	used := map[domain.DeviceKey]netip.Addr{}
	for i := range 10 {
		used[mac(i+1)] = netip.AddrFrom4([4]byte{10, 20, 0, byte(30 + i)})
	}
	f.poll(used)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.r.Run(ctx); close(done) }()
	for range 100 {
		f.r.Kick() // never blocks
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.prober.mu.Lock()
		running := f.prober.running
		f.prober.mu.Unlock()
		if running == maxProbes {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d probes running", running)
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("did not stop")
	}
	if f.prober.most > maxProbes {
		t.Fatalf("%d probes at once", f.prober.most)
	}
}

type recordingRouter struct{ elements []router.Element }

func (r *recordingRouter) Apply(_ context.Context, e []router.Element) (router.ApplyResult, error) {
	r.elements = e
	return router.ApplyResult{LAN: len(e)}, nil
}

type oneAddress struct{ group domain.GroupID }

func (a oneAddress) Blockable() (map[domain.GroupID][]netip.Addr, bool) {
	return map[domain.GroupID][]netip.Addr{a.group: {netip.MustParseAddr("151.101.1.140")}}, true
}

// TestBothAddressesShareTheQuota: usage of the old and the new address adds
// up for one person, a minute both used is charged once, and the block
// covers both.
func TestBothAddressesShareTheQuota(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.prober.names[ipA], f.prober.names[ipB] = zephyr, zephyr
	f.reddit.Mode = domain.ModeEnforce
	f.reddit.Quota.LimitMin = 15
	if err := f.s.UpdateGroup(ctx, f.reddit, t0); err != nil {
		t.Fatal(err)
	}
	f.poll(map[domain.DeviceKey]netip.Addr{mac(1): ipA})
	f.assign(mac(1), "Laptop")
	f.round()
	step := func(used map[domain.DeviceKey]netip.Addr) {
		f.now = f.now.Add(time.Minute)
		f.poll(used)
	}
	oldAddr, newAddr := map[domain.DeviceKey]netip.Addr{mac(1): ipA}, map[domain.DeviceKey]netip.Addr{mac(2): ipB}
	for range 10 { // minutes 1 to 10
		step(oldAddr)
	}
	f.now = f.now.Add(29 * time.Minute)
	step(newAddr) // minute 40: used before it was recognised, so not stored
	f.now = f.now.Add(30 * time.Second)
	f.round()
	for range 3 { // minutes 41 to 43 on the new address
		step(newAddr)
	}
	step(map[domain.DeviceKey]netip.Addr{mac(1): ipA, mac(2): ipB}) // both in minute 44

	led := ledger.New(f.s, time.UTC)
	m := domain.MinuteOf(f.now)
	day := domain.MinuteRange{From: m - 120, To: m + 1}
	if err := led.Recompute(ctx, day, m); err != nil {
		t.Fatal(err)
	}
	charged, err := f.s.ChargedMinutes(ctx, day)
	if err != nil {
		t.Fatal(err)
	}
	// 10 on the old address, 3 on the new one, 1 on both.
	if len(charged) != 14 {
		t.Fatalf("%d minutes charged, want 14: %+v", len(charged), charged)
	}
	for _, c := range charged {
		if c.Person != f.alex.ID {
			t.Fatalf("charged %+v", c)
		}
	}

	// Two more minutes on the new address reach the limit.
	step(newAddr)
	step(newAddr)
	m = domain.MinuteOf(f.now)
	if err := led.Recompute(ctx, domain.MinuteRange{From: m - 120, To: m + 1}, m); err != nil {
		t.Fatal(err)
	}
	r := &recordingRouter{}
	runner := enforce.NewRunner(f.s, led, oneAddress{f.reddit.ID}, r, enforce.Settings{Refresh: 3 * time.Minute, Interval: time.Minute},
		slog.New(slog.DiscardHandler), func() time.Time { return f.now })
	if _, err := runner.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	blocked := map[string]bool{}
	for _, e := range r.elements {
		blocked[e.MAC] = true
	}
	if len(r.elements) != 2 || !blocked[mac(1).Ident] || !blocked[mac(2).Ident] {
		t.Fatalf("elements = %+v", r.elements)
	}
}
