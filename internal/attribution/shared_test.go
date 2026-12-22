package attribution

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
)

var (
	redditMarker = &catalogue.Match{Group: 1, Class: domain.ClassExemptMarker, Suffix: "marker.reddit.example"}
	day          = 24 * time.Hour
)

func sharedSettings() SharedSettings {
	return SharedSettings{Retention: 14 * day, MinSightings: 2, MaxEntries: 1000}
}

func TestSharedLookup(t *testing.T) {
	type obs struct {
		after time.Duration
		match *catalogue.Match
		ip    netip.Addr
	}
	tests := []struct {
		name       string
		observed   []obs
		ip         netip.Addr
		at         time.Duration
		wantStatus Status
		wantGroups []domain.GroupID
	}{
		{
			name:     "two strong sightings make an address exclusive",
			observed: []obs{{0, reddit, fastly}, {time.Minute, reddit, fastly}},
			ip:       fastly, at: 2 * time.Minute,
			wantStatus: Strong, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "exclusive for the whole retention, unlike the per-client hold",
			observed: []obs{{0, reddit, fastly}, {time.Minute, reddit, fastly}},
			ip:       fastly, at: 13 * day,
			wantStatus: Strong, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "below the minimum sightings it is not used",
			observed: []obs{{0, reddit, fastly}},
			ip:       fastly, at: time.Minute,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "two answers in the same second are one sighting",
			observed: []obs{{0, reddit, fastly}, {500 * time.Millisecond, reddit, fastly}},
			ip:       fastly, at: time.Minute,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "a name outside the catalogue within the retention makes it ambiguous",
			observed: []obs{{0, reddit, fastly}, {time.Minute, reddit, fastly}, {10 * day, nil, fastly}},
			ip:       fastly, at: 11 * day,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "an earlier outside sighting counts too",
			observed: []obs{{0, nil, fastly}, {day, reddit, fastly}, {day + time.Minute, reddit, fastly}},
			ip:       fastly, at: 2 * day,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "an outside sighting older than the retention no longer counts",
			observed: []obs{{0, nil, fastly}, {14 * day, reddit, fastly}, {14*day + time.Minute, reddit, fastly}},
			ip:       fastly, at: 14*day + 2*time.Minute,
			wantStatus: Strong, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "another group's strong name makes it ambiguous for both",
			observed: []obs{{0, reddit, fastly}, {time.Minute, reddit, fastly}, {2 * time.Minute, youtube, fastly}, {3 * time.Minute, youtube, fastly}},
			ip:       fastly, at: time.Hour,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{1, 2},
		},
		{
			name:     "a shared-class name of any group makes it ambiguous",
			observed: []obs{{0, youtube, video}, {time.Minute, youtube, video}, {2 * time.Minute, ytFront, video}},
			ip:       video, at: time.Hour,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{2},
		},
		{
			name:     "another group's shared-class name makes it ambiguous",
			observed: []obs{{0, reddit, fastly}, {time.Minute, reddit, fastly}, {2 * time.Minute, ytFront, fastly}},
			ip:       fastly, at: time.Hour,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "an exempt-marker name counts as another name",
			observed: []obs{{0, reddit, fastly}, {time.Minute, reddit, fastly}, {2 * time.Minute, redditMarker, fastly}},
			ip:       fastly, at: time.Hour,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "shared-class names alone are unknown",
			observed: []obs{{0, ytFront, video}, {time.Minute, ytFront, video}},
			ip:       video, at: time.Hour,
			wantStatus: Unknown,
		},
		{
			name:     "outside names alone are unknown",
			observed: []obs{{0, nil, video}},
			ip:       video, at: time.Hour,
			wantStatus: Unknown,
		},
		{
			name:     "retention expiry makes the address unknown",
			observed: []obs{{0, reddit, fastly}, {time.Minute, reddit, fastly}},
			ip:       fastly, at: 14*day + time.Minute,
			wantStatus: Unknown,
		},
		{
			name:     "a lookup before a later sighting still finds it (backfill)",
			observed: []obs{{time.Minute, reddit, fastly}, {2 * time.Minute, reddit, fastly}},
			ip:       fastly, at: 0,
			wantStatus: Strong, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "never seen",
			observed: []obs{{0, reddit, fastly}, {time.Minute, reddit, fastly}},
			ip:       video, at: time.Minute,
			wantStatus: Unknown,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tb := NewShared(sharedSettings())
			for _, o := range tt.observed {
				tb.Observe(t0.Add(o.after), o.match, "", addrs(time.Minute, o.ip))
			}
			got := tb.Lookup(tt.ip, t0.Add(tt.at))
			if got.Status != tt.wantStatus || !slices.Equal(got.Groups, tt.wantGroups) {
				t.Fatalf("Lookup = %+v, want status %d groups %v", got, tt.wantStatus, tt.wantGroups)
			}
			if got.Status != Unknown && got.Source != SourceShared {
				t.Fatalf("source = %d, want shared", got.Source)
			}
		})
	}
}

func TestSharedRereadDoesNotCountTwice(t *testing.T) {
	tb := NewShared(sharedSettings())
	tb.Observe(t0, reddit, "", addrs(time.Minute, fastly))
	// The same line again (a query-log rewind after a restart).
	tb.Observe(t0, reddit, "", addrs(time.Minute, fastly))
	if r := tb.Lookup(fastly, t0); r.Status != Ambiguous {
		t.Fatalf("one sighting read twice counted as two: %+v", r)
	}
	// An older line arriving late moves first_seen back but adds nothing.
	tb.Observe(t0.Add(-time.Hour), reddit, "", addrs(time.Minute, fastly))
	c := tb.Changes()
	if len(c.Upserts) != 1 || c.Upserts[0].Groups[0].Sightings != 1 || !c.Upserts[0].Groups[0].FirstSeen.Equal(t0.Add(-time.Hour)) {
		t.Fatalf("changes = %+v", c)
	}
}

