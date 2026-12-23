package netdata

import (
	"net/netip"
	"strconv"
	"strings"
)

// FlowKey identifies a connection by its original-direction 5-tuple.
type FlowKey struct {
	Proto string
	Src   netip.Addr
	Dst   netip.Addr
	SPort uint16
	DPort uint16
}

// Flow is one conntrack entry with its byte counters.
type Flow struct {
	Key FlowKey
	// SentBytes is the original-direction byte count. Only the LAN device
	// makes it grow.
	SentBytes uint64
	// ReplyBytes is the reply-direction byte count: bytes downloaded by
	// the LAN device.
	ReplyBytes uint64
}

// ParseConntrack parses /proc/net/nf_conntrack lines (nf_conntrack_acct on).
// Only TCP and UDP flows are returned; other protocols are skipped without
// counting as malformed.
func ParseConntrack(b []byte) ([]Flow, ParseResult) {
	var flows []Flow
	var res ParseResult
	eachLine(b, func(_ int, f []string) {
		flow, ok, err := parseConntrackLine(f)
		switch {
		case err:
			res.Malformed++
		case ok:
			flows = append(flows, flow)
		}
	})
	return flows, res
}

// parseConntrackLine returns ok=false for lines that are valid but not
// TCP/UDP, and err=true for lines that cannot be read.
func parseConntrackLine(f []string) (flow Flow, ok bool, err bool) {
	// ipv4 2 tcp 6 <timeout> [STATE] key=value ...
	if len(f) < 6 || f[0] != "ipv4" {
		return flow, false, true
	}
	proto := f[2]
	if proto != "tcp" && proto != "udp" {
		return flow, false, false
	}
	var orig, reply tuple
	cur := &orig
	for _, tok := range f[5:] {
		k, v, found := strings.Cut(tok, "=")
		if !found {
			continue
		}
		if k == "src" && orig.has("src") {
			cur = &reply
		}
		cur.set(k, v)
	}
	src, e1 := netip.ParseAddr(orig.get("src"))
	dst, e2 := netip.ParseAddr(orig.get("dst"))
	sport, e3 := strconv.ParseUint(orig.get("sport"), 10, 16)
	dport, e4 := strconv.ParseUint(orig.get("dport"), 10, 16)
	bytes, e5 := strconv.ParseUint(reply.get("bytes"), 10, 64)
	sent, e6 := strconv.ParseUint(orig.get("bytes"), 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil || !src.Is4() || !dst.Is4() {
		return flow, false, true
	}
	flow = Flow{
		Key:        FlowKey{Proto: proto, Src: src, Dst: dst, SPort: uint16(sport), DPort: uint16(dport)},
		SentBytes:  sent,
		ReplyBytes: bytes,
	}
	return flow, true, false
}

// tuple holds one direction's fields.
type tuple map[string]string

func (t *tuple) set(k, v string) {
	if *t == nil {
		*t = tuple{}
	}
	if _, dup := (*t)[k]; !dup {
		(*t)[k] = v
	}
}

func (t tuple) has(k string) bool { _, ok := t[k]; return ok }

func (t tuple) get(k string) string { return t[k] }
