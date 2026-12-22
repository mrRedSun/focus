package router

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Limits of "focus-agent apply"; the agent enforces the same.
const (
	MaxElements = 4096
	MaxTTL      = 900 * time.Second
)

// ErrUnsupported is returned by Apply when the installed agent has no apply
// command (an agent from before enforcement).
var ErrUnsupported = errors.New("the router agent does not support apply (install the current focus-agent)")

// Element is one blocked (device, destination) pair. A LAN device is
// matched by MAC, a WireGuard peer by its tunnel address.
type Element struct {
	// MAC is set for LAN devices (lower-case, colon separated).
	MAC string
	// Tunnel is set for WireGuard peers.
	Tunnel netip.Addr
	Dest   netip.Addr
	// TTL is how long the router keeps the element; it is sent in whole
	// seconds (rounded down) and must be 1 s to MaxTTL.
	TTL time.Duration
}

// LAN reports whether the element matches by MAC.
func (e Element) LAN() bool { return e.MAC != "" }

// ApplyResult is what the router confirmed.
type ApplyResult struct {
	LAN int
	WG  int
}

// Enforcer applies the complete desired block state on the router.
type Enforcer interface {
	Apply(ctx context.Context, elements []Element) (ApplyResult, error)
}

// Blockable reports whether a destination may be blocked: a public unicast
// IPv4 address (the agent also refuses the router's own addresses).
func Blockable(a netip.Addr) bool {
	if !a.Is4() {
		return false
	}
	b := a.As4()
	switch {
	case a.IsPrivate(), a.IsLoopback(), a.IsLinkLocalUnicast(), a.IsMulticast(), a.IsUnspecified():
		return false
	case b[0] == 0, b[0] >= 224:
		return false
	case b[0] == 100 && b[1] >= 64 && b[1] <= 127: // shared address space
		return false
	case b[0] == 192 && b[1] == 0 && b[2] == 0: // IETF protocol assignments
		return false
	case b[0] == 198 && (b[1] == 18 || b[1] == 19): // benchmarking
		return false
	}
	return true
}

// tunnelSource reports whether a is an acceptable WireGuard tunnel address
// (private, as the agent requires).
func tunnelSource(a netip.Addr) bool {
	if !a.Is4() {
		return false
	}
	b := a.As4()
	return a.IsPrivate() || (b[0] == 100 && b[1] >= 64 && b[1] <= 127)
}

// NormalizeMAC returns a unicast, non-zero MAC in the agent's lower-case
// form.
func NormalizeMAC(s string) (string, error) {
	hw, err := net.ParseMAC(s)
	if err != nil || len(hw) != 6 {
		return "", fmt.Errorf("not a MAC address: %q", s)
	}
	if hw[0]&1 == 1 {
		return "", fmt.Errorf("multicast MAC %s", hw)
	}
	if bytes.Equal(hw, make(net.HardwareAddr, 6)) {
		return "", errors.New("zero MAC")
	}
	return strings.ToLower(hw.String()), nil
}

// EncodeApply renders the agent's apply input. It checks every element by
// the agent's rules, so an input the agent would refuse is never sent, and
// orders elements so equal states encode equally.
func EncodeApply(elements []Element) ([]byte, error) {
	if len(elements) > MaxElements {
		return nil, fmt.Errorf("%d elements, at most %d", len(elements), MaxElements)
	}
	lines := make([]string, 0, len(elements))
	seen := make(map[string]bool, len(elements))
	for _, e := range elements {
		var kind, src string
		switch {
		case e.MAC != "" && !e.Tunnel.IsValid():
			mac, err := NormalizeMAC(e.MAC)
			if err != nil {
				return nil, err
			}
			kind, src = "lan", mac
		case e.MAC == "" && tunnelSource(e.Tunnel):
			kind, src = "wg", e.Tunnel.String()
		default:
			return nil, fmt.Errorf("element needs a MAC or a private tunnel address: %+v", e)
		}
		if !Blockable(e.Dest) {
			return nil, fmt.Errorf("destination %s may not be blocked", e.Dest)
		}
		secs := int64(e.TTL / time.Second)
		if secs < 1 || e.TTL > MaxTTL {
			return nil, fmt.Errorf("ttl %s outside 1s to %s", e.TTL, MaxTTL)
		}
		key := kind + " " + src + " " + e.Dest.String()
		if seen[key] {
			return nil, fmt.Errorf("duplicate element %s", key)
		}
		seen[key] = true
		lines = append(lines, key+" "+strconv.FormatInt(secs, 10))
	}
	slices.Sort(lines)
	var b bytes.Buffer
	b.WriteString("focus-apply 1\n")
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	b.WriteString("end\n")
	return b.Bytes(), nil
}

// ParseApplyOutput reads the agent's confirmation.
func ParseApplyOutput(out []byte) (ApplyResult, error) {
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != 2 || lines[0] != "@@focus-apply 1" {
		return ApplyResult{}, fmt.Errorf("unexpected apply output %q", truncate(out, 200))
	}
	f := strings.Fields(lines[1])
	if len(f) != 3 || f[0] != "applied" {
		return ApplyResult{}, fmt.Errorf("unexpected apply output %q", truncate(out, 200))
	}
	lan, err1 := strconv.Atoi(f[1])
	wg, err2 := strconv.Atoi(f[2])
	if err1 != nil || err2 != nil || lan < 0 || wg < 0 {
		return ApplyResult{}, fmt.Errorf("unexpected apply output %q", truncate(out, 200))
	}
	return ApplyResult{LAN: lan, WG: wg}, nil
}

func truncate(b []byte, n int) string {
	if len(b) > n {
		return string(b[:n]) + "…"
	}
	return string(b)
}
