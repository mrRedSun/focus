package catalogue

import (
	"testing"

	"github.com/mrRedSun/focus/internal/domain"
)

func seeded(t *testing.T) *Catalogue {
	t.Helper()
	groups := Seed()
	for i := range groups {
		groups[i].ID = domain.GroupID(i + 1)
		if _, err := groups[i].Normalize(); err != nil {
			t.Fatalf("seed group %s is invalid: %v", groups[i].Name, err)
		}
	}
	return New(groups)
}

func TestMatch(t *testing.T) {
	c := seeded(t)
	const reddit, youtube = domain.GroupID(1), domain.GroupID(2)
	tests := []struct {
		name      string
		wantOK    bool
		wantGroup domain.GroupID
		wantClass domain.Class
	}{
		{"reddit.com", true, reddit, domain.ClassStrong},
		{"www.reddit.com", true, reddit, domain.ClassStrong},
		{"WWW.Reddit.COM.", true, reddit, domain.ClassStrong},
		{"reddit.map.fastly.net", true, reddit, domain.ClassStrong},
		{"other.map.fastly.net", false, 0, ""},
		{"notreddit.com", false, 0, ""},
		{"rr3---sn-abc.googlevideo.com", true, youtube, domain.ClassStrong},
		{"m.youtube.com", true, youtube, domain.ClassShared},
		{"music.youtube.com", true, youtube, domain.ClassExemptMarker},
		{"x.music.youtube.com", true, youtube, domain.ClassExemptMarker},
		{"youtubei.googleapis.com", true, youtube, domain.ClassShared},
		{"www.googleapis.com", false, 0, ""},
		{"com", false, 0, ""},
		{"", false, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, ok := c.Match(tt.name)
			if ok != tt.wantOK || m.Group != tt.wantGroup || m.Class != tt.wantClass {
				t.Fatalf("Match(%q) = %+v, %v; want group %d class %q ok %v", tt.name, m, ok, tt.wantGroup, tt.wantClass, tt.wantOK)
			}
		})
	}
}

func TestMatchChainUsesFirstMatchingName(t *testing.T) {
	c := seeded(t)
	m, ok := c.MatchChain([]string{"www.example.org", "reddit.map.fastly.net"})
	if !ok || m.Suffix != "reddit.map.fastly.net" {
		t.Fatalf("got %+v %v", m, ok)
	}
	m, ok = c.MatchChain([]string{"music.youtube.com", "youtube-ui.l.google.com"})
	if !ok || m.Class != domain.ClassExemptMarker {
		t.Fatalf("got %+v %v", m, ok)
	}
	if _, ok := c.MatchChain(nil); ok {
		t.Fatal("empty chain matched")
	}
}

func TestFirstGroupWinsDuplicateSuffix(t *testing.T) {
	c := New([]domain.Group{
		{ID: 1, Domains: []domain.DomainRule{{Suffix: "a.example", Class: domain.ClassStrong}}},
		{ID: 2, Domains: []domain.DomainRule{{Suffix: "a.example", Class: domain.ClassShared}}},
	})
	if m, _ := c.Match("a.example"); m.Group != 1 {
		t.Fatalf("got group %d", m.Group)
	}
}
