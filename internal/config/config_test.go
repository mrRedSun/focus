package config

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func hostKeyLine(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "focus.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func validYAML(t *testing.T) string {
	return `
listen: ":9000"
database: /tmp/focus.db
timezone: Europe/Berlin
poll_interval: 30s
router:
  host: router.example
  port: 2222
  user: focus
  key_file: /run/secrets/focus_router_key
  known_host_key: "` + hostKeyLine(t) + `"
networks:
  clients: [10.20.0.0/24, 10.1.0.0/24]
  wireguard: [10.1.0.0/24]
proxy:
  trusted_cidrs: [192.0.2.10/32]
`
}

func TestLoadFile(t *testing.T) {
	c, err := Load(writeConfig(t, validYAML(t)), env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":9000" || c.Location.String() != "Europe/Berlin" || c.PollInterval != 30*time.Second {
		t.Errorf("config = %+v", c)
	}
	if c.Router.Host != "router.example" || c.Router.Port != 2222 || c.Router.KnownHostKey == nil || c.Router.Timeout != 30*time.Second {
		t.Errorf("router = %+v", c.Router)
	}
	if len(c.ClientNets) != 2 || c.WireGuardNets[0] != netip.MustParsePrefix("10.1.0.0/24") || c.TrustedProxies[0] != netip.MustParsePrefix("192.0.2.10/32") {
		t.Errorf("networks = %v %v %v", c.ClientNets, c.WireGuardNets, c.TrustedProxies)
	}
	if c.AddressHold != 15*time.Minute || c.BackfillWindow != 15*time.Minute || c.BackfillMaxFlows != 20_000 {
		t.Errorf("attribution = %v %v %d", c.AddressHold, c.BackfillWindow, c.BackfillMaxFlows)
	}
	if c.Shared != (Shared{Fallback: true, Retention: 14 * 24 * time.Hour, MinSightings: 2, MaxEntries: 200_000}) {
		t.Errorf("shared = %+v", c.Shared)
	}
	if c.BlockMinSightings != 3 {
		t.Errorf("block min sightings = %d", c.BlockMinSightings)
	}
	// networks.local defaults to the client networks.
	if len(c.LocalNets) != 2 || c.LocalNets[0] != c.ClientNets[0] {
		t.Errorf("local = %v", c.LocalNets)
	}
}

func TestSharedAddressSettings(t *testing.T) {
	body := validYAML(t) + `
attribution:
  shared_fallback: false
  shared_retention: 72h
  shared_min_sightings: 5
  shared_max_entries: 5000
`
	c, err := Load(writeConfig(t, body), env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Shared != (Shared{Fallback: false, Retention: 72 * time.Hour, MinSightings: 5, MaxEntries: 5000}) {
		t.Errorf("shared = %+v", c.Shared)
	}
	c, err = Load(writeConfig(t, body), env(map[string]string{
		"FOCUS_SHARED_FALLBACK": "true", "FOCUS_SHARED_RETENTION": "24h",
		"FOCUS_SHARED_MIN_SIGHTINGS": "3", "FOCUS_SHARED_MAX_ENTRIES": "9000",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Shared != (Shared{Fallback: true, Retention: 24 * time.Hour, MinSightings: 3, MaxEntries: 9000}) {
		t.Errorf("shared from env = %+v", c.Shared)
	}
}

func TestRecognitionSwitch(t *testing.T) {
	off := validYAML(t) + "\nrecognition:\n  enabled: false\n"
	for _, tt := range []struct {
		name, body, env string
		want            bool
	}{
		{"on by default", validYAML(t), "", true},
		{"off in the file", off, "", false},
		{"environment wins", off, "true", true},
		{"off in the environment", validYAML(t), "false", false},
	} {
		c, err := Load(writeConfig(t, tt.body), env(map[string]string{"FOCUS_RECOGNITION": tt.env}))
		if err != nil || c.Recognition != tt.want {
			t.Errorf("%s: %v, %v", tt.name, c.Recognition, err)
		}
	}
}

func TestLocalNetworksAndBackfill(t *testing.T) {
	body := validYAML(t) + `
attribution:
  backfill_window: 0s
  backfill_max_flows: 500
`
	body = strings.Replace(body, "  wireguard: [10.1.0.0/24]\n", "  wireguard: [10.1.0.0/24]\n  local: [192.0.2.1/32]\n", 1)
	c, err := Load(writeConfig(t, body), env(map[string]string{"FOCUS_BACKFILL_MAX_FLOWS": "800"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.BackfillWindow != 0 || c.BackfillMaxFlows != 800 {
		t.Errorf("backfill = %v %d", c.BackfillWindow, c.BackfillMaxFlows)
	}
	if len(c.LocalNets) != 3 || c.LocalNets[2] != netip.MustParsePrefix("192.0.2.1/32") {
		t.Errorf("local = %v", c.LocalNets)
	}
}

func TestEnvOverridesFile(t *testing.T) {
	c, err := Load(writeConfig(t, validYAML(t)), env(map[string]string{
		"FOCUS_LISTEN":        "127.0.0.1:8081",
		"FOCUS_POLL_INTERVAL": "90s",
		"FOCUS_ROUTER_PORT":   "22",
		"FOCUS_PROXY_CIDRS":   "192.0.2.0/24, 198.51.100.7/32",
		"FOCUS_TIMEZONE":      "UTC",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != "127.0.0.1:8081" || c.PollInterval != 90*time.Second || c.Router.Port != 22 || c.Location != time.UTC {
		t.Errorf("config = %+v", c)
	}
	if len(c.TrustedProxies) != 2 || c.TrustedProxies[1].String() != "198.51.100.7/32" {
		t.Errorf("proxies = %v", c.TrustedProxies)
	}
}

func TestEnvOnly(t *testing.T) {
	c, err := Load("", env(map[string]string{
		"FOCUS_ROUTER_HOST":           "router.example",
		"FOCUS_ROUTER_KEY_FILE":       "/key",
		"FOCUS_ROUTER_KNOWN_HOST_KEY": hostKeyLine(t),
		"FOCUS_CLIENT_CIDRS":          "10.0.0.0/8",
		"FOCUS_PROXY_CIDRS":           "192.0.2.1/32",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Database != "/data/focus.db" || c.Listen != ":8080" || c.PollInterval != time.Minute || c.Router.User != "focus" {
		t.Errorf("defaults = %+v", c)
	}
}

func TestEmptyFileUsesDefaults(t *testing.T) {
	_, err := Load(writeConfig(t, ""), env(nil))
	// Defaults alone are incomplete: the router and networks are required.
	if err == nil || !strings.Contains(err.Error(), "router.host: required") {
		t.Fatalf("err = %v", err)
	}
}

func TestInvalid(t *testing.T) {
	tests := map[string]struct {
		edit func(string) string
		env  map[string]string
		want string
	}{
		"unknown field":   {edit: func(s string) string { return s + "pol_interval: 10s\n" }, want: "field pol_interval not found"},
		"poll too fast":   {env: map[string]string{"FOCUS_POLL_INTERVAL": "5s"}, want: "poll_interval: must be between 20s and 2m0s"},
		"poll too slow":   {env: map[string]string{"FOCUS_POLL_INTERVAL": "121s"}, want: "poll_interval"},
		"not a duration":  {env: map[string]string{"FOCUS_POLL_INTERVAL": "soon"}, want: "poll_interval: not a duration"},
		"timezone":        {env: map[string]string{"FOCUS_TIMEZONE": "Mars/Base"}, want: "timezone"},
		"port":            {env: map[string]string{"FOCUS_ROUTER_PORT": "70000"}, want: "router.port"},
		"port not number": {env: map[string]string{"FOCUS_ROUTER_PORT": "ssh"}, want: "FOCUS_ROUTER_PORT"},
		"host key":        {env: map[string]string{"FOCUS_ROUTER_KNOWN_HOST_KEY": "ssh-ed25519 notbase64"}, want: "router.known_host_key: not a public key"},
		"cidr":            {env: map[string]string{"FOCUS_CLIENT_CIDRS": "10.0.0.0/33"}, want: "networks.clients"},
		"ipv6 cidr":       {env: map[string]string{"FOCUS_PROXY_CIDRS": "fd00::/8"}, want: "proxy.trusted_cidrs"},
		"no proxies": {
			edit: func(s string) string {
				return strings.Replace(s, "trusted_cidrs: [192.0.2.10/32]", "trusted_cidrs: []", 1)
			},
			want: "proxy.trusted_cidrs: at least one CIDR is required",
		},
		"backfill past the recompute window": {
			env:  map[string]string{"FOCUS_BACKFILL_WINDOW": "21m"},
			want: "attribution.backfill_window: must be between 0s and 20m0s",
		},
		"backfill cap":     {env: map[string]string{"FOCUS_BACKFILL_MAX_FLOWS": "10"}, want: "attribution.backfill_max_flows"},
		"backfill cap nan": {env: map[string]string{"FOCUS_BACKFILL_MAX_FLOWS": "lots"}, want: "FOCUS_BACKFILL_MAX_FLOWS"},
		"shared retention too long": {
			env:  map[string]string{"FOCUS_SHARED_RETENTION": "721h"},
			want: "attribution.shared_retention: must be between 1h0m0s and 720h0m0s",
		},
		"shared retention too short": {env: map[string]string{"FOCUS_SHARED_RETENTION": "30m"}, want: "attribution.shared_retention"},
		"shared min sightings":       {env: map[string]string{"FOCUS_SHARED_MIN_SIGHTINGS": "0"}, want: "attribution.shared_min_sightings: must be 1 to 1000"},
		"block min sightings":        {env: map[string]string{"FOCUS_BLOCK_MIN_SIGHTINGS": "0"}, want: "enforcement.min_sightings: must be 1 to 1000"},
		"block min sightings text":   {env: map[string]string{"FOCUS_BLOCK_MIN_SIGHTINGS": "many"}, want: "FOCUS_BLOCK_MIN_SIGHTINGS"},
		"shared max entries":         {env: map[string]string{"FOCUS_SHARED_MAX_ENTRIES": "10"}, want: "attribution.shared_max_entries: must be 1000 to 2000000"},
		"shared max entries nan":     {env: map[string]string{"FOCUS_SHARED_MAX_ENTRIES": "many"}, want: "FOCUS_SHARED_MAX_ENTRIES"},
		"recognition not bool":       {env: map[string]string{"FOCUS_RECOGNITION": "maybe"}, want: "FOCUS_RECOGNITION"},
		"shared fallback not bool":   {env: map[string]string{"FOCUS_SHARED_FALLBACK": "maybe"}, want: "FOCUS_SHARED_FALLBACK"},
		"shared fallback yaml": {
			edit: func(s string) string { return s + "attribution:\n  shared_fallback: sometimes\n" },
			want: "parse config",
		},
		"local cidr": {env: map[string]string{"FOCUS_LOCAL_CIDRS": "router"}, want: "networks.local"},
		"notifier":   {env: map[string]string{"FOCUS_NOTIFIER_URL": "ftp://x"}, want: "notifier.url"},
		"bad yaml":   {edit: func(s string) string { return s + "router: [\n" }, want: "parse config"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			body := validYAML(t)
			if tt.edit != nil {
				body = tt.edit(body)
			}
			_, err := Load(writeConfig(t, body), env(tt.env))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml"), env(nil)); err == nil {
		t.Fatal("expected an error")
	}
}

func TestExampleConfigLoads(t *testing.T) {
	// The example is the documented starting point; it must stay valid
	// apart from the placeholder host key.
	c, err := Load(filepath.Join("..", "..", "deploy", "config.example.yaml"), env(map[string]string{
		"FOCUS_ROUTER_KNOWN_HOST_KEY": hostKeyLine(t),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.PollInterval != time.Minute || c.Router.Host != "router.example" || len(c.ClientNets) != 2 || len(c.LocalNets) != 3 {
		t.Fatalf("example config = %+v", c)
	}
}

func TestEnforcementSettings(t *testing.T) {
	c, err := Load(writeConfig(t, validYAML(t)+"\nenforcement:\n  min_sightings: 7\n"), env(nil))
	if err != nil || c.BlockMinSightings != 7 {
		t.Fatalf("min sightings = %d %v", c.BlockMinSightings, err)
	}
	if _, err := Load(writeConfig(t, validYAML(t)+"\nenforcement:\n  min_sightings: 1001\n"), env(nil)); err == nil {
		t.Fatal("1001 accepted")
	}
	if _, err := Load(writeConfig(t, validYAML(t)+"\nenforcement:\n  mode: enforce\n"), env(nil)); err == nil {
		t.Fatal("unknown key accepted")
	}
}

func TestAdminUsers(t *testing.T) {
	c, err := Load(writeConfig(t, validYAML(t)), env(map[string]string{"FOCUS_ADMIN_USERS": "owner, second"}))
	if err != nil || len(c.AdminUsers) != 2 || c.AdminUsers[0] != "owner" || c.AdminUsers[1] != "second" {
		t.Fatalf("admins = %v %v", c.AdminUsers, err)
	}
	if c, err := Load(writeConfig(t, validYAML(t)), env(nil)); err != nil || len(c.AdminUsers) != 0 {
		t.Fatalf("default admins = %v %v", c.AdminUsers, err)
	}
}
