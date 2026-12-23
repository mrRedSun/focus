// Package config loads focus's configuration from one YAML file plus
// FOCUS_* environment overrides, and validates it.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	"golang.org/x/crypto/ssh"
)

// MaxBackfillWindow is the longest attribution.backfill_window. It must stay
// below the collector's 60-minute recompute window minus the flow spread
// (up to 6 min) and the longest gap bridge (30 min), so backfilled minutes
// and the charges they cause are always re-derived.
const MaxBackfillWindow = 20 * time.Minute

// MaxSharedRetention is the longest attribution.shared_retention, the raw
// data retention (30 days).
const MaxSharedRetention = 30 * 24 * time.Hour

// Config is the validated configuration.
type Config struct {
	Listen       string
	Database     string
	Location     *time.Location
	PollInterval time.Duration
	Router       Router
	// ClientNets are the LAN/VPN networks whose flows and queries count.
	ClientNets []netip.Prefix
	// WireGuardNets identify devices by tunnel address instead of MAC.
	WireGuardNets []netip.Prefix
	// LocalNets are destinations that never leave the network (the client
	// networks plus networks.local); flows to them are ignored.
	LocalNets []netip.Prefix
	// TrustedProxies may set Remote-User and X-Forwarded-For.
	TrustedProxies []netip.Prefix
	// AdminUsers may change people, devices and groups; empty means everyone.
	AdminUsers []string
	// AddressHold is the minimum time an attributed address is remembered.
	AddressHold time.Duration
	// BackfillWindow is how long the download bytes of a flow that is still
	// unattributed are kept, so a late DNS answer can charge them to their
	// original minutes. 0 turns backfill off.
	BackfillWindow time.Duration
	// BackfillMaxFlows caps the flows waiting for a late answer.
	BackfillMaxFlows int
	// Shared configures the shared address table.
	Shared Shared
	// BlockMinSightings is the strong sightings an address needs in the
	// shared table before it may be blocked (enforcement.min_sightings).
	BlockMinSightings int
	// Recognition asks Wi-Fi devices for their name and assigns a device that
	// came back with a new private address to its owner.
	Recognition bool
	// NotifierURL is reserved for warnings in phase 3; unused in shadow mode.
	NotifierURL string
}

// Shared configures the shared address table: address → group facts
// learned from every client's DNS answers.
type Shared struct {
	// Fallback attributes a flow through the shared table when the device's
	// own answers do not explain it. The table is learned either way.
	Fallback bool
	// Retention is how long a sighting counts and is kept.
	Retention time.Duration
	// MinSightings is the strong sightings an address needs before it is used.
	MinSightings int
	// MaxEntries bounds the number of addresses.
	MaxEntries int
}

// Router is how to reach the router agent.
type Router struct {
	Host         string
	Port         int
	User         string
	KeyFile      string
	KnownHostKey ssh.PublicKey
	Timeout      time.Duration
}

// file mirrors the YAML layout. Durations and lists stay strings so errors
// can name the field.
type file struct {
	Listen       string `yaml:"listen"`
	Database     string `yaml:"database"`
	Timezone     string `yaml:"timezone"`
	PollInterval string `yaml:"poll_interval"`
	Router       struct {
		Host         string `yaml:"host"`
		Port         int    `yaml:"port"`
		User         string `yaml:"user"`
		KeyFile      string `yaml:"key_file"`
		KnownHostKey string `yaml:"known_host_key"`
		Timeout      string `yaml:"timeout"`
	} `yaml:"router"`
	Networks struct {
		Clients   []string `yaml:"clients"`
		WireGuard []string `yaml:"wireguard"`
		Local     []string `yaml:"local"`
	} `yaml:"networks"`
	Proxy struct {
		TrustedCIDRs []string `yaml:"trusted_cidrs"`
		AdminUsers   []string `yaml:"admin_users"`
	} `yaml:"proxy"`
	Attribution struct {
		MinHold          string `yaml:"min_hold"`
		BackfillWindow   string `yaml:"backfill_window"`
		BackfillMaxFlows int    `yaml:"backfill_max_flows"`
		SharedFallback   bool   `yaml:"shared_fallback"`
		SharedRetention  string `yaml:"shared_retention"`
		SharedMinSight   int    `yaml:"shared_min_sightings"`
		SharedMaxEntries int    `yaml:"shared_max_entries"`
	} `yaml:"attribution"`
	Enforcement struct {
		MinSightings int `yaml:"min_sightings"`
	} `yaml:"enforcement"`
	Recognition struct {
		Enabled bool `yaml:"enabled"`
	} `yaml:"recognition"`
	Notifier struct {
		URL string `yaml:"url"`
	} `yaml:"notifier"`
}

