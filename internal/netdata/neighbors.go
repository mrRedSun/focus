// Package netdata parses the router's DHCP leases, ARP table and conntrack
// lines.
package netdata

import (
	"bufio"
	"bytes"
	"net"
	"net/netip"
	"strings"
)

// Neighbor is what the router knows about a client address.
type Neighbor struct {
	MAC      string
	Hostname string
}

// Neighbors maps a client IPv4 address to its MAC address.
type Neighbors map[netip.Addr]Neighbor

// ParseResult counts lines that could not be used.
type ParseResult struct {
	Malformed int
}

// ParseNeighbors combines dnsmasq leases and /proc/net/arp. A lease wins
// over an ARP row for the same address because it also carries a hostname.
func ParseNeighbors(leases, arp []byte) (Neighbors, ParseResult) {
	n := Neighbors{}
	var res ParseResult
	eachLine(arp, func(i int, f []string) {
		if i == 0 && len(f) > 0 && f[0] == "IP" {
			return // header
		}
		// IP address, HW type, Flags, HW address, Mask, Device
		if len(f) != 6 {
			res.Malformed++
			return
		}
		ip, ipErr := netip.ParseAddr(f[0])
		mac, macOK := normalizeMAC(f[3])
		if ipErr != nil || !ip.Is4() || !macOK {
			res.Malformed++
			return
		}
		if f[2] == "0x0" {
			return // incomplete entry
		}
		n[ip] = Neighbor{MAC: mac}
	})
	eachLine(leases, func(_ int, f []string) {
		// expiry, MAC, IP, hostname or "*", client id or "*"
		if len(f) < 4 {
			res.Malformed++
			return
		}
		ip, ipErr := netip.ParseAddr(f[2])
		mac, macOK := normalizeMAC(f[1])
		if ipErr != nil || !ip.Is4() || !macOK {
			res.Malformed++
			return
		}
		host := f[3]
		if host == "*" {
			host = ""
		}
		n[ip] = Neighbor{MAC: mac, Hostname: host}
	})
	return n, res
}

// normalizeMAC accepts a 48-bit MAC and returns it lower-case with colons.
// The all-zero address (incomplete ARP rows) is rejected.
func normalizeMAC(s string) (string, bool) {
	hw, err := net.ParseMAC(s)
	if err != nil || len(hw) != 6 {
		return "", false
	}
	if bytes.Equal(hw, make(net.HardwareAddr, 6)) {
		return "", false
	}
	return hw.String(), true
}

// NormalizeMAC is exported for callers that accept MACs from users.
func NormalizeMAC(s string) (string, bool) { return normalizeMAC(strings.TrimSpace(s)) }

func eachLine(b []byte, fn func(i int, fields []string)) {
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 4096), 64*1024)
	for i := 0; sc.Scan(); i++ {
		f := strings.Fields(sc.Text())
		if len(f) == 0 {
			continue
		}
		fn(i, f)
	}
}

// InNets reports whether any prefix contains addr.
func InNets(nets []netip.Prefix, addr netip.Addr) bool {
	for _, p := range nets {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}
