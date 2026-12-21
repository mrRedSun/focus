package querylog

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

type rr struct {
	name  string
	cname string
	a     string
	txt   string
	ttl   uint32
}

// answer builds a base64 DNS response for question q.
func answer(t *testing.T, q string, records ...rr) string {
	t.Helper()
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{Response: true})
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(b.StartQuestions())
	must(b.Question(dnsmessage.Question{Name: dnsmessage.MustNewName(q + "."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}))
	must(b.StartAnswers())
	for _, r := range records {
		h := dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(r.name + "."), Class: dnsmessage.ClassINET, TTL: r.ttl}
		switch {
		case r.cname != "":
			must(b.CNAMEResource(h, dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName(r.cname + ".")}))
		case r.a != "":
			must(b.AResource(h, dnsmessage.AResource{A: netip.MustParseAddr(r.a).As4()}))
		default:
			must(b.TXTResource(h, dnsmessage.TXTResource{TXT: []string{r.txt}}))
		}
	}
	msg, err := b.Finish()
	must(err)
	return base64.StdEncoding.EncodeToString(msg)
}

func logLine(qh, qt, ip, ans string, extra string) []byte {
	return []byte(fmt.Sprintf(`{"T":"2026-12-21T08:26:03.431888492Z","QH":%q,"QT":%q,"QC":"IN","CP":"","Upstream":"https://dns.example:443/dns-query","Answer":%q,"IP":%q,"Result":{%s},"Elapsed":975072,"Cached":true,"Future":[1,2]}`, qh, qt, ans, ip, extra))
}

func TestParseFollowsCNAMEChain(t *testing.T) {
	ans := answer(t, "www.reddit.com",
		rr{name: "www.reddit.com", cname: "reddit.map.fastly.net", ttl: 104},
		rr{name: "reddit.map.fastly.net", a: "198.51.100.140", ttl: 9},
		rr{name: "reddit.map.fastly.net", a: "198.51.100.141", ttl: 9},
		rr{name: "unrelated.example", a: "198.51.100.99", ttl: 60},
		rr{name: "www.reddit.com", txt: "ignored", ttl: 60},
	)
	e, err := Parse(logLine("WWW.Reddit.com", "A", "10.20.0.20", ans, ""))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 21, 8, 26, 3, 431888492, time.UTC); !e.Time.Equal(want) {
		t.Errorf("time = %v", e.Time)
	}
	if e.Client != netip.MustParseAddr("10.20.0.20") || e.Filtered {
		t.Errorf("client/filtered = %v %v", e.Client, e.Filtered)
	}
	if got := strings.Join(e.Chain, ">"); got != "www.reddit.com>reddit.map.fastly.net" {
		t.Errorf("chain = %s", got)
	}
	want := []Address{
		{IP: netip.MustParseAddr("198.51.100.140"), TTL: 9 * time.Second},
		{IP: netip.MustParseAddr("198.51.100.141"), TTL: 9 * time.Second},
	}
	if len(e.Addresses) != len(want) || e.Addresses[0] != want[0] || e.Addresses[1] != want[1] {
		t.Errorf("addresses = %+v", e.Addresses)
	}
}

func TestParseStopsCNAMELoops(t *testing.T) {
	ans := answer(t, "a.example",
		rr{name: "a.example", cname: "b.example", ttl: 60},
		rr{name: "b.example", cname: "a.example", ttl: 60},
	)
	e, err := Parse(logLine("a.example", "A", "10.20.0.20", ans, ""))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(e.Chain, ">"); got != "a.example>b.example" {
		t.Errorf("chain = %s", got)
	}
}

func TestParseFilteredAndEmptyAnswer(t *testing.T) {
	e, err := Parse(logLine("ads.example", "A", "10.20.0.21", "", `"IsFiltered":true,"Reason":3`))
	if err != nil {
		t.Fatal(err)
	}
	if !e.Filtered || len(e.Addresses) != 0 || e.Chain[0] != "ads.example" {
		t.Errorf("entry = %+v", e)
	}
}

func TestParseRejects(t *testing.T) {
	good := answer(t, "a.example", rr{name: "a.example", a: "198.51.100.1", ttl: 60})
	tests := map[string][]byte{
		"not json":        []byte(`{"T":`),
		"bad time":        []byte(`{"T":"yesterday","QH":"a.example","QT":"A","IP":"10.20.0.20"}`),
		"bad client":      logLine("a.example", "A", "not-an-ip", good, ""),
		"ipv6 client":     logLine("a.example", "A", "fe80::1", good, ""),
		"no question":     logLine("", "A", "10.20.0.20", good, ""),
		"bad base64":      logLine("a.example", "A", "10.20.0.20", "!!!", ""),
		"truncated wire":  logLine("a.example", "A", "10.20.0.20", good[:12], ""),
		"garbage wire":    logLine("a.example", "A", "10.20.0.20", base64.StdEncoding.EncodeToString([]byte("abcdefghijklmnop")), ""),
		"wrong JSON type": []byte(`{"T":5,"QT":"A"}`),
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(in); err == nil || errors.Is(err, ErrSkip) {
				t.Fatalf("err = %v, want a parse error", err)
			}
		})
	}
}

func TestParseSkipsOtherQuestionTypes(t *testing.T) {
	for _, qt := range []string{"AAAA", "HTTPS", "PTR", ""} {
		if _, err := Parse(logLine("a.example", qt, "10.20.0.20", "", "")); !errors.Is(err, ErrSkip) {
			t.Errorf("QT %q: err = %v, want ErrSkip", qt, err)
		}
	}
}
