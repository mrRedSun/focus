package presence

import (
	"net/netip"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/netdata"
)

var (
	t0     = time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	laptop = domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}
	phone  = domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:02"}
	ipA    = netip.MustParseAddr("192.0.2.10")
	ipB    = netip.MustParseAddr("192.0.2.11")
	ipC    = netip.MustParseAddr("192.0.2.12")
)

type table map[netip.Addr]domain.DeviceKey

func (m table) identify(ip netip.Addr) (domain.DeviceKey, bool) {
	k, ok := m[ip]
	return k, ok
}

func flow(src netip.Addr, port uint16, sent, reply uint64) netdata.Flow {
	return netdata.Flow{
		Key:       netdata.FlowKey{Proto: "tcp", Src: src, Dst: netip.MustParseAddr("198.51.100.10"), SPort: port, DPort: 443},
		SentBytes: sent, ReplyBytes: reply,
	}
}

func minute(n int) time.Time { return t0.Add(time.Duration(n) * time.Minute) }

func TestOnlySentBytesAreEvidence(t *testing.T) {
	tr := New(3 * time.Minute)
	net := table{ipA: laptop, ipB: phone}
	if s := tr.Update(t0, []netdata.Flow{flow(ipA, 1, 100, 100), flow(ipB, 1, 100, 100)}, net.identify); len(s.Live) != 0 {
		t.Fatalf("the first poll has nothing to compare with: %+v", s.Live)
	}
	// The laptop sends; the phone left, but a server still sends to it.
	s := tr.Update(minute(1), []netdata.Flow{flow(ipA, 1, 150, 100), flow(ipB, 1, 100, 900)}, net.identify)
	if got := s.Live[laptop]; len(s.Live) != 1 || got != (Sighting{IP: ipA, At: minute(1), Known: true}) {
		t.Fatalf("live = %+v", s.Live)
	}
	// A new connection and a reused tuple both are packets of the device.
	s = tr.Update(minute(2), []netdata.Flow{flow(ipA, 1, 20, 0), flow(ipB, 2, 60, 0)}, net.identify)
	if s.Live[laptop].At != minute(2) || s.Live[phone].At != minute(2) {
		t.Fatalf("live = %+v", s.Live)
	}
}

func TestSilenceForAWindowMeansGone(t *testing.T) {
	tr := New(3 * time.Minute)
	net := table{ipA: laptop} // the lease stays all along
	tr.Update(t0, nil, net.identify)
	stale := []netdata.Flow{flow(ipA, 1, 100, 100)}
	for m := 1; m <= 11; m++ {
		s := tr.Update(minute(m), stale, net.identify)
		_, live := s.Live[laptop]
		if want := m <= 10; live != want {
			t.Fatalf("minute %d: live = %v, want %v", m, live, want)
		}
		if want := m >= 10; s.Settled() != want {
			t.Fatalf("minute %d: settled = %v, want %v", m, s.Settled(), want)
		}
	}
}

func TestAGapStartsTheObservationAgain(t *testing.T) {
	tr := New(3 * time.Minute)
	net := table{ipA: laptop}
	for m := range 13 {
		tr.Update(minute(m), nil, net.identify)
	}
	if s := tr.Update(minute(15), nil, net.identify); !s.Settled() {
		t.Fatal("two missed polls broke the observation")
	}
	if s := tr.Update(minute(19), nil, net.identify); s.Settled() || s.Since != minute(19) {
		t.Fatalf("a long gap was ignored: %+v", s)
	}
	if s := tr.Update(minute(18), nil, net.identify); s.Settled() || s.Since != minute(18) {
		t.Fatalf("a clock that went back was ignored: %+v", s)
	}
	if (Snapshot{}).Settled() {
		t.Fatal("settled before any poll")
	}
}

func TestAddressOfADevice(t *testing.T) {
	tr := New(3 * time.Minute)
	net := table{ipA: laptop, ipC: laptop}
	n := uint64(0)
	both := func() []netdata.Flow { n += 10; return []netdata.Flow{flow(ipC, 1, n, 0), flow(ipA, 1, n, 0)} }
	tr.Update(t0, both(), net.identify)
	first := tr.Update(minute(1), both(), net.identify).Live[laptop].IP
	for m := 2; m < 30; m++ {
		if got := tr.Update(minute(m), both(), net.identify).Live[laptop].IP; got != first {
			t.Fatalf("minute %d: address went from %s to %s", m, first, got)
		}
	}
	// The router forgot the address, or gave it to another device.
	if s := tr.Update(minute(30), nil, table{ipA: phone, ipC: phone}.identify); s.Live[laptop].Known {
		t.Fatalf("still known: %+v", s.Live)
	}
	// Unknown senders are nobody.
	if s := tr.Update(minute(31), []netdata.Flow{flow(ipB, 1, 5, 0)}, net.identify); len(s.Live) != 1 {
		t.Fatalf("live = %+v", s.Live)
	}
}

func TestSnapshotsDoNotChange(t *testing.T) {
	tr := New(3 * time.Minute)
	net := table{ipA: laptop}
	tr.Update(t0, nil, net.identify)
	s := tr.Update(minute(1), []netdata.Flow{flow(ipA, 1, 10, 0)}, net.identify)
	tr.Update(minute(2), []netdata.Flow{flow(ipA, 1, 20, 0)}, net.identify)
	if s.Live[laptop].At != minute(1) {
		t.Fatalf("snapshot changed: %+v", s.Live)
	}
}
