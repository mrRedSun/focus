package collector

import (
	"net/netip"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/attribution"
	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/flows"
	"github.com/mrRedSun/focus/internal/netdata"
	"github.com/mrRedSun/focus/internal/querylog"
)

// poll is one step: an optional DNS answer seen just before the poll, then
// the flow's reply counter at the poll.
type poll struct {
	minute  int
	dns     string // "", "reddit" (strong) or "other" (outside the catalogue)
	counter uint64
}

// counted is what one poll charged: strong and ambiguous bytes for Reddit.
type counted struct{ strong, ambiguous int64 }

func runPolls(t *testing.T, polls []poll) []counted {
	t.Helper()
	groups := catalogue.Seed()
	for i := range groups {
		groups[i].ID = domain.GroupID(i + 1)
	}
	reddit := &catalogue.Match{Group: 1, Class: domain.ClassStrong, Suffix: "reddit.com"}
	src, dst := netip.MustParseAddr(phoneIP), netip.MustParseAddr(fastly)
	key := netdata.FlowKey{Proto: "udp", Src: src, Dst: dst, SPort: 50000, DPort: 443}
	attr := attribution.New(15*time.Minute, 1000)
	ft := flows.New[attribution.Result](3 * time.Minute)

	out := make([]counted, len(polls))
	for i, pl := range polls {
		at := t0.Add(time.Duration(pl.minute) * time.Minute)
		answer := []querylog.Address{{IP: dst, TTL: 30 * time.Second}}
		switch pl.dns {
		case "reddit":
			attr.Observe(src, at.Add(-time.Second), reddit, "", answer)
		case "other":
			attr.Observe(src, at.Add(-time.Second), nil, "", answer)
		}
		p := newPollState(groups, settings(), nil)
		p.ingestFlows([]netdata.Flow{{Key: key, ReplyBytes: pl.counter}}, at, ft, attr, nil, newPendingFlows(0, 0))
		for b, d := range p.buckets {
			if b.group == 1 {
				out[i].strong += d.bytes
				out[i].ambiguous += d.ambiguousBytes
			}
		}
	}
	return out
}

// minutely returns polls every minute from first to last with the counter
// growing by step per minute, starting at base.
func minutely(first, last int, base, step uint64) []poll {
	var out []poll
	for m := first; m <= last; m++ {
		out = append(out, poll{minute: m, counter: base + uint64(m-first)*step})
	}
	return out
}

func TestFlowClassificationSticksForTheFlowsLifetime(t *testing.T) {
	tests := []struct {
		name  string
		polls func() []poll
		// want maps a poll index to what it should have charged; polls not
		// listed must charge nothing.
		want map[int]counted
	}{
		{
			name: "flow outlives the entry's expiry and keeps counting",
			polls: func() []poll {
				p := minutely(0, 40, 0, 100) // an hour-long stream on one host
				p[0].dns = "reddit"
				return p
			},
			want: func() map[int]counted {
				w := map[int]counted{}
				for i := 1; i <= 40; i++ {
					w[i] = counted{strong: 100} // including minutes 16-40, past the 15 min hold
				}
				return w
			}(),
		},
		{
			name: "a later collision turns the flow ambiguous for good",
			polls: func() []poll {
				p := minutely(0, 25, 0, 100)
				p[0].dns = "reddit"
				p[2].dns = "other"
				return p
			},
			want: func() map[int]counted {
				w := map[int]counted{1: {strong: 100}}
				for i := 2; i <= 25; i++ {
					// still ambiguous after the other sighting expires (minute 17)
					w[i] = counted{ambiguous: 100}
				}
				return w
			}(),
		},
		{
			name: "flow first seen while unknown counts once a new answer attributes it",
			polls: func() []poll {
				p := minutely(0, 4, 0, 100)
				p[2].dns = "reddit"
				return p
			},
			want: map[int]counted{2: {strong: 100}, 3: {strong: 100}, 4: {strong: 100}},
		},
		{
			name: "tuple reuse resets the remembered classification",
			polls: func() []poll {
				p := minutely(0, 20, 0, 100)
				p[0].dns = "reddit"
				// Minute 21: the counter goes backwards, so the 5-tuple now
				// belongs to a new connection that was never attributed.
				return append(p, poll{minute: 21, counter: 50}, poll{minute: 22, counter: 150})
			},
			want: func() map[int]counted {
				w := map[int]counted{}
				for i := 1; i <= 20; i++ {
					w[i] = counted{strong: 100}
				}
				return w
			}(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			polls := tt.polls()
			got := runPolls(t, polls)
			for i := range polls {
				if got[i] != tt.want[i] {
					t.Errorf("poll at minute %d charged %+v, want %+v", polls[i].minute, got[i], tt.want[i])
				}
			}
		})
	}
}
