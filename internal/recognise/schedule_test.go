package recognise

import (
	"net/netip"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/presence"
)

var (
	ipA = netip.MustParseAddr("10.20.0.21")
	ipB = netip.MustParseAddr("10.20.0.22")
)

func at(ip netip.Addr) presence.Sighting { return presence.Sighting{IP: ip, At: t0, Known: true} }

func TestWhoIsAsked(t *testing.T) {
	assigned := domain.Device{ID: 1, Key: mac(1), PersonID: owner(1)}
	unassigned := domain.Device{ID: 2, Key: mac(2), LastSeen: t0}
	ignored, idle, peer := unassigned, unassigned, assigned
	ignored.Ignored = true
	idle.LastSeen = t0.Add(-time.Hour)
	peer.Key = domain.DeviceKey{Kind: domain.DeviceWireGuard, Ident: "10.1.0.2"}
	for _, tt := range []struct {
		name string
		d    domain.Device
		seen presence.Sighting
		want bool
	}{
		{"assigned, on the network", assigned, at(ipA), true},
		{"assigned, not on the network", assigned, presence.Sighting{}, false},
		{"assigned, gone from the router's tables", assigned, presence.Sighting{IP: ipA, At: t0}, false},
		{"unassigned, using a group", unassigned, at(ipA), true},
		{"unassigned, not using a group", idle, at(ipA), false},
		{"ignored", ignored, at(ipA), false},
		{"WireGuard peer", peer, at(ipA), false},
	} {
		if got := (schedule{}).due(tt.d, tt.seen, t0); got != tt.want {
			t.Errorf("%s: due = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// askTimes lists the minutes within a day at which a device that uses a
// group all the time is asked.
func askTimes(d domain.Device, answers bool, ip func(minute int) netip.Addr) []int {
	s := schedule{}
	var out []int
	for m := range 24 * 60 {
		now := t0.Add(time.Duration(m) * time.Minute)
		d.LastSeen = now
		if s.due(d, at(ip(m)), now) {
			s.record(d, ip(m), now, answers)
			out = append(out, m)
		}
	}
	return out
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestHowOftenADeviceIsAsked(t *testing.T) {
	assigned := domain.Device{ID: 1, Key: mac(1), PersonID: owner(1)}
	unassigned := domain.Device{ID: 2, Key: mac(2)}
	fixed := func(int) netip.Addr { return ipA }
	every4h := []int{0, 240, 480, 720, 960, 1200}
	if got := askTimes(assigned, true, fixed); !equal(got, every4h) {
		t.Errorf("assigned, answers: %v", got)
	}
	if got := askTimes(assigned, false, fixed); !equal(got, every4h) {
		t.Errorf("assigned, silent: %v", got)
	}
	if got := askTimes(unassigned, true, fixed); !equal(got, every4h) {
		t.Errorf("unassigned, answers: %v", got)
	}
	if got := askTimes(unassigned, false, fixed); !equal(got, []int{0, 2, 6, 14, 30, 62, 126, 254, 494, 734, 974, 1214}) {
		t.Errorf("unassigned, silent: %v", got)
	}
	// A new address is a reason to ask at once, but not with every hop.
	moved := func(m int) netip.Addr {
		if m >= 100 {
			return ipB
		}
		return ipA
	}
	if got := askTimes(assigned, true, moved); len(got) < 2 || got[1] != 100 {
		t.Errorf("address change: %v", got)
	}
	hopping := func(m int) netip.Addr {
		if m%2 == 1 {
			return ipB
		}
		return ipA
	}
	if got := askTimes(assigned, true, hopping); len(got) > 24*60/10 {
		t.Errorf("hopping: asked %d times a day", len(got))
	}
}

func TestAskedAgainWhenClaimedOrClockGoesBack(t *testing.T) {
	d := domain.Device{ID: 1, Key: mac(1), LastSeen: t0}
	s := schedule{}
	s.record(d, ipA, t0, false)
	d.PersonID = owner(1)
	if !s.due(d, at(ipA), t0.Add(time.Minute)) {
		t.Error("a silent device is not asked when it gets an owner")
	}
	s.record(d, ipA, t0, true)
	if !s.due(d, at(ipA), t0.Add(-time.Hour)) {
		t.Error("not asked after the clock went back")
	}
}
