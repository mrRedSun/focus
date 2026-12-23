package collector

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// TestPresenceFollowsUploads: the phone sends a DNS query to the router
// (a local destination, not counted as usage); a VPN peer, an address the
// router does not know and one outside the client networks are nobody.
func TestPresenceFollowsUploads(t *testing.T) {
	h := newHarness(t)
	if s := h.c.Presence(); !s.At.IsZero() || s.Settled() {
		t.Fatalf("before the first poll: %+v", s)
	}
	sent := func(src string, bytes int) string {
		return fmt.Sprintf("ipv4 2 udp 17 50 src=%s dst=10.20.0.1 sport=5000 dport=53 packets=1 bytes=%d src=10.20.0.1 dst=%s sport=53 dport=5000 packets=1 bytes=90 mark=0 zone=0 use=2\n",
			src, bytes, src)
	}
	all := func(bytes int) []string {
		return []string{sent(phoneIP, bytes), sent(vpnIP, bytes), sent(strayIP, bytes), sent("192.0.2.9", bytes)}
	}
	h.poll(t, snapshot(t0, 0, "", all(60)...))
	if s := h.c.Presence(); len(s.Live) != 0 || !s.At.Equal(t0) {
		t.Fatalf("first poll: %+v", s)
	}
	at := t0.Add(time.Minute)
	h.poll(t, snapshot(at, 0, "", all(120)...))
	s := h.c.Presence()
	phone := s.Live[domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: phoneMAC}]
	if len(s.Live) != 1 || phone.IP != netip.MustParseAddr(phoneIP) || !phone.At.Equal(at) || !phone.Known {
		t.Fatalf("live = %+v", s.Live)
	}
}
