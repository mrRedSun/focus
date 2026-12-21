package attribution

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/querylog"
)

var (
	t0      = time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	phone   = netip.MustParseAddr("10.20.0.20")
	laptop  = netip.MustParseAddr("10.20.0.21")
	fastly  = netip.MustParseAddr("198.51.100.140")
	video   = netip.MustParseAddr("198.51.100.200")
	reddit  = &catalogue.Match{Group: 1, Class: domain.ClassStrong, Suffix: "reddit.com"}
	youtube = &catalogue.Match{Group: 2, Class: domain.ClassStrong, Suffix: "googlevideo.com"}
	ytFront = &catalogue.Match{Group: 2, Class: domain.ClassShared, Suffix: "youtube.com"}
)

func addrs(ttl time.Duration, ips ...netip.Addr) []querylog.Address {
	out := make([]querylog.Address, len(ips))
	for i, ip := range ips {
		out[i] = querylog.Address{IP: ip, TTL: ttl}
	}
	return out
}

func TestLookup(t *testing.T) {
	type obs struct {
		client netip.Addr
		after  time.Duration
		match  *catalogue.Match
		ttl    time.Duration
		ip     netip.Addr
	}
	tests := []struct {
		name       string
		observed   []obs
		client     netip.Addr
		ip         netip.Addr
		at         time.Duration
		wantStatus Status
		wantGroups []domain.GroupID
	}{
		{
			name:     "strong address within the minimum hold",
			observed: []obs{{phone, 0, reddit, 9 * time.Second, fastly}},
			client:   phone, ip: fastly, at: 14 * time.Minute,
			wantStatus: Strong, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "expires 15 minutes after the last sighting when the TTL is short",
			observed: []obs{{phone, 0, reddit, 9 * time.Second, fastly}},
			client:   phone, ip: fastly, at: 15 * time.Minute,
			wantStatus: Unknown,
		},
		{
			name:     "a long TTL outlives the minimum hold",
			observed: []obs{{phone, 0, reddit, time.Hour, fastly}},
			client:   phone, ip: fastly, at: 59 * time.Minute,
			wantStatus: Strong, wantGroups: []domain.GroupID{1},
		},
		{
			name: "a later sighting extends the expiry",
			observed: []obs{
				{phone, 0, reddit, 9 * time.Second, fastly},
				{phone, 10 * time.Minute, reddit, 9 * time.Second, fastly},
			},
			client: phone, ip: fastly, at: 20 * time.Minute,
			wantStatus: Strong, wantGroups: []domain.GroupID{1},
		},
		{
			name:     "attribution is per client",
			observed: []obs{{phone, 0, reddit, time.Minute, fastly}},
			client:   laptop, ip: fastly, at: time.Minute,
			wantStatus: Unknown,
		},
		{
			name: "collision with a name outside the catalogue is ambiguous",
			observed: []obs{
				{phone, 0, reddit, time.Minute, fastly},
				{phone, 5 * time.Minute, nil, time.Minute, fastly},
			},
			client: phone, ip: fastly, at: 6 * time.Minute,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{1},
		},
		{
			name: "collision ends when the other sighting expires",
			observed: []obs{
				{phone, 0, nil, time.Minute, fastly},
				{phone, 10 * time.Minute, reddit, time.Minute, fastly},
			},
			client: phone, ip: fastly, at: 16 * time.Minute,
			wantStatus: Strong, wantGroups: []domain.GroupID{1},
		},
		{
			name: "another client's collision does not matter",
			observed: []obs{
				{phone, 0, reddit, time.Minute, fastly},
				{laptop, 0, nil, time.Minute, fastly},
			},
			client: phone, ip: fastly, at: time.Minute,
			wantStatus: Strong, wantGroups: []domain.GroupID{1},
		},
		{
			name: "shared-class names make an address ambiguous, never strong",
			observed: []obs{
				{phone, 0, youtube, time.Minute, video},
				{phone, 0, ytFront, time.Minute, video},
			},
			client: phone, ip: video, at: time.Minute,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{2},
		},
		{
			name:     "shared-class names alone are never countable",
			observed: []obs{{phone, 0, ytFront, time.Minute, video}},
			client:   phone, ip: video, at: time.Minute,
			wantStatus: Unknown,
		},
		{
			name: "two strong groups on one address are ambiguous",
			observed: []obs{
				{phone, 0, reddit, time.Minute, fastly},
				{phone, 0, youtube, time.Minute, fastly},
			},
			client: phone, ip: fastly, at: time.Minute,
			wantStatus: Ambiguous, wantGroups: []domain.GroupID{1, 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := New(15*time.Minute, 1000)
			for _, o := range tt.observed {
				tr.Observe(o.client, t0.Add(o.after), o.match, "", addrs(o.ttl, o.ip))
			}
			got := tr.Lookup(tt.client, tt.ip, t0.Add(tt.at))
			if got.Status != tt.wantStatus || !slices.Equal(got.Groups, tt.wantGroups) {
				t.Fatalf("Lookup = %+v, want status %d groups %v", got, tt.wantStatus, tt.wantGroups)
			}
		})
	}
}

