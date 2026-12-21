package router

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// part builds one framed query log part.
func part(kind string, inode, size, offset int64, data string) string {
	return fmt.Sprintf("@@querylog %s %d %d %d %d\n%s\n", kind, inode, size, offset, len(data), data)
}

func frame(sections ...string) string {
	return "@@focus-snapshot 1\n" + strings.Join(sections, "") + "@@end\n"
}

const (
	nowLine   = "@@now 1766305563\n"
	leases    = "@@leases\n1766400000 02:00:00:00:00:01 10.20.0.20 phone *\n"
	arp       = "@@arp\nIP address HW type Flags HW address Mask Device\n"
	conntrack = "@@conntrack\nipv4 2 udp 17 160 src=10.20.0.20 dst=198.51.100.1\n"
)

func TestParseFrame(t *testing.T) {
	body := "{\"QH\":\"a\"}\n{\"QH\":\"@@b\"}\npartial"
	in := frame(nowLine, leases, arp, conntrack,
		part("rotated", 7, 100, 90, "0123456789"),
		part("current", 8, int64(len(body)), 0, body))
	s, err := ParseFrame([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if !s.Now.Equal(time.Unix(1766305563, 0)) {
		t.Errorf("now = %v", s.Now)
	}
	if string(s.Leases) != "1766400000 02:00:00:00:00:01 10.20.0.20 phone *\n" {
		t.Errorf("leases = %q", s.Leases)
	}
	if !strings.HasPrefix(string(s.ARP), "IP address") || !strings.HasPrefix(string(s.Conntrack), "ipv4") {
		t.Errorf("arp/conntrack = %q / %q", s.ARP, s.Conntrack)
	}
	if len(s.Querylog) != 2 {
		t.Fatalf("parts = %d", len(s.Querylog))
	}
	rot, cur := s.Querylog[0], s.Querylog[1]
	if !rot.Rotated || rot.Inode != 7 || rot.Size != 100 || rot.Offset != 90 || string(rot.Data) != "0123456789" || rot.End() != 100 {
		t.Errorf("rotated part = %+v", rot)
	}
	// Data that contains marker-like text and no final newline survives,
	// because parts are length-framed.
	if cur.Rotated || cur.Inode != 8 || string(cur.Data) != body {
		t.Errorf("current part = %+v", cur)
	}
}

func TestParseFrameEmptySections(t *testing.T) {
	in := frame(nowLine, "@@leases\n", "@@arp\n", "@@conntrack\n", part("current", 0, 0, 0, ""))
	s, err := ParseFrame([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Leases) != 0 || len(s.Conntrack) != 0 || len(s.Querylog[0].Data) != 0 {
		t.Fatalf("expected empty sections: %+v", s)
	}
}

func TestParseFrameRejectsMalformed(t *testing.T) {
	cur := part("current", 1, 2, 0, "x\n")
	tests := map[string]string{
		"empty":              "",
		"wrong header":       strings.Replace(frame(nowLine, leases, arp, conntrack, cur), "snapshot 1", "snapshot 2", 1),
		"no end":             strings.TrimSuffix(frame(nowLine, leases, arp, conntrack, cur), "@@end\n"),
		"data after end":     frame(nowLine, leases, arp, conntrack, cur) + "junk\n",
		"missing now":        frame(leases, arp, conntrack, cur),
		"missing conntrack":  frame(nowLine, leases, arp, cur),
		"missing querylog":   frame(nowLine, leases, arp, conntrack),
		"bad now":            frame("@@now soon\n", leases, arp, conntrack, cur),
		"negative now":       frame("@@now -5\n", leases, arp, conntrack, cur),
		"duplicate arp":      frame(nowLine, leases, arp, arp, conntrack, cur),
		"unknown section":    frame(nowLine, "@@extra\n", leases, arp, conntrack, cur),
		"text before marker": "@@focus-snapshot 1\nhello\n" + nowLine + "@@end\n",
		"short part":         frame(nowLine, leases, arp, conntrack, "@@querylog current 1 9 0 9\nabc\n"),
		"part without newline": frame(nowLine, leases, arp, conntrack,
			"@@querylog current 1 3 0 3\nabcX"),
		"bad part kind":   frame(nowLine, leases, arp, conntrack, part("older", 1, 2, 0, "x\n")),
		"bad part number": frame(nowLine, leases, arp, conntrack, "@@querylog current 1 x 0 0\n\n"),
		"negative length": frame(nowLine, leases, arp, conntrack, "@@querylog current 1 2 0 -1\n\n"),
		"rotated last":    frame(nowLine, leases, arp, conntrack, part("rotated", 1, 2, 0, "x\n")),
		"two current":     frame(nowLine, leases, arp, conntrack, cur, cur),
		"three parts":     frame(nowLine, leases, arp, conntrack, part("rotated", 1, 2, 0, "x\n"), cur, cur),
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseFrame([]byte(in)); !errors.Is(err, ErrFrame) {
				t.Fatalf("err = %v, want ErrFrame", err)
			}
		})
	}
}
