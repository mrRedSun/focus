package netdata

import (
	"net/netip"
	"testing"
)

func addr(s string) netip.Addr { return netip.MustParseAddr(s) }

func TestParseNeighbors(t *testing.T) {
	leases := []byte(`1766400000 02:00:00:00:00:01 10.20.0.20 phone 01:02:00:00:00:00:01
1766400000 02:00:00:00:00:02 10.20.0.21 * *
broken line
1766400000 not-a-mac 10.20.0.22 x *
1766400000 02:00:00:00:00:05 fe80::1 v6 *
`)
	arp := []byte(`IP address       HW type     Flags       HW address            Mask     Device
10.20.0.20       0x1         0x2         02:00:00:00:00:99     *        br-lan
10.20.0.23       0x1         0x2         02:00:00:00:00:04     *        br-lan
10.20.0.24       0x1         0x0         00:00:00:00:00:00     *        br-lan
10.20.0.25       0x1         0x2         02:00:00:00:00:0A     *        br-lan
10.20.0.26       0x1
`)
	n, res := ParseNeighbors(leases, arp)
	want := Neighbors{
		addr("10.20.0.20"): {MAC: "02:00:00:00:00:01", Hostname: "phone"}, // lease wins over ARP
		addr("10.20.0.21"): {MAC: "02:00:00:00:00:02"},
		addr("10.20.0.23"): {MAC: "02:00:00:00:00:04"},
		addr("10.20.0.25"): {MAC: "02:00:00:00:00:0a"}, // normalised
	}
	if len(n) != len(want) {
		t.Fatalf("got %d neighbours: %+v", len(n), n)
	}
	for ip, w := range want {
		if n[ip] != w {
			t.Errorf("%s = %+v, want %+v", ip, n[ip], w)
		}
	}
	// broken line, bad MAC, IPv6 lease, all-zero ARP MAC, short ARP row.
	if res.Malformed != 5 {
		t.Errorf("malformed = %d, want 5", res.Malformed)
	}
}

func TestParseNeighborsEmpty(t *testing.T) {
	n, res := ParseNeighbors(nil, nil)
	if len(n) != 0 || res.Malformed != 0 {
		t.Fatalf("got %+v %+v", n, res)
	}
}

func TestNormalizeMAC(t *testing.T) {
	for in, want := range map[string]string{
		"02:00:00:00:00:0A":   "02:00:00:00:00:0a",
		" 02-00-00-00-00-0b ": "02:00:00:00:00:0b",
		"00:00:00:00:00:00":   "",
		"02:00:00:00:00":      "",
		"0200.0000.0001":      "02:00:00:00:00:01",
		"":                    "",
	} {
		got, ok := NormalizeMAC(in)
		if got != want || ok != (want != "") {
			t.Errorf("NormalizeMAC(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}

func TestParseConntrack(t *testing.T) {
	in := []byte(`ipv4     2 tcp      6 431999 ESTABLISHED src=10.20.0.20 dst=198.51.100.10 sport=51000 dport=443 packets=10 bytes=1200 src=198.51.100.10 dst=203.0.113.6 sport=443 dport=51000 packets=20 bytes=250000 [ASSURED] mark=0 zone=0 use=2
ipv4     2 udp      17 160 src=10.1.0.2 dst=198.51.100.54 sport=24133 dport=443 packets=1 bytes=342 src=198.51.100.54 dst=203.0.113.6 sport=443 dport=24133 packets=1 bytes=128 [ASSURED] mark=256 zone=0 use=2
ipv4     2 udp      17 25 src=10.20.0.21 dst=198.51.100.55 sport=5000 dport=443 packets=1 bytes=80 [UNREPLIED] src=198.51.100.55 dst=203.0.113.6 sport=443 dport=5000 packets=0 bytes=0 mark=0 zone=0 use=2
ipv4     2 icmp     1 29 src=10.20.0.20 dst=198.51.100.1 type=8 code=0 id=7 packets=1 bytes=84 src=198.51.100.1 dst=10.20.0.20 type=0 code=0 id=7 packets=1 bytes=84 mark=0 zone=0 use=2
ipv4     2 tcp      6 100 ESTABLISHED src=10.20.0.20 dst=198.51.100.10 sport=1 dport=443 packets=1 bytes=1 src=198.51.100.10 dst=10.20.0.20 sport=443 dport=1 packets=1 mark=0
ipv4     2 tcp      6 100 ESTABLISHED src=10.20.0.20 dst=bogus sport=1 dport=443 bytes=1 src=198.51.100.10 dst=10.20.0.20 sport=443 dport=1 bytes=5
ipv6     10 tcp     6 100 ESTABLISHED src=::1 dst=::1 sport=1 dport=2 bytes=1 src=::1 dst=::1 sport=2 dport=1 bytes=1
garbage
`)
	flows, res := ParseConntrack(in)
	want := []Flow{
		{Key: FlowKey{"tcp", addr("10.20.0.20"), addr("198.51.100.10"), 51000, 443}, SentBytes: 1200, ReplyBytes: 250000},
		{Key: FlowKey{"udp", addr("10.1.0.2"), addr("198.51.100.54"), 24133, 443}, SentBytes: 342, ReplyBytes: 128},
		{Key: FlowKey{"udp", addr("10.20.0.21"), addr("198.51.100.55"), 5000, 443}, SentBytes: 80, ReplyBytes: 0},
	}
	if len(flows) != len(want) {
		t.Fatalf("got %d flows: %+v", len(flows), flows)
	}
	for i := range want {
		if flows[i] != want[i] {
			t.Errorf("flow %d = %+v, want %+v", i, flows[i], want[i])
		}
	}
	// missing reply bytes, bad address, ipv6 family, garbage; icmp is skipped silently.
	if res.Malformed != 4 {
		t.Errorf("malformed = %d, want 4", res.Malformed)
	}
}