func TestPruneDropsExpiredEntries(t *testing.T) {
	tr := New(15*time.Minute, 1000)
	tr.Observe(phone, t0, reddit, "", addrs(time.Second, fastly))
	tr.Observe(phone, t0, nil, "", addrs(time.Hour, video))
	tr.Prune(t0.Add(16 * time.Minute))
	if tr.Len() != 1 {
		t.Fatalf("len = %d, want 1", tr.Len())
	}
	if r := tr.Lookup(phone, fastly, t0); r.Status != Unknown {
		t.Fatalf("pruned entry still found: %+v", r)
	}
}

func TestTableIsBounded(t *testing.T) {
	tr := New(15*time.Minute, 2)
	tr.Observe(phone, t0, reddit, "", addrs(time.Second, fastly, video))
	tr.Observe(phone, t0, nil, "", addrs(time.Second, netip.MustParseAddr("198.51.100.1")))
	if tr.Len() != 2 || tr.Dropped() != 1 {
		t.Fatalf("len %d dropped %d", tr.Len(), tr.Dropped())
	}
	// Once the old entries expire there is room again.
	tr.Observe(phone, t0.Add(20*time.Minute), nil, "", addrs(time.Second, netip.MustParseAddr("198.51.100.1")))
	if tr.Len() != 1 || tr.Dropped() != 1 {
		t.Fatalf("after expiry: len %d dropped %d", tr.Len(), tr.Dropped())
	}
}

func TestStick(t *testing.T) {
	unknown := Result{}
	reddit := Result{Status: Strong, Groups: []domain.GroupID{1}}
	youtube := Result{Status: Strong, Groups: []domain.GroupID{2}}
	ambReddit := Result{Status: Ambiguous, Groups: []domain.GroupID{1}}
	sharedReddit := Result{Status: Strong, Groups: []domain.GroupID{1}, Source: SourceShared}
	sharedAmb := Result{Status: Ambiguous, Groups: []domain.GroupID{1}, Source: SourceShared}
	tests := []struct {
		name      string
		memo, now Result
		want      Result
	}{
		{"nothing known yet", unknown, unknown, unknown},
		{"first classification", unknown, reddit, reddit},
		{"first result ambiguous", unknown, ambReddit, ambReddit},
		{"expired entry keeps the flow strong", reddit, unknown, reddit},
		{"same group again", reddit, reddit, reddit},
		{"later collision wins", reddit, ambReddit, ambReddit},
		{"a second group makes it ambiguous", reddit, youtube, Result{Status: Ambiguous, Groups: []domain.GroupID{1, 2}}},
		{"ambiguous never turns strong", ambReddit, reddit, ambReddit},
		{"ambiguous stays after expiry", ambReddit, unknown, ambReddit},
		{"shared result classifies an unknown flow", unknown, sharedReddit, sharedReddit},
		{"shared ambiguous never classifies an unknown flow", unknown, sharedAmb, unknown},
		{"shared ambiguous turns a shared strong flow ambiguous", sharedReddit, sharedAmb, sharedAmb},
		{"client result replaces a shared one", sharedReddit, youtube, youtube},
		{"client ambiguous replaces shared strong", sharedReddit, ambReddit, ambReddit},
		{"shared result never replaces a client one", reddit, Result{Status: Strong, Groups: []domain.GroupID{2}, Source: SourceShared}, reddit},
		{"shared ambiguous never touches a client strong flow", reddit, sharedAmb, reddit},
		{"shared strong stays after expiry", sharedReddit, unknown, sharedReddit},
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
