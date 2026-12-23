package mdns

import (
	"net/netip"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/net/dns/dnsmessage"
)

var testIP = netip.MustParseAddr("192.0.2.20")

const testOwner = "20.2.0.192.in-addr.arpa."

func name(s string) dnsmessage.Name { return dnsmessage.MustNewName(s) }

func ptr(owner, target string) dnsmessage.Resource {
	return dnsmessage.Resource{
		Header: dnsmessage.ResourceHeader{Name: name(owner), Class: dnsmessage.ClassINET | topBit, TTL: 120},
		Body:   &dnsmessage.PTRResource{PTR: name(target)},
	}
}

func txt(owner string, values ...string) dnsmessage.Resource {
	return dnsmessage.Resource{
		Header: dnsmessage.ResourceHeader{Name: name(owner), Class: dnsmessage.ClassINET, TTL: 120},
		Body:   &dnsmessage.TXTResource{TXT: values},
	}
}

// reply is a valid answer; edit changes it before it is packed.
func reply(t testing.TB, edit func(*dnsmessage.Message)) []byte {
	t.Helper()
	m := dnsmessage.Message{
		Header:      dnsmessage.Header{ID: 7, Response: true, Authoritative: true},
		Questions:   []dnsmessage.Question{{Name: name(testOwner), Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET}},
		Answers:     []dnsmessage.Resource{ptr(testOwner, "Zephyr-Laptop.local.")},
		Additionals: []dnsmessage.Resource{txt("Zephyr-Laptop._device-info._tcp.local.", "model=ExampleBook1,2")},
	}
	if edit != nil {
		edit(&m)
	}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestQueryAsksForAUnicastReply(t *testing.T) {
	b, err := buildQuery(7, testIP)
	if err != nil {
		t.Fatal(err)
	}
	var m dnsmessage.Message
	if err := m.Unpack(b); err != nil {
		t.Fatal(err)
	}
	q := m.Questions[0]
	if m.ID != 7 || m.Response || len(m.Questions) != 1 || q.Name.String() != testOwner || q.Type != dnsmessage.TypePTR || q.Class != dnsmessage.ClassINET|topBit {
		t.Fatalf("query = %+v", m)
	}
}

func TestParseReply(t *testing.T) {
	full := Identity{Name: "Zephyr-Laptop", Model: "ExampleBook1,2"}
	nameOnly := Identity{Name: "Zephyr-Laptop"}
	tests := []struct {
		name string
		edit func(*dnsmessage.Message)
		want Identity // zero: refused
	}{
		{"name and model", nil, full},
		{"no model", func(m *dnsmessage.Message) { m.Additionals = nil }, nameOnly},
		{"no question repeated, no ID", func(m *dnsmessage.Message) { m.ID, m.Questions = 0, nil }, full},
		{"names compare without case", func(m *dnsmessage.Message) { m.Answers[0].Header.Name = name("20.2.0.192.IN-ADDR.ARPA.") }, full},
		{"other records are skipped", func(m *dnsmessage.Message) {
			m.Answers = append([]dnsmessage.Resource{ptr("21.2.0.192.in-addr.arpa.", "other.local.")}, m.Answers...)
			m.Additionals = append([]dnsmessage.Resource{txt("other._device-info._tcp.local.", "model=Wrong")}, m.Additionals...)
		}, full},
		{"unicode name", func(m *dnsmessage.Message) {
			m.Answers[0].Body = &dnsmessage.PTRResource{PTR: name("Zoës-Laptop.local.")}
		}, Identity{Name: "Zoës-Laptop"}},
		{"unusable model keeps the name", func(m *dnsmessage.Message) {
			m.Additionals[0].Body = &dnsmessage.TXTResource{TXT: []string{"model=a\nb"}}
		}, nameOnly},
		{"long model keeps the name", func(m *dnsmessage.Message) {
			m.Additionals[0].Body = &dnsmessage.TXTResource{TXT: []string{"model=" + strings.Repeat("x", maxModel+1)}}
		}, nameOnly},

		{"a query, not a response", func(m *dnsmessage.Message) { m.Response = false }, Identity{}},
		{"another ID", func(m *dnsmessage.Message) { m.ID = 8 }, Identity{}},
		{"an error", func(m *dnsmessage.Message) { m.RCode = dnsmessage.RCodeNameError }, Identity{}},
		{"another question", func(m *dnsmessage.Message) { m.Questions[0].Name = name("21.2.0.192.in-addr.arpa.") }, Identity{}},
		{"another address's name", func(m *dnsmessage.Message) { m.Answers[0].Header.Name = name("21.2.0.192.in-addr.arpa.") }, Identity{}},
		{"no answer", func(m *dnsmessage.Message) { m.Answers = nil }, Identity{}},
		{"two names", func(m *dnsmessage.Message) { m.Answers = append(m.Answers, ptr(testOwner, "other.local.")) }, Identity{}},
		{"too many records", func(m *dnsmessage.Message) {
			for range maxRecords {
				m.Answers = append(m.Answers, m.Answers[0])
			}
		}, Identity{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseReply(reply(t, tt.edit), 7, testIP)
			if got != tt.want || (err == nil) != (tt.want != Identity{}) {
				t.Fatalf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestHostName(t *testing.T) {
	for in, want := range map[string]string{
		"Zephyr.local.":                     "Zephyr",
		"zephyr.LOCAL.":                     "zephyr",
		strings.Repeat("a", 63) + ".local.": strings.Repeat("a", 63),
		strings.Repeat("a", 64) + ".local.": "",
		".local.":                           "",
		"local.":                            "",
		"zephyr.example.":                   "",
		"a.b.local.":                        "",
		"bad\x00name.local.":                "",
		"bad\x1b[31m.local.":                "",
		"bad\nname.local.":                  "",
		"right\u202eleft.local.":            "",
		"zero\u200bwidth.local.":            "",
		"\xff\xfe.local.":                   "",
		" padded.local.":                    "",
	} {
		if got, ok := hostName(in); got != want || ok != (want != "") {
			t.Errorf("hostName(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}

// pointerLoop is a reply whose answer name is a compression pointer to
// itself.
func pointerLoop() []byte {
	b := []byte{0, 7, 0x84, 0, 0, 0, 0, 1, 0, 0, 0, 0}
	b = append(b, 0xC0, 12)                                // points at itself
	b = append(b, 0, 12, 0, 1, 0, 0, 0, 1, 0, 2, 0xC0, 12) // PTR IN ttl rdlen, target
	return b
}

func TestParseReplyRefusesBrokenPackets(t *testing.T) {
	valid := reply(t, nil)
	for name, b := range map[string][]byte{
		"empty": nil, "header only": valid[:12], "pointer loop": pointerLoop(),
		"too long": append(append([]byte{}, valid...), make([]byte, maxPacket)...),
	} {
		if got, err := parseReply(b, 7, testIP); err == nil {
			t.Errorf("%s: accepted %+v", name, got)
		}
	}
	for n := range valid { // truncated anywhere: never a panic
		_, _ = parseReply(valid[:n], 7, testIP)
	}
}

func FuzzParseReply(f *testing.F) {
	f.Add(reply(f, nil))
	f.Add(reply(f, func(m *dnsmessage.Message) { m.ID, m.Questions = 0, nil }))
	f.Add(pointerLoop())
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := parseReply(b, 7, testIP)
		if err != nil {
			if got != (Identity{}) {
				t.Fatalf("an error with %+v", got)
			}
			return
		}
		if again, ok := hostName(got.Name + ".local."); !ok || again != got.Name || !utf8.ValidString(got.Name) {
			t.Fatalf("accepted name %q", got.Name)
		}
		if len(got.Model) > maxModel || strings.ContainsFunc(got.Model, func(r rune) bool { return r <= ' ' || r > '~' }) {
			t.Fatalf("accepted model %q", got.Model)
		}
	})
}
