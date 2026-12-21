package attribution

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
)

// catalogueWith is Reddit (group 1) with reddit.com and extra strong
// suffixes, and YouTube (group 2) as in the seed's shape.
func catalogueWith(redditExtra ...string) *catalogue.Catalogue {
	r := domain.Group{ID: 1, Name: "Reddit", Domains: []domain.DomainRule{{Suffix: "reddit.com", Class: domain.ClassStrong}}}
	for _, s := range redditExtra {
		r.Domains = append(r.Domains, domain.DomainRule{Suffix: s, Class: domain.ClassStrong})
	}
	y := domain.Group{ID: 2, Name: "YouTube", Domains: []domain.DomainRule{
		{Suffix: "googlevideo.com", Class: domain.ClassStrong},
		{Suffix: "youtube.com", Class: domain.ClassShared},
		{Suffix: "music.youtube.com", Class: domain.ClassExemptMarker},
	}}
	return catalogue.New([]domain.Group{r, y})
}

func TestTrackerHealsACollisionOnceItsCauseIsInTheCatalogue(t *testing.T) {
	tr := New(15*time.Minute, 100)
	// Reddit and webview.devvit.net answer the same address (Fastly).
	tr.Observe(phone, t0, reddit, "", addrs(time.Minute, fastly))
	tr.Observe(phone, t0.Add(time.Second), nil, "devvit.net", addrs(time.Minute, fastly))
	at := t0.Add(time.Minute)
	if r := tr.Lookup(phone, fastly, at); r.Status != Ambiguous {
		t.Fatalf("before = %+v", r)
	}
	if n := tr.Heal(catalogueWith()); n != 0 {
		t.Fatalf("healed %d without a catalogue change", n)
	}
	if n := tr.Heal(catalogueWith("devvit.net")); n != 1 {
		t.Fatalf("healed %d", n)
	}
	if r := tr.Lookup(phone, fastly, at); r.Status != Strong || r.Groups[0] != 1 {
		t.Fatalf("after = %+v", r)
	}
	// The healed sighting keeps its expiry as a Reddit sighting.
	if r := tr.Lookup(phone, fastly, t0.Add(15*time.Minute)); r.Status != Strong {
		t.Fatalf("at the healed sighting's expiry window = %+v", r)
	}
}

func TestTrackerHealIntoAnotherGroupStaysAmbiguous(t *testing.T) {
	tr := New(15*time.Minute, 100)
	tr.Observe(phone, t0, reddit, "", addrs(time.Minute, fastly))
	tr.Observe(phone, t0, nil, "example.net", addrs(time.Minute, fastly))
	cat := catalogue.New([]domain.Group{
		{ID: 1, Domains: []domain.DomainRule{{Suffix: "reddit.com", Class: domain.ClassStrong}}},
		{ID: 3, Domains: []domain.DomainRule{{Suffix: "example.net", Class: domain.ClassStrong}}},
	})
	tr.Heal(cat)
	if r := tr.Lookup(phone, fastly, t0.Add(time.Minute)); r.Status != Ambiguous || !slices.Equal(r.Groups, []domain.GroupID{1, 3}) {
		t.Fatalf("after = %+v", r)
	}
}

func TestTrackerHealKeepsWhatItCannotExplain(t *testing.T) {
	tests := []struct {
		name  string
		match *catalogue.Match
		cause string
		cat   *catalogue.Catalogue
	}{
		{"no recorded cause", nil, "", catalogueWith("devvit.net")},
		{"cause still outside the catalogue", nil, "example.org", catalogueWith("devvit.net")},
		// youtube.com is shared, and music.youtube.com under it an exempt
		// marker: neither is a strong name.
		{"cause is a shared name", ytFront, "youtube.com", catalogueWith()},
		// A strong suffix below the cause does not cover every name under it.
		{"catalogue lists only a name below the cause", nil, "devvit.net", catalogueWith("webview.devvit.net")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := New(15*time.Minute, 100)
			tr.Observe(phone, t0, reddit, "", addrs(time.Minute, fastly))
			tr.Observe(phone, t0, tt.match, tt.cause, addrs(time.Minute, fastly))
			if n := tr.Heal(tt.cat); n != 0 {
				t.Fatalf("healed %d", n)
			}
			if r := tr.Lookup(phone, fastly, t0.Add(time.Minute)); r.Status != Ambiguous {
				t.Fatalf("after = %+v", r)
			}
		})
	}
}