func defaults() file {
	var f file
	f.Listen = ":8080"
	f.Database = "/data/focus.db"
	f.Timezone = "UTC"
	f.PollInterval = "60s"
	f.Router.Port = 22
	f.Router.User = "focus"
	f.Router.Timeout = "30s"
	f.Attribution.MinHold = "15m"
	f.Attribution.BackfillWindow = "15m"
	f.Attribution.BackfillMaxFlows = 20_000
	f.Attribution.SharedFallback = true
	f.Attribution.SharedRetention = "336h" // 14 days
	f.Attribution.SharedMinSight = 2
	f.Attribution.SharedMaxEntries = 200_000
	f.Enforcement.MinSightings = 3
	f.Recognition.Enabled = true
	return f
}

// Load reads the YAML file at path (optional when empty) and applies the
// environment from getenv.
func Load(path string, getenv func(string) string) (Config, error) {
	f := defaults()
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		dec.KnownFields(true)
		// An empty file (io.EOF) means "all defaults".
		if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
			return Config{}, fmt.Errorf("parse config %s: %w", path, err)
		}
	}
	if err := applyEnv(&f, getenv); err != nil {
		return Config{}, err
	}
	return f.validate()
}

func applyEnv(f *file, getenv func(string) string) error {
	str := map[string]*string{
		"FOCUS_LISTEN":                &f.Listen,
		"FOCUS_DATABASE":              &f.Database,
		"FOCUS_TIMEZONE":              &f.Timezone,
		"FOCUS_POLL_INTERVAL":         &f.PollInterval,
		"FOCUS_ROUTER_HOST":           &f.Router.Host,
		"FOCUS_ROUTER_USER":           &f.Router.User,
		"FOCUS_ROUTER_KEY_FILE":       &f.Router.KeyFile,
		"FOCUS_ROUTER_KNOWN_HOST_KEY": &f.Router.KnownHostKey,
		"FOCUS_ROUTER_TIMEOUT":        &f.Router.Timeout,
		"FOCUS_ATTRIBUTION_MIN_HOLD":  &f.Attribution.MinHold,
		"FOCUS_BACKFILL_WINDOW":       &f.Attribution.BackfillWindow,
		"FOCUS_SHARED_RETENTION":      &f.Attribution.SharedRetention,
		"FOCUS_NOTIFIER_URL":          &f.Notifier.URL,
	}
	for name, dst := range str {
		if v := getenv(name); v != "" {
			*dst = v
		}
	}
	lists := map[string]*[]string{
		"FOCUS_CLIENT_CIDRS":    &f.Networks.Clients,
		"FOCUS_WIREGUARD_CIDRS": &f.Networks.WireGuard,
		"FOCUS_LOCAL_CIDRS":     &f.Networks.Local,
		"FOCUS_PROXY_CIDRS":     &f.Proxy.TrustedCIDRs,
		"FOCUS_ADMIN_USERS":     &f.Proxy.AdminUsers,
	}
	for name, dst := range lists {
		if v := getenv(name); v != "" {
			*dst = splitList(v)
		}
	}
	if v := getenv("FOCUS_ROUTER_PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("FOCUS_ROUTER_PORT: %q is not a number", v)
		}
		f.Router.Port = port
	}
	ints := map[string]*int{
		"FOCUS_BACKFILL_MAX_FLOWS":   &f.Attribution.BackfillMaxFlows,
		"FOCUS_SHARED_MIN_SIGHTINGS": &f.Attribution.SharedMinSight,
		"FOCUS_SHARED_MAX_ENTRIES":   &f.Attribution.SharedMaxEntries,
		"FOCUS_BLOCK_MIN_SIGHTINGS":  &f.Enforcement.MinSightings,
	}
	for name, dst := range ints {
		if v := getenv(name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("%s: %q is not a number", name, v)
			}
			*dst = n
		}
	}
	bools := map[string]*bool{
		"FOCUS_SHARED_FALLBACK": &f.Attribution.SharedFallback,
		"FOCUS_RECOGNITION":     &f.Recognition.Enabled,
	}
	for name, dst := range bools {
		if v := getenv(name); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("%s: %q is not true or false", name, v)
			}
			*dst = b
		}
	}
	return nil
}

