package attribution

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
)

// TestSharedBlockable checks which addresses may be blocked for a group:
// only those the shared table attributes to the group alone, with enough
// strong (not co-hosted) sightings.
func TestSharedBlockable(t *testing.T) {
	ytDownload := &catalogue.Match{Group: 2, Class: domain.ClassCohosted, Suffix: "gvt1.com"}
	type obs struct {
		after time.Duration
		match *catalogue.Match
		cause string
	}
	tests := []struct {
		name     string
		observed []obs
		at       time.Duration
		want     map[domain.GroupID][]netip.Addr
	}{
		{
			name:     "many strong sightings",
			observed: []obs{{0, reddit, ""}, {time.Minute, reddit, ""}, {2 * time.Minute, reddit, ""}},
			at:       time.Hour,
			want:     map[domain.GroupID][]netip.Addr{1: {fastly}},
		},
		{
			name:     "below the minimum strong sightings (one answer)",
			observed: []obs{{0, reddit, ""}, {time.Minute, reddit, ""}},
			at:       time.Hour,
		},
		{
			name:     "known only through a co-hosted name",
			observed: []obs{{0, ytDownload, ""}, {time.Minute, ytDownload, ""}, {2 * time.Minute, ytDownload, ""}, {3 * time.Minute, ytDownload, ""}},
			at:       time.Hour,
		},
		{
			name: "co-hosted sightings do not count towards the minimum",
			observed: []obs{
				{0, youtube, ""}, {time.Minute, ytDownload, ""}, {2 * time.Minute, ytDownload, ""}, {3 * time.Minute, youtube, ""},
			},
			at: time.Hour,
		},
		{
			name: "strong and co-hosted together with enough strong sightings",
			observed: []obs{
				{0, youtube, ""}, {time.Minute, ytDownload, ""}, {2 * time.Minute, youtube, ""}, {3 * time.Minute, youtube, ""},
			},
			at:   time.Hour,
			want: map[domain.GroupID][]netip.Addr{2: {fastly}},
		},
		{
			name: "ambiguous: also answered a name outside the catalogue",
			observed: []obs{
				{0, reddit, ""}, {time.Minute, reddit, ""}, {2 * time.Minute, reddit, ""}, {3 * time.Minute, nil, "example.net"},
			},
			at: time.Hour,
		},
		{
			name: "ambiguous: a shared front-end name",
			observed: []obs{
				{0, youtube, ""}, {time.Minute, youtube, ""}, {2 * time.Minute, youtube, ""}, {3 * time.Minute, ytFront, "youtube.com"},
			},
			at: time.Hour,
		},
		{
			name: "ambiguous: two groups",
			observed: []obs{
				{0, reddit, ""}, {time.Minute, reddit, ""}, {2 * time.Minute, reddit, ""}, {3 * time.Minute, youtube, ""},
			},
			at: time.Hour,
		},
		{
			name:     "older than the retention",
			observed: []obs{{0, reddit, ""}, {time.Minute, reddit, ""}, {2 * time.Minute, reddit, ""}},
			at:       15 * day,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tb := NewShared(sharedSettings())
			for _, o := range tt.observed {
				tb.Observe(t0.Add(o.after), o.match, o.cause, addrs(time.Minute, fastly))
			}
			got := tb.Blockable(t0.Add(tt.at), 3, 10)
			if len(got) != len(tt.want) {
				t.Fatalf("blockable = %v, want %v", got, tt.want)
			}
			for g, want := range tt.want {
				if !slices.Equal(got[g], want) {
					t.Fatalf("group %d = %v, want %v", g, got[g], want)
				}
			}
		})
	}
}

func TestSharedBlockableOrderAndLimit(t *testing.T) {
	tb := NewShared(sharedSettings())
	a, b, c := netip.MustParseAddr("203.0.113.3"), netip.MustParseAddr("203.0.113.1"), netip.MustParseAddr("203.0.113.2")
	for i := range 5 {
		tb.Observe(t0.Add(time.Duration(i)*time.Minute), reddit, "", addrs(time.Minute, a, b, c))
	}
	tb.Observe(t0.Add(time.Hour), reddit, "", addrs(time.Minute, a))
	got := tb.Blockable(t0.Add(2*time.Hour), 3, 2)
	if !slices.Equal(got[1], []netip.Addr{a, b}) {
		t.Fatalf("got %v: most sightings first, then by address, at most 2", got[1])
	}
}

// Strong counts survive a store round trip, so a restart does not make
// co-hosted-only addresses blockable.
func TestSharedStrongCountsAreStored(t *testing.T) {
	ytDownload := &catalogue.Match{Group: 2, Class: domain.ClassCohosted, Suffix: "gvt1.com"}
	src := NewShared(sharedSettings())
	for i := range 3 {
		src.Observe(t0.Add(time.Duration(i)*time.Minute), reddit, "", addrs(time.Minute, fastly))
		src.Observe(t0.Add(time.Duration(i)*time.Minute), ytDownload, "", addrs(time.Minute, video))
	}
	rows := src.Changes().Upserts
	tb := NewShared(sharedSettings())
	tb.Load(rows)
	got := tb.Blockable(t0.Add(time.Hour), 3, 10)
	if len(got) != 1 || !slices.Equal(got[1], []netip.Addr{fastly}) {
		t.Fatalf("after load = %v", got)
	}
}

// A healed co-hosted cause adds a sighting but not a strong one.
func TestHealIntoCohostedIsNotStrong(t *testing.T) {
	with := catalogue.New([]domain.Group{
		{ID: 2, Domains: []domain.DomainRule{
			{Suffix: "googlevideo.com", Class: domain.ClassStrong},
			{Suffix: "gvt1.com", Class: domain.ClassCohosted},
		}},
	})
	tb := NewShared(sharedSettings())
	tb.Observe(t0, youtube, "", addrs(time.Minute, video))
	tb.Observe(t0.Add(time.Minute), youtube, "", addrs(time.Minute, video))
	tb.Observe(t0.Add(2*time.Minute), nil, "gvt1.com", addrs(time.Minute, video))
	tb.Heal(with)
	if got := tb.Blockable(t0.Add(time.Hour), 3, 10); len(got) != 0 {
		t.Fatalf("healed co-hosted sighting counted as strong: %v", got)
	}
	if got := tb.Blockable(t0.Add(time.Hour), 2, 10); !slices.Equal(got[2], []netip.Addr{video}) {
		t.Fatalf("two strong sightings: %v", got)
	}
}
