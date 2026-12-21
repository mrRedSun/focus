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
		{"webview.devvit.net", true, reddit, domain.ClassStrong},
		{"redditblog.com", true, reddit, domain.ClassStrong},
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

func TestCovers(t *testing.T) {
	c := seeded(t)
	tests := []struct {
		name   string
		wantOK bool
		want   domain.Class
	}{
		{"devvit.net", true, domain.ClassStrong},
		{"reddit.com", true, domain.ClassStrong},
		{"Reddit.COM.", true, domain.ClassStrong},
		// music.youtube.com is an exempt marker under youtube.com, so not
		// every youtube.com name is shared.
		{"youtube.com", false, ""},
		{"ytimg.com", true, domain.ClassShared},
		// googleapis.com itself is not in the catalogue.
		{"googleapis.com", false, ""},
		{"example.com", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, ok := c.Covers(tt.name)
			if ok != tt.wantOK || m.Class != tt.want {
				t.Fatalf("Covers(%q) = %+v, %v; want class %q ok %v", tt.name, m, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestRegistrable(t *testing.T) {
	tests := map[string]string{
		"webview.devvit.net":                "devvit.net",
		"Example-Webview.DEVVIT.net.":       "devvit.net",
		"www.bbc.co.uk":                     "bbc.co.uk",
		"devvit.net":                        "devvit.net",
		"x.dualstack.reddit.map.fastly.net": "reddit.map.fastly.net", // map.fastly.net is a public suffix
		"co.uk":                             "co.uk",
		"localhost":                         "localhost",
	}
	for in, want := range tests {
		if got := Registrable(in); got != want {
			t.Errorf("Registrable(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSeedSuffixesAreUnique(t *testing.T) {
	seen := map[string]string{}
	for _, g := range Seed() {
		for _, d := range g.Domains {
			if other, dup := seen[d.Suffix]; dup {
				t.Fatalf("%s is in %s and %s", d.Suffix, other, g.Name)
			}
			seen[d.Suffix] = g.Name
		}
	}
}