func splitList(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (f file) validate() (Config, error) {
	var problems []string
	bad := func(field, format string, args ...any) {
		problems = append(problems, field+": "+fmt.Sprintf(format, args...))
	}
	c := Config{Listen: f.Listen, Database: f.Database, Recognition: f.Recognition.Enabled, NotifierURL: f.Notifier.URL}
	if c.Listen == "" {
		bad("listen", "required")
	}
	if c.Database == "" {
		bad("database", "required")
	}
	loc, err := time.LoadLocation(f.Timezone)
	if err != nil || f.Timezone == "" {
		bad("timezone", "unknown timezone %q", f.Timezone)
	}
	c.Location = loc
	c.PollInterval = duration(f.PollInterval, "poll_interval", 20*time.Second, 120*time.Second, bad)
	c.AddressHold = duration(f.Attribution.MinHold, "attribution.min_hold", time.Minute, 2*time.Hour, bad)
	c.BackfillWindow = duration(f.Attribution.BackfillWindow, "attribution.backfill_window", 0, MaxBackfillWindow, bad)
	c.BackfillMaxFlows = f.Attribution.BackfillMaxFlows
	if c.BackfillMaxFlows < 100 || c.BackfillMaxFlows > 1_000_000 {
		bad("attribution.backfill_max_flows", "must be 100 to 1000000")
	}
	c.Shared = Shared{
		Fallback:     f.Attribution.SharedFallback,
		Retention:    duration(f.Attribution.SharedRetention, "attribution.shared_retention", time.Hour, MaxSharedRetention, bad),
		MinSightings: f.Attribution.SharedMinSight,
		MaxEntries:   f.Attribution.SharedMaxEntries,
	}
	if c.Shared.MinSightings < 1 || c.Shared.MinSightings > 1000 {
		bad("attribution.shared_min_sightings", "must be 1 to 1000")
	}
	if c.Shared.MaxEntries < 1000 || c.Shared.MaxEntries > 2_000_000 {
		bad("attribution.shared_max_entries", "must be 1000 to 2000000")
	}
	c.BlockMinSightings = f.Enforcement.MinSightings
	if c.BlockMinSightings < 1 || c.BlockMinSightings > 1000 {
		bad("enforcement.min_sightings", "must be 1 to 1000")
	}

	r := f.Router
	c.Router = Router{Host: r.Host, Port: r.Port, User: r.User, KeyFile: r.KeyFile}
	if r.Host == "" {
		bad("router.host", "required")
	}
	if r.Port < 1 || r.Port > 65535 {
		bad("router.port", "must be 1 to 65535")
	}
	if r.User == "" {
		bad("router.user", "required")
	}
	if r.KeyFile == "" {
		bad("router.key_file", "required (path to the private key file)")
	}
	if r.KnownHostKey == "" {
		bad("router.known_host_key", "required (the router's host public key, e.g. \"ssh-ed25519 AAAA...\")")
	} else if key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(r.KnownHostKey)); err != nil {
		bad("router.known_host_key", "not a public key: %v", err)
	} else {
		c.Router.KnownHostKey = key
	}
	c.Router.Timeout = duration(r.Timeout, "router.timeout", time.Second, 2*time.Minute, bad)

	c.ClientNets = prefixes(f.Networks.Clients, "networks.clients", true, bad)
	c.WireGuardNets = prefixes(f.Networks.WireGuard, "networks.wireguard", false, bad)
	c.LocalNets = append(slices.Clone(c.ClientNets), prefixes(f.Networks.Local, "networks.local", false, bad)...)
	c.TrustedProxies = prefixes(f.Proxy.TrustedCIDRs, "proxy.trusted_cidrs", true, bad)
	for _, u := range f.Proxy.AdminUsers {
		if u = strings.TrimSpace(u); u == "" || len(u) > 128 {
			bad("proxy.admin_users", "names must be 1 to 128 characters")
			continue
		}
		c.AdminUsers = append(c.AdminUsers, u)
	}

	if c.NotifierURL != "" {
		u, err := url.Parse(c.NotifierURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			bad("notifier.url", "must be an http(s) URL")
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return Config{}, fmt.Errorf("invalid configuration:\n  %s", strings.Join(problems, "\n  "))
	}
	return c, nil
}

func duration(v, field string, lo, hi time.Duration, bad func(string, string, ...any)) time.Duration {
	d, err := time.ParseDuration(v)
	if err != nil {
		bad(field, "not a duration: %q", v)
		return 0
	}
	if d < lo || d > hi {
		bad(field, "must be between %s and %s", lo, hi)
	}
	return d
}

func prefixes(list []string, field string, required bool, bad func(string, string, ...any)) []netip.Prefix {
	if required && len(list) == 0 {
		bad(field, "at least one CIDR is required")
	}
	out := make([]netip.Prefix, 0, len(list))
	for _, s := range list {
		p, err := netip.ParsePrefix(s)
		if err != nil || !p.Addr().Is4() {
			bad(field, "%q is not an IPv4 CIDR", s)
			continue
		}
		out = append(out, p.Masked())
	}
	return out
}
