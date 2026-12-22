package router

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestEncodeApply(t *testing.T) {
	dst := netip.MustParseAddr("203.0.113.10")
	got, err := EncodeApply([]Element{
		{MAC: "02:00:00:00:00:02", Dest: dst, TTL: 180 * time.Second},
		{MAC: "02-00-00-00-00-01", Dest: netip.MustParseAddr("198.51.100.7"), TTL: 59999 * time.Millisecond},
		{Tunnel: netip.MustParseAddr("10.99.0.2"), Dest: dst, TTL: MaxTTL},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "focus-apply 1\n" +
		"lan 02:00:00:00:00:01 198.51.100.7 59\n" +
		"lan 02:00:00:00:00:02 203.0.113.10 180\n" +
		"wg 10.99.0.2 203.0.113.10 900\n" +
		"end\n"
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	empty, err := EncodeApply(nil)
	if err != nil || string(empty) != "focus-apply 1\nend\n" {
		t.Fatalf("empty = %q, %v", empty, err)
	}
}

func TestEncodeApplyRefusesWhatTheAgentRefuses(t *testing.T) {
	dst := netip.MustParseAddr("203.0.113.10")
	mac := "02:00:00:00:00:01"
	cases := map[string]Element{
		"private destination":   {MAC: mac, Dest: netip.MustParseAddr("192.168.1.1"), TTL: time.Minute},
		"loopback":              {MAC: mac, Dest: netip.MustParseAddr("127.0.0.1"), TTL: time.Minute},
		"link-local":            {MAC: mac, Dest: netip.MustParseAddr("169.254.0.1"), TTL: time.Minute},
		"multicast":             {MAC: mac, Dest: netip.MustParseAddr("239.1.1.1"), TTL: time.Minute},
		"broadcast":             {MAC: mac, Dest: netip.MustParseAddr("255.255.255.255"), TTL: time.Minute},
		"shared address space":  {MAC: mac, Dest: netip.MustParseAddr("100.64.0.1"), TTL: time.Minute},
		"unspecified":           {MAC: mac, Dest: netip.MustParseAddr("0.0.0.0"), TTL: time.Minute},
		"IPv6":                  {MAC: mac, Dest: netip.MustParseAddr("2001:db8::1"), TTL: time.Minute},
		"missing destination":   {MAC: mac, TTL: time.Minute},
		"multicast MAC":         {MAC: "01:00:5e:00:00:01", Dest: dst, TTL: time.Minute},
		"zero MAC":              {MAC: "00:00:00:00:00:00", Dest: dst, TTL: time.Minute},
		"long MAC":              {MAC: "02:00:00:00:00:00:00:01", Dest: dst, TTL: time.Minute},
		"public tunnel address": {Tunnel: netip.MustParseAddr("203.0.113.5"), Dest: dst, TTL: time.Minute},
		"MAC and tunnel":        {MAC: mac, Tunnel: netip.MustParseAddr("10.99.0.2"), Dest: dst, TTL: time.Minute},
		"no source":             {Dest: dst, TTL: time.Minute},
		"under a second":        {MAC: mac, Dest: dst, TTL: 999 * time.Millisecond},
		"over the maximum":      {MAC: mac, Dest: dst, TTL: MaxTTL + time.Second},
	}
	for name, e := range cases {
		if _, err := EncodeApply([]Element{e}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	dup := Element{MAC: mac, Dest: dst, TTL: time.Minute}
	if _, err := EncodeApply([]Element{dup, dup}); err == nil {
		t.Error("duplicate accepted")
	}
	many := make([]Element, MaxElements+1)
	for i := range many {
		many[i] = Element{Tunnel: netip.AddrFrom4([4]byte{10, 1, byte(i >> 8), byte(i)}), Dest: dst, TTL: time.Minute}
	}
	if _, err := EncodeApply(many); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Errorf("too many elements: %v", err)
	}
	if _, err := EncodeApply(many[:MaxElements]); err != nil {
		t.Errorf("exactly the maximum: %v", err)
	}
}

func TestParseApplyOutput(t *testing.T) {
	res, err := ParseApplyOutput([]byte("@@focus-apply 1\napplied 3 1\n"))
	if err != nil || res != (ApplyResult{LAN: 3, WG: 1}) {
		t.Fatalf("res %+v err %v", res, err)
	}
	for _, bad := range []string{"", "applied 1 1\n", "@@focus-apply 1\napplied x 1\n", "@@focus-apply 1\napplied 1 -1\n", "@@focus-apply 1\napplied 1 1\nextra\n"} {
		if _, err := ParseApplyOutput([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestBlockable(t *testing.T) {
	for addr, want := range map[string]bool{
		"203.0.113.10": true, "151.101.1.140": true, "8.8.8.8": true,
		"10.1.2.3": false, "172.31.0.1": false, "192.168.0.1": false, "100.127.0.1": false,
		"127.0.0.1": false, "169.254.1.1": false, "224.0.0.1": false, "240.0.0.1": false,
		"0.1.2.3": false, "192.0.0.8": false, "198.18.0.1": false, "::1": false,
	} {
		if got := Blockable(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Blockable(%s) = %v, want %v", addr, got, want)
		}
	}
}
