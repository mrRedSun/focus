// Package querylog parses AdGuard Home query log lines and the DNS answers
// they carry.
package querylog

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// maxChain bounds CNAME chain following.
const maxChain = 10

// Address is an A record from an answer.
type Address struct {
	IP  netip.Addr
	TTL time.Duration
}

// Entry is one parsed query log line.
type Entry struct {
	Time   time.Time
	Client netip.Addr
	// Chain is the question name followed by each CNAME target, lower-case
	// without the trailing dot.
	Chain []string
	// Addresses are the A records for names in Chain.
	Addresses []Address
	// Filtered is true when AdGuard blocked the query.
	Filtered bool
}

// line mirrors the fields used; unknown fields are ignored.
type line struct {
	T      string `json:"T"`
	QH     string `json:"QH"`
	QT     string `json:"QT"`
	IP     string `json:"IP"`
	Answer string `json:"Answer"`
	Result struct {
		IsFiltered bool `json:"IsFiltered"`
	} `json:"Result"`
}

// ErrSkip marks lines that are valid but irrelevant (not an A question).
var ErrSkip = errors.New("not an A query")

// Parse parses one JSON line. It returns ErrSkip for non-A questions and a
// descriptive error for malformed lines.
func Parse(b []byte) (Entry, error) {
	var l line
	var e Entry
	if err := json.Unmarshal(b, &l); err != nil {
		return e, fmt.Errorf("query log line: %w", err)
	}
	if l.QT != "A" {
		return e, ErrSkip
	}
	t, err := time.Parse(time.RFC3339Nano, l.T)
	if err != nil {
		return e, fmt.Errorf("query log time %q: %w", l.T, err)
	}
	client, err := netip.ParseAddr(l.IP)
	if err != nil || !client.Is4() {
		return e, fmt.Errorf("query log client %q is not an IPv4 address", l.IP)
	}
	q := normalize(l.QH)
	if q == "" {
		return e, fmt.Errorf("query log line has no question")
	}
	e = Entry{Time: t.UTC(), Client: client, Chain: []string{q}, Filtered: l.Result.IsFiltered}
	if l.Answer == "" {
		return e, nil
	}
	wire, err := base64.StdEncoding.DecodeString(l.Answer)
	if err != nil {
		return e, fmt.Errorf("query log answer: %w", err)
	}
	if err := e.decodeAnswer(wire); err != nil {
		return e, fmt.Errorf("query log answer: %w", err)
	}
	return e, nil
}

type record struct {
	name   string
	cname  string
	a      netip.Addr
	ttl    time.Duration
	isAddr bool
}

func (e *Entry) decodeAnswer(wire []byte) error {
	var p dnsmessage.Parser
	if _, err := p.Start(wire); err != nil {
		return err
	}
	if err := p.SkipAllQuestions(); err != nil {
		return err
	}
	var records []record
	for {
		h, err := p.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			break
		}
		if err != nil {
			return err
		}
		r := record{name: normalize(h.Name.String()), ttl: time.Duration(h.TTL) * time.Second}
		switch h.Type {
		case dnsmessage.TypeCNAME:
			body, err := p.CNAMEResource()
			if err != nil {
				return err
			}
			r.cname = normalize(body.CNAME.String())
		case dnsmessage.TypeA:
			body, err := p.AResource()
			if err != nil {
				return err
			}
			r.a, r.isAddr = netip.AddrFrom4(body.A), true
		default:
			if err := p.SkipAnswer(); err != nil {
				return err
			}
			continue
		}
		records = append(records, r)
	}
	e.followChain(records)
	return nil
}

// followChain extends Chain along CNAME records and keeps the A records of
// names on the chain.
func (e *Entry) followChain(records []record) {
	for len(e.Chain) < maxChain {
		last, next := e.Chain[len(e.Chain)-1], ""
		for _, r := range records {
			if r.cname != "" && r.name == last {
				next = r.cname
				break
			}
		}
		if next == "" || contains(e.Chain, next) {
			break
		}
		e.Chain = append(e.Chain, next)
	}
	for _, r := range records {
		if r.isAddr && contains(e.Chain, r.name) {
			e.Addresses = append(e.Addresses, Address{IP: r.a, TTL: r.ttl})
		}
	}
}

func normalize(name string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