func TestCausesAreBounded(t *testing.T) {
	tr := New(15*time.Minute, 100)
	tb := NewShared(sharedSettings())
	tr.Observe(phone, t0, reddit, "", addrs(time.Minute, fastly))
	tb.Observe(t0, reddit, "", addrs(time.Minute, fastly))
	tb.Observe(t0.Add(time.Minute), reddit, "", addrs(time.Minute, fastly))
	// Six distinct causes, oldest first; the same cause again only moves
	// its time.
	for i := range 6 {
		at := t0.Add(time.Duration(i) * time.Second)
		d := fmt.Sprintf("cause%d.example", i)
		tr.Observe(phone, at, nil, d, addrs(time.Minute, fastly))
		tb.Observe(at, nil, d, addrs(time.Minute, fastly))
	}
	tr.Observe(phone, t0.Add(10*time.Second), nil, "cause5.example", addrs(time.Minute, fastly))
	e := tr.entries[key{client: phone, addr: fastly}]
	if len(e.causes) != MaxCauses || tr.Lookup(phone, fastly, t0.Add(time.Minute)).Status != Ambiguous {
		t.Fatalf("tracker causes = %d", len(e.causes))
	}
	row := tb.Changes().Upserts[0]
	var kept []string
	for _, c := range row.Causes {
		kept = append(kept, c.Domain)
	}
	if !slices.Equal(kept, []string{"cause2.example", "cause3.example", "cause4.example", "cause5.example"}) {
		t.Fatalf("shared causes = %v", kept)
	}
	// The evicted causes still count, without a cause.
	if !row.OtherSeen.Equal(t0.Add(time.Second)) {
		t.Fatalf("other seen = %v", row.OtherSeen)
	}
	// Healing an evicted cause cannot clear the collision.
	if n := tb.Heal(catalogueWith("cause0.example")); n != 0 {
		t.Fatalf("healed %d", n)
	}
	if r := tb.Lookup(fastly, t0.Add(time.Hour)); r.Status != Ambiguous {
		t.Fatalf("lookup = %+v", r)
	}
}

func TestSharedHealMakesTheAddressExclusiveAgain(t *testing.T) {
	tb := NewShared(sharedSettings())
	tb.Observe(t0, reddit, "", addrs(time.Minute, fastly, video))
	tb.Observe(t0.Add(time.Minute), reddit, "", addrs(time.Minute, fastly, video))
	tb.Observe(t0.Add(2*time.Minute), nil, "devvit.net", addrs(time.Minute, fastly, video))
	tb.Observe(t0.Add(3*time.Minute), nil, "example.org", addrs(time.Minute, video))
	at := t0.Add(time.Hour)
	if r := tb.Lookup(fastly, at); r.Status != Ambiguous {
		t.Fatalf("before = %+v", r)
	}
	got := tb.Collisions(at, 10)
	want := []domain.GroupCollision{
		{Group: 1, Domain: "devvit.net", Kind: domain.CollisionOther, Addresses: 2, LastSeen: t0.Add(2 * time.Minute)},
		{Group: 1, Domain: "example.org", Kind: domain.CollisionOther, Addresses: 1, LastSeen: t0.Add(3 * time.Minute)},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("collisions = %+v, want %+v", got, want)
	}
	if got := tb.Collisions(at, 1); !slices.Equal(got, want[:1]) {
		t.Fatalf("top collision = %+v", got)
	}
	tb.Saved()

	if n := tb.Heal(catalogueWith("devvit.net")); n != 2 {
		t.Fatalf("healed %d", n)
	}
	if r := tb.Lookup(fastly, at); r.Status != Strong || r.Groups[0] != 1 {
		t.Fatalf("after = %+v", r)
	}
	// The other address still answered a name outside the catalogue.
	if r := tb.Lookup(video, at); r.Status != Ambiguous {
		t.Fatalf("video after = %+v", r)
	}
	// The healed cause became a Reddit sighting, and both rows are saved.
	c := tb.Changes()
	if len(c.Upserts) != 2 || len(c.Upserts[0].Causes) != 0 || c.Upserts[0].Groups[0].Sightings != 3 {
		t.Fatalf("changes = %+v", c)
	}
	if got := tb.Collisions(at, 10); !slices.Equal(got, want[1:]) {
		t.Fatalf("collisions after = %+v", got)
	}
}

