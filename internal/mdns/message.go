// Package mdns asks a device on the network for the name it announces, with
// one unicast multicast-DNS query (RFC 6762) to the device itself. It never
// multicasts and needs no privileges.
package mdns

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	// maxPacket bounds a reply; anything longer is dropped unread.
	maxPacket = 4096
	// maxRecords bounds the records looked at in one reply.
	maxRecords = 64
	// maxName is the longest DNS label, so the longest announced name.
	maxName = 63
	// maxModel bounds the model identifier ("MacBookPro18,3").
	maxModel = 64
	// topBit marks a question that wants a unicast reply (QU) and a record
	// that replaces cached ones; the class is in the other bits.
	topBit = 1 << 15

	deviceInfo = "._device-info._tcp.local."
)

// Identity is what a device says about itself.
type Identity struct {
	// Name is the host name without ".local".
	Name string
	// Model is the hardware model; empty when the device does not tell.
	Model string
}

var errBadReply = errors.New("mdns: not a usable reply")

// reverseName is the PTR name of an IPv4 address.
func reverseName(ip netip.Addr) string {
	b := ip.As4()
	var s strings.Builder
	for i := len(b) - 1; i >= 0; i-- {
		s.WriteString(strconv.Itoa(int(b[i])))
		s.WriteByte('.')
	}
	return s.String() + "in-addr.arpa."
}

// buildQuery asks for the name of ip and for a unicast reply.
func buildQuery(id uint16, ip netip.Addr) ([]byte, error) {
	name, err := dnsmessage.NewName(reverseName(ip))
	if err != nil {
		return nil, err
	}
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id},
		Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET | topBit}},
	}
	return m.Pack()
}

// parseReply reads a reply to the query (id, ip). The packet is untrusted:
// it must be a successful response to this very question, and name exactly
// one valid host under .local. dnsmessage bounds names and the number of
// compression pointers it follows, so a pointer loop is an error.
func parseReply(packet []byte, id uint16, ip netip.Addr) (Identity, error) {
	if len(packet) > maxPacket {
		return Identity{}, errBadReply
	}
	var p dnsmessage.Parser
	h, err := p.Start(packet)
	// A responder that treats the reply as ordinary mDNS sends ID 0.
	if err != nil || !h.Response || h.RCode != dnsmessage.RCodeSuccess || (h.ID != id && h.ID != 0) {
		return Identity{}, errBadReply
	}
	owner := reverseName(ip)
	if err := checkQuestions(&p, owner); err != nil {
		return Identity{}, err
	}
	name, err := hostAnswer(&p, owner)
	if err != nil {
		return Identity{}, err
	}
	// The model is a bonus: whatever is wrong after the answers does not
	// cost the name.
	return Identity{Name: name, Model: deviceModel(&p, name)}, nil
}

// checkQuestions accepts a reply that repeats our question or none.
func checkQuestions(p *dnsmessage.Parser, owner string) error {
	for range maxRecords {
		q, err := p.Question()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			return nil
		}
		if err != nil || q.Type != dnsmessage.TypePTR || q.Class&^topBit != dnsmessage.ClassINET ||
			!strings.EqualFold(q.Name.String(), owner) {
			return errBadReply
		}
	}
	return errBadReply
}

// hostAnswer returns the one host name the PTR answers for owner give; two
// different names are no answer.
func hostAnswer(p *dnsmessage.Parser, owner string) (string, error) {
	var name string
	for range maxRecords {
		h, err := p.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			if name == "" {
				return "", errBadReply
			}
			return name, nil
		}
		if err != nil {
			return "", errBadReply
		}
		if h.Type != dnsmessage.TypePTR || h.Class&^topBit != dnsmessage.ClassINET || !strings.EqualFold(h.Name.String(), owner) {
			if err := p.SkipAnswer(); err != nil {
				return "", errBadReply
			}
			continue
		}
		ptr, err := p.PTRResource()
		if err != nil {
			return "", errBadReply
		}
		host, ok := hostName(ptr.PTR.String())
		if !ok || (name != "" && !strings.EqualFold(name, host)) {
			return "", errBadReply
		}
		name = host
	}
	return "", errBadReply
}

// hostName returns the single label of "<label>.local." when it is safe to
// store and show: valid UTF-8 without control, format or other invisible
// characters.
func hostName(fqdn string) (string, bool) {
	const suffix = ".local."
	if len(fqdn) <= len(suffix) || !strings.EqualFold(fqdn[len(fqdn)-len(suffix):], suffix) {
		return "", false
	}
	label := fqdn[:len(fqdn)-len(suffix)]
	if len(label) > maxName || strings.Contains(label, ".") || !utf8.ValidString(label) || strings.TrimSpace(label) != label {
		return "", false
	}
	for _, r := range label {
		if !unicode.IsPrint(r) {
			return "", false
		}
	}
	return label, true
}

// deviceModel finds "model=" in the TXT record <name>._device-info._tcp.local
// of the additional section; empty when there is none.
func deviceModel(p *dnsmessage.Parser, name string) string {
	if p.SkipAllAuthorities() != nil {
		return ""
	}
	for range maxRecords {
		h, err := p.AdditionalHeader()
		if err != nil {
			return ""
		}
		if h.Type != dnsmessage.TypeTXT || h.Class&^topBit != dnsmessage.ClassINET || !strings.EqualFold(h.Name.String(), name+deviceInfo) {
			if p.SkipAdditional() != nil {
				return ""
			}
			continue
		}
		txt, err := p.TXTResource()
		if err != nil {
			return ""
		}
		return modelOf(txt.TXT)
	}
	return ""
}

func modelOf(txt []string) string {
	for _, kv := range txt {
		k, v, _ := strings.Cut(kv, "=")
		if !strings.EqualFold(k, "model") {
			continue
		}
		if v == "" || len(v) > maxModel || strings.ContainsFunc(v, func(r rune) bool { return r <= ' ' || r > '~' }) {
			return ""
		}
		return v
	}
	return ""
}