func TestSharedPruneAndChanges(t *testing.T) {
	tb := NewShared(sharedSettings())
	tb.Observe(t0, reddit, "", addrs(time.Minute, fastly))
	tb.Observe(t0.Add(time.Minute), reddit, "", addrs(time.Minute, fastly))
	tb.Observe(t0.Add(10*day), nil, "", addrs(time.Minute, video))
	tb.Observe(t0.Add(10*day), nil, "", addrs(time.Minute, fastly))

	c := tb.Changes()
	if len(c.Upserts) != 2 || len(c.Deletes) != 0 {
		t.Fatalf("first changes = %+v", c)
	}
	f := c.Upserts[0]
	if f.Addr != fastly || !f.OtherSeen.Equal(t0.Add(10*day)) || len(f.Groups) != 1 ||
		f.Groups[0] != (domain.SharedSighting{Group: 1, FirstSeen: t0, LastSeen: t0.Add(time.Minute), Sightings: 2,
			StrongSightings: 2, StrongLastSeen: t0.Add(time.Minute)}) {
		t.Fatalf("fastly row = %+v", f)
	}
	// Changes repeat until saved, so a failed write is retried.
	if again := tb.Changes(); len(again.Upserts) != 2 {
		t.Fatalf("changes lost before Saved: %+v", again)
	}
	tb.Saved()
	if c := tb.Changes(); len(c.Upserts)+len(c.Deletes) != 0 {
		t.Fatalf("changes after Saved = %+v", c)
	}

	// 14 days after the Reddit sightings they expire; the outside sighting
	// keeps the address in the table (it still matters for 4 more days).
	tb.Prune(t0.Add(14*day + 2*time.Minute))
	if tb.Len() != 2 {
		t.Fatalf("len = %d, want 2", tb.Len())
	}
	c = tb.Changes()
	if len(c.Upserts) != 1 || c.Upserts[0].Addr != fastly || len(c.Upserts[0].Groups) != 0 {
		t.Fatalf("changes after group expiry = %+v", c)
	}
	tb.Saved()
	tb.Prune(t0.Add(24 * day))
	if tb.Len() != 0 {
		t.Fatalf("len after full expiry = %d", tb.Len())
	}
	c = tb.Changes()
	if len(c.Upserts) != 0 || !slices.Equal(c.Deletes, []netip.Addr{fastly, video}) {
		t.Fatalf("deletes = %+v", c)
	}
}

func TestSharedTableIsBounded(t *testing.T) {
	s := sharedSettings()
	s.MaxEntries = 2
	tb := NewShared(s)
	tb.Observe(t0, reddit, "", addrs(time.Minute, fastly, video))
	tb.Observe(t0, nil, "", addrs(time.Minute, netip.MustParseAddr("198.51.100.1")))
	// Known addresses still take sightings when the table is full.
	tb.Observe(t0.Add(time.Minute), reddit, "", addrs(time.Minute, fastly))
	if tb.Len() != 2 || tb.Dropped() != 1 {
		t.Fatalf("len %d dropped %d", tb.Len(), tb.Dropped())
	}
	if r := tb.Lookup(fastly, t0.Add(time.Minute)); r.Status != Strong {
		t.Fatalf("full table lost a sighting: %+v", r)
	}
}

func TestSharedLoadRestoresStateAndTrimsToTheLimit(t *testing.T) {
	src := NewShared(sharedSettings())
	src.Observe(t0, reddit, "", addrs(time.Minute, fastly))
	src.Observe(t0.Add(time.Minute), reddit, "", addrs(time.Minute, fastly))
	src.Observe(t0, nil, "", addrs(time.Minute, video))
	rows := src.Changes().Upserts

	s := sharedSettings()
	s.MaxEntries = 1
	tb := NewShared(s)
	tb.Load(rows)
	if r := tb.Lookup(fastly, t0.Add(time.Hour)); r.Status != Strong || r.Groups[0] != 1 {
		t.Fatalf("loaded lookup = %+v", r)
	}
	if c := tb.Changes(); tb.Len() != 1 || len(c.Upserts) != 0 || !slices.Equal(c.Deletes, []netip.Addr{video}) {
		t.Fatalf("len %d changes %+v", tb.Len(), c)
	}
}

func TestSharedForgetAndSummary(t *testing.T) {
	tb := NewShared(sharedSettings())
	other := netip.MustParseAddr("198.51.100.1")
	for _, after := range []time.Duration{0, time.Minute} {
		tb.Observe(t0.Add(after), reddit, "", addrs(time.Minute, fastly, other))
		tb.Observe(t0.Add(after), youtube, "", addrs(time.Minute, video))
	}
	tb.Observe(t0, nil, "", addrs(time.Minute, other)) // ambiguous for Reddit
	got := tb.Summary(t0.Add(time.Hour))
	want := []domain.SharedGroupCount{{Group: 1, Exclusive: 1, Ambiguous: 1}, {Group: 2, Exclusive: 1}}
	if !slices.Equal(got, want) {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
	tb.Saved()
	tb.Forget(2)
	if r := tb.Lookup(video, t0.Add(time.Hour)); r.Status != Unknown {
		t.Fatalf("forgotten group still found: %+v", r)
	}
	if c := tb.Changes(); !slices.Equal(c.Deletes, []netip.Addr{video}) || len(c.Upserts) != 0 {
		t.Fatalf("changes after forget = %+v", c)
	}
	if got := tb.Summary(t0.Add(time.Hour)); !slices.Equal(got, want[:1]) {
		t.Fatalf("summary after forget = %+v", got)
	}
}