func TestSharedCausesAreStoredOnlyForGroupAddresses(t *testing.T) {
	tb := NewShared(sharedSettings())
	tb.Observe(t0, reddit, "", addrs(time.Minute, fastly))
	tb.Observe(t0.Add(time.Minute), reddit, "", addrs(time.Minute, fastly))
	tb.Observe(t0, nil, "devvit.net", addrs(time.Minute, fastly, video))
	tb.Observe(t0.Add(time.Second), ytFront, "youtube.com", addrs(time.Minute, fastly))
	rows := tb.Changes().Upserts
	fa, vi := rows[0], rows[1]
	if fa.Addr != fastly || !fa.OtherSeen.IsZero() || !fa.SharedSeen.IsZero() || !slices.Equal(fa.Causes, []domain.CollisionCause{
		{Domain: "devvit.net", Kind: domain.CollisionOther, LastSeen: t0},
		{Domain: "youtube.com", Kind: domain.CollisionShared, LastSeen: t0.Add(time.Second)},
	}) {
		t.Fatalf("group address row = %+v", fa)
	}
	// An address outside every group keeps only the time, no name.
	if vi.Addr != video || len(vi.Causes) != 0 || !vi.OtherSeen.Equal(t0) {
		t.Fatalf("other address row = %+v", vi)
	}

	// Loading the rows restores the causes, so a heal still works.
	re := NewShared(sharedSettings())
	re.Load(rows)
	if n := re.Heal(catalogueWith("devvit.net")); n != 1 {
		t.Fatalf("healed %d", n)
	}
	// youtube.com is still a shared name: the address stays ambiguous.
	if r := re.Lookup(fastly, t0.Add(time.Hour)); r.Status != Ambiguous {
		t.Fatalf("after = %+v", r)
	}
}

func TestSharedPruneDropsOldCauses(t *testing.T) {
	tb := NewShared(sharedSettings())
	tb.Observe(t0, reddit, "", addrs(time.Minute, fastly))
	tb.Observe(t0, nil, "devvit.net", addrs(time.Minute, fastly))
	tb.Observe(t0.Add(10*day), reddit, "", addrs(time.Minute, fastly))
	tb.Saved()
	tb.Prune(t0.Add(15 * day))
	c := tb.Changes()
	if len(c.Upserts) != 1 || len(c.Upserts[0].Causes) != 0 {
		t.Fatalf("changes = %+v", c)
	}
	if got := tb.Collisions(t0.Add(15*day), 10); len(got) != 0 {
		t.Fatalf("collisions = %+v", got)
	}
}

func TestTrackerPruneDropsExpiredCauses(t *testing.T) {
	tr := New(15*time.Minute, 100)
	tr.Observe(phone, t0, nil, "devvit.net", addrs(time.Minute, fastly))
	tr.Prune(t0.Add(time.Hour))
	if tr.Len() != 0 {
		t.Fatalf("len = %d", tr.Len())
	}
}
