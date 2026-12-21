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
	if c.AddressHold != 15*time.Minute {
		t.Errorf("address hold = %v", c.AddressHold)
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
		"notifier": {env: map[string]string{"FOCUS_NOTIFIER_URL": "ftp://x"}, want: "notifier.url"},
		"bad yaml": {edit: func(s string) string { return s + "router: [\n" }, want: "parse config"},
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
	if c.PollInterval != time.Minute || c.Router.Host != "router.example" || len(c.ClientNets) != 2 {
		t.Fatalf("example config = %+v", c)
	}
}
