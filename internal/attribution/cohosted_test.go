package attribution

import (
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
)

// ytDownload is a co-hosted YouTube name: Google's download CDN answers from
// the same cache servers as googlevideo.com.
var ytDownload = &catalogue.Match{Group: 2, Class: domain.ClassCohosted, Suffix: "gvt1.com"}

func TestTrackerCohostedLookup(t *testing.T) {
	at := t0.Add(time.Minute)
	tests := []struct {
		name   string
		obs    func(tr *Tracker)
		status Status
		groups []domain.GroupID
	}{
		{"a co-hosted name alone excludes the flow", func(tr *Tracker) {
			tr.Observe(phone, t0, ytDownload, "", addrs(time.Minute, video))
		}, Excluded, []domain.GroupID{2}},
		{"a co-hosted and a strong name are ambiguous", func(tr *Tracker) {
			tr.Observe(phone, t0, youtube, "", addrs(time.Minute, video))
			tr.Observe(phone, t0, ytDownload, "", addrs(time.Minute, video))
		}, Ambiguous, []domain.GroupID{2}},
		{"another client's co-hosted lookup does not matter", func(tr *Tracker) {
			tr.Observe(phone, t0, youtube, "", addrs(time.Minute, video))
			tr.Observe(laptop, t0, ytDownload, "", addrs(time.Minute, video))
		}, Strong, []domain.GroupID{2}},
		{"the exclusion expires with the hold", func(tr *Tracker) {
			tr.Observe(phone, t0.Add(-15*time.Minute), ytDownload, "", addrs(time.Second, video))
		}, Unknown, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := New(15*time.Minute, 100)
			tt.obs(tr)
			r := tr.Lookup(phone, video, at)
			if r.Status != tt.status || !slices.Equal(r.Groups, tt.groups) || r.Source != SourceClient {
				t.Fatalf("Lookup = %+v, want %d %v", r, tt.status, tt.groups)
			}
		})
	}
}

func TestTrackerPruneKeepsLiveCohostedEntries(t *testing.T) {
	tr := New(15*time.Minute, 100)
	tr.Observe(phone, t0, ytDownload, "", addrs(time.Second, video))
	tr.Prune(t0.Add(14 * time.Minute))
	if tr.Len() != 1 {
		t.Fatalf("live entry pruned")
	}
	tr.Prune(t0.Add(15 * time.Minute))
	if tr.Len() != 0 {
		t.Fatalf("expired entry kept")
	}
}

func TestStickExcluded(t *testing.T) {
	excluded := Result{Status: Excluded, Groups: []domain.GroupID{2}}
	strong := Result{Status: Strong, Groups: []domain.GroupID{2}}
	sharedStrong := Result{Status: Strong, Groups: []domain.GroupID{2}, Source: SourceShared}
	amb := Result{Status: Ambiguous, Groups: []domain.GroupID{2}}
	tests := []struct {
		name      string
		memo, now Result
		want      Result
	}{
		{"first classification", Result{}, excluded, excluded},
		{"stays after expiry", excluded, Result{}, excluded},
		{"again", excluded, excluded, excluded},
		{"the shared table never claims it", excluded, sharedStrong, excluded},
		{"it replaces a shared classification", sharedStrong, excluded, excluded},
		{"a strong lookup of its own makes it ambiguous", excluded, strong, amb},
		{"a strong flow turns ambiguous", strong, excluded, amb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Stick(tt.memo, tt.now)
			if got.Status != tt.want.Status || !slices.Equal(got.Groups, tt.want.Groups) || got.Source != tt.want.Source {
				t.Fatalf("Stick = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSharedCohostedNamesAreSightings(t *testing.T) {
	tb := NewShared(sharedSettings())
	// Only the download CDN ever answered this address.
	tb.Observe(t0, ytDownload, "", addrs(time.Minute, video))
	tb.Observe(t0.Add(time.Minute), ytDownload, "", addrs(time.Minute, video))
	// A real third-party name still makes an address ambiguous.
	tb.Observe(t0, youtube, "", addrs(time.Minute, fastly))
	tb.Observe(t0.Add(time.Minute), ytDownload, "", addrs(time.Minute, fastly))
	tb.Observe(t0.Add(2*time.Minute), nil, "example.net", addrs(time.Minute, fastly))
	at := t0.Add(time.Hour)
	if r := tb.Lookup(video, at); r.Status != Strong || r.Groups[0] != 2 {
		t.Fatalf("co-hosted only = %+v", r)
	}
	if r := tb.Lookup(fastly, at); r.Status != Ambiguous {
		t.Fatalf("with a third-party name = %+v", r)
	}
	got := tb.Collisions(at, 10)
	want := []domain.GroupCollision{{Group: 2, Domain: "example.net", Kind: domain.CollisionOther, Addresses: 1, LastSeen: t0.Add(2 * time.Minute)}}
	if !slices.Equal(got, want) {
		t.Fatalf("collisions = %+v, want %+v", got, want)
	}
}

// The live state: gvt1.com, outside the catalogue, left a cause on YouTube's
// cache addresses. Once it is a co-hosted YouTube name the cause heals into
// a YouTube sighting in both tables.
func TestHealTurnsCohostedCausesIntoSightings(t *testing.T) {
	without := catalogueWith()
	with := catalogue.New([]domain.Group{
		{ID: 1, Domains: []domain.DomainRule{{Suffix: "reddit.com", Class: domain.ClassStrong}}},
		{ID: 2, Domains: []domain.DomainRule{
			{Suffix: "googlevideo.com", Class: domain.ClassStrong},
			{Suffix: "gvt1.com", Class: domain.ClassCohosted},
		}},
	})
	tb := NewShared(sharedSettings())
	tb.Observe(t0, youtube, "", addrs(time.Minute, video))
	tb.Observe(t0.Add(time.Minute), nil, "gvt1.com", addrs(time.Minute, video))
	at := t0.Add(time.Hour)
	if r := tb.Lookup(video, at); r.Status != Ambiguous {
		t.Fatalf("before = %+v", r)
	}
	if n := tb.Heal(without); n != 0 {
		t.Fatalf("healed %d without the domain", n)
	}
	if n := tb.Heal(with); n != 1 {
		t.Fatalf("healed %d", n)
	}
	// One googlevideo.com sighting plus the healed gvt1.com one reach the
	// minimum of two.
	if r := tb.Lookup(video, at); r.Status != Strong || r.Groups[0] != 2 {
		t.Fatalf("after = %+v", r)
	}

	tr := New(15*time.Minute, 100)
	tr.Observe(phone, t0, nil, "gvt1.com", addrs(time.Minute, video))
	if r := tr.Lookup(phone, video, t0.Add(time.Minute)); r.Status != Unknown {
		t.Fatalf("tracker before = %+v", r)
	}
	if n := tr.Heal(with); n != 1 {
		t.Fatalf("tracker healed %d", n)
	}
	// The client looked the address up for the download CDN: excluded, so
	// the shared table cannot charge it either.
	if r := tr.Lookup(phone, video, t0.Add(time.Minute)); r.Status != Excluded {
		t.Fatalf("tracker after = %+v", r)
	}
}
