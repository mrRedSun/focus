package domain

import (
	"fmt"
	"strings"
)

// GroupID identifies a group of websites.
type GroupID int64

// Class says how a catalogue domain is used by detection.
type Class string

const (
	// ClassStrong names resolve to addresses that serve (almost) only this
	// group; bytes to them count as usage.
	ClassStrong Class = "strong"
	// ClassShared names live on shared front-ends; their lookups are
	// presence signals only and bytes to them never count.
	ClassShared Class = "shared"
	// ClassExemptMarker names mark the device as using an exempt mode
	// (for example YouTube Music).
	ClassExemptMarker Class = "exempt_marker"
	// ClassCohosted names are another service served from the group's
	// strong addresses (gvt1.com, Google's download CDN, on YouTube's video
	// caches). An answer for one teaches the shared address table that the
	// address belongs to the group and never makes it ambiguous, but the
	// client that looked it up is not charged for the flow: a download is
	// not usage.
	ClassCohosted Class = "cohosted"
)

// Valid reports whether c is a known class.
func (c Class) Valid() bool {
	switch c {
	case ClassStrong, ClassShared, ClassExemptMarker, ClassCohosted:
		return true
	}
	return false
}

// Sighting reports whether an answer for a name of this class is a sighting
// of the group's addresses (strong or co-hosted) rather than a collision.
func (c Class) Sighting() bool { return c == ClassStrong || c == ClassCohosted }

// DomainRule is one catalogue entry: a domain suffix and its class.
type DomainRule struct {
	Suffix string
	Class  Class
}

// Detection holds the per-group thresholds of the activity rules.
type Detection struct {
	// ActiveBytesPerMin is the strong-class download per minute at or
	// above which a device-minute counts as active.
	ActiveBytesPerMin int64
	// AudioMaxBytesPerMin is the top of the audio band. Only minutes at or
	// below it can be exempt (after an exempt-marker lookup, or without
	// foreground lookups); zero turns both exemptions off.
	AudioMaxBytesPerMin int64
	// ExemptMarkerWindowMin is how long an exempt-marker lookup keeps the
	// device in exempt mode.
	ExemptMarkerWindowMin int
	// ForegroundWindowMin is how far back a shared-class lookup counts as
	// foreground use for the audio-band rule.
	ForegroundWindowMin int
	// GapBridgeMin is the longest run of inactive minutes between two
	// active minutes that is still charged.
	GapBridgeMin int
}

// EnforcementMode says whether a group's blocks are applied on the router.
type EnforcementMode string

const (
	// ModeShadow evaluates the quota and shows would-be blocks; nothing is
	// blocked. The default for every group.
	ModeShadow EnforcementMode = "shadow"
	// ModeEnforce applies the group's blocks on the router.
	ModeEnforce EnforcementMode = "enforce"
)

// Valid reports whether m is a known mode.
func (m EnforcementMode) Valid() bool { return m == ModeShadow || m == ModeEnforce }

// Group is a set of websites with one quota.
type Group struct {
	ID        GroupID
	Name      string
	Domains   []DomainRule
	Detection Detection
	Quota     Quota
	// Mode says whether blocks are enforced; zero means shadow.
	Mode EnforcementMode
	// Reward is what a won practice round earns once the limit is used.
	Reward Reward
}

// Reward is what a won practice round adds to the allowance, at most
// Minutes, for at most Rounds rounds per quota day (0 = no limit).
type Reward struct {
	Minutes int
	Rounds  int
}

// DefaultReward is the reward of a new group.
var DefaultReward = Reward{Minutes: 5, Rounds: 5}

// Limits for validation; generous but bounded.
const (
	maxNameLen   = 64
	maxDomains   = 200
	maxWindowMin = 7 * 24 * 60
	maxBytes     = 1 << 40
)

// Normalize trims the name, normalizes domain suffixes and validates the
// whole group. It returns the cleaned copy.
func (g Group) Normalize() (Group, error) {
	p := Problems{}
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" || len(g.Name) > maxNameLen {
		p.Add("name", fmt.Sprintf("must be 1 to %d characters", maxNameLen))
	}
	if len(g.Domains) > maxDomains {
		p.Add("domains", fmt.Sprintf("at most %d domains", maxDomains))
	}
	domains := make([]DomainRule, len(g.Domains))
	seen := map[string]bool{}
	for i, d := range g.Domains {
		field := fmt.Sprintf("domains[%d]", i)
		suffix, err := NormalizeSuffix(d.Suffix)
		if err != nil {
			p.Add(field+".suffix", err.Error())
		} else if seen[suffix] {
			p.Add(field+".suffix", "listed twice")
		}
		seen[suffix] = true
		if !d.Class.Valid() {
			p.Add(field+".class", "must be strong, shared, exempt_marker or cohosted")
		}
		domains[i] = DomainRule{Suffix: suffix, Class: d.Class}
	}
	g.Domains = domains
	if g.Mode == "" {
		g.Mode = ModeShadow
	}
	if !g.Mode.Valid() {
		p.Add("mode", "must be shadow or enforce")
	}
	if g.Reward == (Reward{}) {
		g.Reward = DefaultReward
	}
	if g.Reward.Minutes < 1 || g.Reward.Minutes > 30 {
		p.Add("reward.minutes", "must be 1 to 30")
	}
	if g.Reward.Rounds < 0 || g.Reward.Rounds > 50 {
		p.Add("reward.rounds", "must be 0 (no limit) to 50")
	}
	g.Detection.validate(p)
	g.Quota.validate(p)
	return g, p.Err()
}

func (d Detection) validate(p Problems) {
	if d.ActiveBytesPerMin < 1 || d.ActiveBytesPerMin > maxBytes {
		p.Add("detection.active_bytes_per_min", "must be positive")
	}
	if d.AudioMaxBytesPerMin < 0 || d.AudioMaxBytesPerMin > maxBytes {
		p.Add("detection.audio_max_bytes_per_min", "must be zero (off) or positive")
	}
	if d.AudioMaxBytesPerMin != 0 && d.AudioMaxBytesPerMin < d.ActiveBytesPerMin {
		p.Add("detection.audio_max_bytes_per_min", "must be zero or at least active_bytes_per_min")
	}
	if d.ExemptMarkerWindowMin < 1 || d.ExemptMarkerWindowMin > 120 {
		p.Add("detection.exempt_marker_window_min", "must be 1 to 120")
	}
	if d.ForegroundWindowMin < 1 || d.ForegroundWindowMin > 60 {
		p.Add("detection.foreground_window_min", "must be 1 to 60")
	}
	if d.GapBridgeMin < 0 || d.GapBridgeMin > 30 {
		p.Add("detection.gap_bridge_min", "must be 0 to 30")
	}
}

// NormalizeSuffix lower-cases a domain suffix, drops a trailing dot and
// checks that it looks like a DNS name.
func NormalizeSuffix(s string) (string, error) {
	s = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
	if s == "" || len(s) > 253 {
		return "", fmt.Errorf("must be a domain name")
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("must be a domain name")
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return "", fmt.Errorf("must be a domain name")
			}
		}
	}
	return s, nil
}
