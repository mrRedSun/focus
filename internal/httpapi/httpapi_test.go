package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/enforce"
	"github.com/mrRedSun/focus/internal/game"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/service"
	"github.com/mrRedSun/focus/internal/store"
)

var t0 = time.Date(2026, 12, 21, 18, 30, 0, 0, time.UTC)

const (
	proxyAddr = "192.0.2.10:44321"
	phoneIP   = "10.20.0.20"
)

var trusted = []netip.Prefix{netip.MustParsePrefix("192.0.2.10/32"), netip.MustParsePrefix("192.0.2.11/32")}

type fakeRunner struct{ kicks int }

func (f *fakeRunner) View() enforce.View {
	return enforce.View{Status: domain.EnforcementStatus{State: domain.ApplyOK, LANElements: 2}}
}
func (f *fakeRunner) Kick() { f.kicks++ }

type resolver struct{}

func (resolver) ResolveDevice(ip netip.Addr) (domain.DeviceKey, string, bool, error) {
	if ip == netip.MustParseAddr(phoneIP) {
		return domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}, "phone", true, nil
	}
	return domain.DeviceKey{}, "", false, nil
}

func newHandler(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()
	return newHandlerWith(t, nil)
}

func newHandlerWith(t *testing.T, admins []string) (http.Handler, *store.Store) {
	t.Helper()
	ctx := context.Background()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "focus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.SeedGroups(ctx, catalogue.Seed(), t0); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return t0 }
	led := ledger.New(s, time.UTC)
	runner := &fakeRunner{}
	svc := Services{
		People:    service.NewPeople(s, now),
		Devices:   service.NewDevices(s, resolver{}, []netip.Prefix{netip.MustParsePrefix("10.20.0.0/24")}, now),
		Groups:    service.NewGroups(s, now),
		Dashboard: service.NewDashboard(s, led, time.UTC, now).WithEnforcement(runner),
		Status:    service.NewStatus(s, service.StatusSettings{PollInterval: time.Minute, SharedFallback: true, BlockMinSightings: 3}, now).WithEnforcement(runner),
		Games: service.NewGames(s, led, runner, game.All(), time.UTC,
			slog.New(slog.NewTextHandler(io.Discard, nil)), now, 7),
	}
	ui := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>ui</html>") })
	return New(svc, Options{TrustedProxies: trusted, AdminUsers: admins, Timezone: "UTC", UI: ui}), s
}

type req struct {
	method, path, body string
	peer               string
	headers            map[string]string
}

func do(t *testing.T, h http.Handler, rq req) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var body io.Reader
	if rq.body != "" {
		body = strings.NewReader(rq.body)
	}
	r := httptest.NewRequest(rq.method, rq.path, body)
	r.RemoteAddr = proxyAddr
	if rq.peer != "" {
		r.RemoteAddr = rq.peer
	}
	r.Header.Set("Remote-User", "alex")
	r.Header.Set("X-Forwarded-For", phoneIP)
	if rq.body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range rq.headers {
		if v == "" {
			r.Header.Del(k)
		} else {
			r.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var out map[string]any
	if strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") && strings.HasPrefix(strings.TrimSpace(w.Body.String()), "{") {
		_ = json.Unmarshal(w.Body.Bytes(), &out)
	}
	return w, out
}

func TestAuthentication(t *testing.T) {
	h, _ := newHandler(t)
	tests := []struct {
		name string
		rq   req
		want int
	}{
		{"trusted proxy with user", req{method: "GET", path: "/api/people"}, 200},
		{"ipv4-mapped trusted peer", req{method: "GET", path: "/api/people", peer: "[::ffff:192.0.2.11]:1"}, 200},
		{"untrusted peer", req{method: "GET", path: "/api/people", peer: "10.20.0.20:5000"}, 401},
		{"untrusted peer cannot reach the UI", req{method: "GET", path: "/", peer: "10.20.0.20:5000"}, 401},
		{"missing user", req{method: "GET", path: "/api/people", headers: map[string]string{"Remote-User": ""}}, 401},
		{"control characters in user", req{method: "GET", path: "/api/people", headers: map[string]string{"Remote-User": "a\x01b"}}, 401},
		{"overlong user", req{method: "GET", path: "/api/people", headers: map[string]string{"Remote-User": strings.Repeat("a", 129)}}, 401},
		{"bad peer address", req{method: "GET", path: "/api/people", peer: "garbage"}, 401},
		{"health is open", req{method: "GET", path: "/healthz", peer: "10.20.0.20:5000"}, 200},
		{"readiness is open", req{method: "GET", path: "/readyz", peer: "10.20.0.20:5000"}, 503},
		{"UI behind the proxy", req{method: "GET", path: "/today"}, 200},
		{"unknown API path", req{method: "GET", path: "/api/nope"}, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, _ := do(t, h, tt.rq)
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.want, w.Body)
			}
			if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Content-Security-Policy") == "" {
				t.Fatal("security headers missing")
			}
		})
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name    string
		forward []string // X-Forwarded-For values
		real    []string // X-Real-Ip values
		want    string
	}{
		{"single", []string{"10.20.0.20"}, nil, "10.20.0.20"},
		{"rightmost untrusted wins over a spoofed left entry", []string{"203.0.113.9, 10.20.0.20"}, nil, "10.20.0.20"},
		{"trusted hops are skipped", []string{"10.20.0.20, 192.0.2.11"}, nil, "10.20.0.20"},
		{"several headers", []string{"10.20.0.20", "192.0.2.11"}, nil, "10.20.0.20"},
		{"garbage makes the address unknown", []string{"10.20.0.20, nonsense"}, nil, ""},
		{"only proxies", []string{"192.0.2.10"}, nil, ""},
		{"missing", nil, nil, ""},
		{"mapped", []string{"::ffff:10.20.0.20"}, nil, "10.20.0.20"},
		// Through a CDN the proxy trusts: X-Forwarded-For ends with the CDN
		// edge, X-Real-Ip is the client the proxy determined.
		{"x-real-ip wins over the cdn edge", []string{"198.51.100.7, 203.0.113.50"}, []string{"198.51.100.7"}, "198.51.100.7"},
		{"x-real-ip alone", nil, []string{" 10.20.0.20 "}, "10.20.0.20"},
		{"x-real-ip mapped", nil, []string{"::ffff:10.20.0.20"}, "10.20.0.20"},
		{"x-real-ip naming a proxy falls back", []string{"10.20.0.20"}, []string{"192.0.2.10"}, "10.20.0.20"},
		{"garbage x-real-ip makes the address unknown", []string{"10.20.0.20"}, []string{"nonsense"}, ""},
		{"several x-real-ip headers make the address unknown", []string{"10.20.0.20"}, []string{"10.20.0.20", "10.20.0.21"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := http.Header{}
			for _, v := range tt.forward {
				h.Add("X-Forwarded-For", v)
			}
			for _, v := range tt.real {
				h.Add("X-Real-Ip", v)
			}
			got := clientIP(h, trusted)
			if (tt.want == "" && got.IsValid()) || (tt.want != "" && got.String() != tt.want) {
				t.Fatalf("clientIP = %v, want %q", got, tt.want)
			}
		})
	}
}

func TestMeUsesTheClientTheProxyDetermined(t *testing.T) {
	h, _ := newHandler(t)
	// Through a CDN: the proxy's X-Real-Ip names the home WAN address, the
	// rightmost X-Forwarded-For entry is the CDN edge.
	w, me := do(t, h, req{method: "GET", path: "/api/me", headers: map[string]string{
		"X-Forwarded-For": "198.51.100.7, 203.0.113.50", "X-Real-Ip": "198.51.100.7",
	}})
	if w.Code != 200 || me["client_ip"] != "198.51.100.7" || me["outside"] != true || me["resolved"] != false {
		t.Fatalf("me via x-real-ip = %d %v", w.Code, me)
	}
	// Without X-Real-Ip the X-Forwarded-For handling is unchanged.
	if w, me := do(t, h, req{method: "GET", path: "/api/me"}); w.Code != 200 || me["client_ip"] != phoneIP || me["outside"] != false {
		t.Fatalf("me via x-forwarded-for = %d %v", w.Code, me)
	}
	// An untrusted peer cannot assert either header: it is not admitted.
	if w, _ := do(t, h, req{method: "GET", path: "/api/me", peer: "10.20.0.20:5000", headers: map[string]string{"X-Real-Ip": phoneIP}}); w.Code != 401 {
		t.Fatalf("untrusted peer with x-real-ip = %d", w.Code)
	}
}

func TestClaimFlow(t *testing.T) {
	h, _ := newHandler(t)
	w, me := do(t, h, req{method: "GET", path: "/api/me"})
	if w.Code != 200 || me["resolved"] != true || me["ident"] != "02:00:00:00:00:01" || me["device"] != nil || me["user"] != "alex" {
		t.Fatalf("me = %d %v", w.Code, me)
	}
	w, person := do(t, h, req{method: "POST", path: "/api/people", body: `{"name":"Alex"}`})
	if w.Code != 201 {
		t.Fatalf("create person = %d %s", w.Code, w.Body)
	}
	pid := person["id"].(float64)
	w, dev := do(t, h, req{method: "POST", path: "/api/devices/claim", body: `{"person_id":` + jsonNum(pid) + `,"label":"iPhone"}`})
	if w.Code != 200 || dev["label"] != "iPhone" || dev["person_id"] != pid || dev["claimed_by"] != "alex" {
		t.Fatalf("claim = %d %v", w.Code, dev)
	}
	// From an address the router does not know, claiming is refused.
	w, body := do(t, h, req{method: "POST", path: "/api/devices/claim", body: `{"person_id":1}`,
		headers: map[string]string{"X-Forwarded-For": "10.20.0.99"}})
	if w.Code != 400 || body["error"].(map[string]any)["fields"].(map[string]any)["client"] == nil {
		t.Fatalf("unknown client = %d %v", w.Code, body)
	}
	w, _ = do(t, h, req{method: "GET", path: "/api/devices"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"recent":[]`) {
		t.Fatalf("devices = %d %s", w.Code, w.Body)
	}
	w, _ = do(t, h, req{method: "GET", path: "/api/today?person=" + jsonNum(pid)})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"would_block":false`) {
		t.Fatalf("today = %d %s", w.Code, w.Body)
	}
	w, _ = do(t, h, req{method: "GET", path: "/api/history?person=" + jsonNum(pid) + "&from=2026-12-20&to=2026-12-21"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"date":"2026-12-21"`) ||
		!strings.Contains(w.Body.String(), `"shared_bytes":0`) || !strings.Contains(w.Body.String(), `"shared_active_min":0`) {
		t.Fatalf("history = %d %s", w.Code, w.Body)
	}
}

func TestIgnoreDevice(t *testing.T) {
	h, s := newHandler(t)
	ctx := context.Background()
	key := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:07"}
	err := s.CommitPoll(ctx, store.PollCommit{
		Sightings: []domain.DeviceSighting{{Key: key, IP: netip.MustParseAddr("10.20.0.77"), Hostname: "tablet", At: t0}},
		Usage:     []domain.UsageDelta{{Device: key, Group: 1, Minute: domain.MinuteOf(t0), Bytes: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w, _ := do(t, h, req{method: "GET", path: "/api/devices"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"touched":[{"group_id":1,"last_seen":"2026-12-21T18:30:00Z"}]`) ||
		!strings.Contains(w.Body.String(), `"ignored":false`) {
		t.Fatalf("devices = %d %s", w.Code, w.Body)
	}
	dev, _ := s.DeviceByKey(ctx, key)
	path := "/api/devices/" + jsonNum(float64(dev.ID)) + "/ignored"
	w, body := do(t, h, req{method: "PUT", path: path, body: `{"ignored":true}`})
	if w.Code != 200 || body["ignored"] != true || body["hostname"] != "" || body["last_seen"] != nil {
		t.Fatalf("ignore = %d %v", w.Code, body)
	}
	w, _ = do(t, h, req{method: "GET", path: "/api/devices"})
	if !strings.Contains(w.Body.String(), `"touched":[]`) {
		t.Fatalf("devices after ignore = %s", w.Body)
	}
	w, body = do(t, h, req{method: "PUT", path: path, body: `{"ignored":false}`})
	if w.Code != 200 || body["ignored"] != false {
		t.Fatalf("unignore = %d %v", w.Code, body)
	}
	if w, _ = do(t, h, req{method: "PUT", path: "/api/devices/999/ignored", body: `{"ignored":true}`}); w.Code != 404 {
		t.Fatalf("missing device = %d", w.Code)
	}
}

func jsonNum(f float64) string { b, _ := json.Marshal(f); return string(b) }

func TestErrorMapping(t *testing.T) {
	h, _ := newHandler(t)
	do(t, h, req{method: "POST", path: "/api/people", body: `{"name":"Alex"}`})
	tests := []struct {
		name string
		rq   req
		want int
		code string
	}{
		{"validation", req{method: "POST", path: "/api/people", body: `{"name":""}`}, 400, "invalid"},
		{"unknown field", req{method: "POST", path: "/api/people", body: `{"name":"x","admin":true}`}, 400, "invalid"},
		{"trailing data", req{method: "POST", path: "/api/people", body: `{"name":"x"}{}`}, 400, "invalid"},
		{"conflict", req{method: "POST", path: "/api/people", body: `{"name":"Alex"}`}, 409, "conflict"},
		{"not found", req{method: "GET", path: "/api/groups/999"}, 404, "not_found"},
		{"bad id", req{method: "GET", path: "/api/groups/abc"}, 404, "not_found"},
		{"wrong content type", req{method: "POST", path: "/api/people", body: `{"name":"x"}`, headers: map[string]string{"Content-Type": "text/plain"}}, 415, "unsupported_media_type"},
		{"cross-site write", req{method: "POST", path: "/api/people", body: `{"name":"x"}`, headers: map[string]string{"Sec-Fetch-Site": "cross-site"}}, 403, "forbidden"},
		{"missing person query", req{method: "GET", path: "/api/today"}, 400, "invalid"},
		{"unknown person", req{method: "GET", path: "/api/today?person=42"}, 404, "not_found"},
		{"bad history range", req{method: "GET", path: "/api/history?person=1&from=2026-12-22&to=2026-12-21"}, 400, "invalid"},
		{"device update unknown", req{method: "PATCH", path: "/api/devices/5", body: `{"label":"x","person_id":null}`}, 404, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, body := do(t, h, tt.rq)
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.want, w.Body)
			}
			if got := body["error"].(map[string]any)["code"]; got != tt.code {
				t.Fatalf("code = %v, want %s", got, tt.code)
			}
		})
	}
}

func TestGroupsRoundTrip(t *testing.T) {
	h, _ := newHandler(t)
	w, _ := do(t, h, req{method: "GET", path: "/api/groups/1"})
	if w.Code != 200 {
		t.Fatalf("get = %d", w.Code)
	}
	var g groupDTO
	if err := json.Unmarshal(w.Body.Bytes(), &g); err != nil {
		t.Fatal(err)
	}
	in := groupInput{Name: g.Name, Domains: g.Domains, Detection: g.Detection, Quota: quotaDTO{Model: "rolling", LimitMin: 20, WindowMin: 120, BlockMin: 30}}
	in.Detection.GapBridgeMin = 3
	body, _ := json.Marshal(in)
	w, out := do(t, h, req{method: "PUT", path: "/api/groups/1", body: string(body)})
	if w.Code != 200 {
		t.Fatalf("update = %d %s", w.Code, w.Body)
	}
	q := out["quota"].(map[string]any)
	if q["model"] != "rolling" || q["window_min"] != 120.0 || out["detection"].(map[string]any)["gap_bridge_min"] != 3.0 {
		t.Fatalf("updated = %v", out)
	}
	in.Quota = quotaDTO{Model: "daily", LimitMin: 20, ResetAt: "25:00"}
	body, _ = json.Marshal(in)
	w, errBody := do(t, h, req{method: "PUT", path: "/api/groups/1", body: string(body)})
	if w.Code != 400 || errBody["error"].(map[string]any)["fields"].(map[string]any)["quota.reset_at"] == nil {
		t.Fatalf("bad reset = %d %v", w.Code, errBody)
	}
	in.Quota = quotaDTO{Model: "daily", LimitMin: 20, ResetAt: "04:00"}
	in.Domains = append(in.Domains, domainDTO{Suffix: "download.example", Class: "cohosted"})
	body, _ = json.Marshal(in)
	if w, out := do(t, h, req{method: "PUT", path: "/api/groups/1", body: string(body)}); w.Code != 200 || !strings.Contains(w.Body.String(), `"cohosted"`) {
		t.Fatalf("cohosted domain = %d %v", w.Code, out)
	}
	in.Domains[len(in.Domains)-1].Class = "weak"
	body, _ = json.Marshal(in)
	w, errBody = do(t, h, req{method: "PUT", path: "/api/groups/1", body: string(body)})
	if w.Code != 400 || errBody["error"].(map[string]any)["fields"].(map[string]any)[fmt.Sprintf("domains[%d].class", len(in.Domains)-1)] == nil {
		t.Fatalf("bad class = %d %v", w.Code, errBody)
	}
	in = groupInput{Name: "Shorts", Domains: []domainDTO{{Suffix: "googlevideo.com", Class: "strong"}}, Detection: g.Detection, Quota: quotaDTO{Model: "daily", LimitMin: 5, ResetAt: "04:00"}}
	body, _ = json.Marshal(in)
	if w, _ := do(t, h, req{method: "POST", path: "/api/groups", body: string(body)}); w.Code != 409 {
		t.Fatalf("duplicate domain = %d %s", w.Code, w.Body)
	}
}

func TestReadiness(t *testing.T) {
	h, s := newHandler(t)
	groups, _ := s.ListGroups(context.Background())
	err := s.CommitPoll(context.Background(), store.PollCommit{
		Status:        domain.CollectorStatus{LastPollAt: t0, LastSuccessAt: t0.Add(-time.Minute), SharedSize: 12, SharedDropped: 1, SharedBytes: 3000},
		SharedSummary: []domain.SharedGroupCount{{Group: groups[0].ID, Exclusive: 9, Ambiguous: 3}},
		Collisions: []domain.GroupCollision{
			{Group: groups[0].ID, Domain: "devvit.net", Kind: domain.CollisionOther, Addresses: 3, LastSeen: t0},
			{Group: groups[0].ID, Domain: "", Kind: domain.CollisionShared, Addresses: 1, LastSeen: t0.Add(-time.Hour)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := do(t, h, req{method: "GET", path: "/readyz"}); w.Code != 200 {
		t.Fatalf("readyz = %d %s", w.Code, w.Body)
	}
	w, body := do(t, h, req{method: "GET", path: "/api/collector"})
	if w.Code != 200 || body["ready"] != true || body["poll_interval_sec"] != 60.0 {
		t.Fatalf("collector = %d %v", w.Code, body)
	}
	shared := body["shared"].(map[string]any)
	g0 := shared["groups"].([]any)[0].(map[string]any)
	if shared["fallback"] != true || shared["size"] != 12.0 || shared["dropped"] != 1.0 || shared["bytes"] != 3000.0 ||
		g0["name"] != groups[0].Name || g0["exclusive"] != 9.0 || g0["ambiguous"] != 3.0 {
		t.Fatalf("shared = %v", shared)
	}
	// Every group is listed; causes most addresses first.
	collisions := body["collisions"].([]any)
	if len(collisions) != len(groups) {
		t.Fatalf("collisions = %v", collisions)
	}
	c0 := collisions[0].(map[string]any)
	causes := c0["causes"].([]any)
	first := causes[0].(map[string]any)
	if c0["name"] != groups[0].Name || len(causes) != 2 || first["domain"] != "devvit.net" || first["kind"] != "other" ||
		first["addresses"] != 3.0 || first["last_seen"] != t0.UTC().Format(time.RFC3339) || causes[1].(map[string]any)["domain"] != "" {
		t.Fatalf("collisions[0] = %v", c0)
	}
	if other := collisions[1].(map[string]any)["causes"].([]any); len(other) != 0 {
		t.Fatalf("collisions[1] = %v", collisions[1])
	}
}

func TestGroupMode(t *testing.T) {
	h, _ := newHandler(t)
	w, out := do(t, h, req{method: "GET", path: "/api/groups/1"})
	if w.Code != 200 || out["mode"] != "shadow" {
		t.Fatalf("get = %d %v", w.Code, out)
	}
	var g groupDTO
	_ = json.Unmarshal(w.Body.Bytes(), &g)
	in := groupInput{Name: g.Name, Domains: g.Domains, Detection: g.Detection, Quota: g.Quota, Mode: "enforce"}
	body, _ := json.Marshal(in)
	if w, out := do(t, h, req{method: "PUT", path: "/api/groups/1", body: string(body)}); w.Code != 200 || out["mode"] != "enforce" {
		t.Fatalf("enforce = %d %v", w.Code, out)
	}
	in.Mode = "block"
	body, _ = json.Marshal(in)
	if w, out := do(t, h, req{method: "PUT", path: "/api/groups/1", body: string(body)}); w.Code != 400 ||
		out["error"].(map[string]any)["fields"].(map[string]any)["mode"] == nil {
		t.Fatalf("bad mode = %d %v", w.Code, out)
	}
	// An omitted mode is shadow.
	in.Mode = ""
	body, _ = json.Marshal(in)
	if w, out := do(t, h, req{method: "PUT", path: "/api/groups/1", body: string(body)}); w.Code != 200 || out["mode"] != "shadow" {
		t.Fatalf("omitted mode = %d %v", w.Code, out)
	}
}

// blockedSam adds a person who used 40 minutes of the enforced group 1 (30
// a day), the last of them a minute before t0.
func blockedSam(t *testing.T, s *store.Store) domain.Person {
	t.Helper()
	ctx := context.Background()
	p, _ := s.CreatePerson(ctx, "Sam", t0)
	key := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}
	if _, err := s.ClaimDevice(ctx, store.Claim{Key: key, IP: netip.MustParseAddr(phoneIP), Person: p.ID, At: t0.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	g, _ := s.GetGroup(ctx, 1)
	g.Mode = domain.ModeEnforce
	if err := s.UpdateGroup(ctx, g, t0); err != nil {
		t.Fatal(err)
	}
	m := domain.MinuteOf(t0)
	var usage []domain.UsageDelta
	for i := range 40 {
		usage = append(usage, domain.UsageDelta{Device: key, Group: 1, Minute: m - 40 + domain.Minute(i), Bytes: 400_000})
	}
	if err := s.CommitPoll(ctx, store.PollCommit{Sightings: []domain.DeviceSighting{{Key: key, IP: netip.MustParseAddr(phoneIP), At: t0}}, Usage: usage}); err != nil {
		t.Fatal(err)
	}
	if err := ledger.New(s, time.UTC).Recompute(ctx, domain.MinuteRange{From: m - 120, To: m + 1}, m); err != nil {
		t.Fatal(err)
	}
	return p
}

// After a win the page gets the raised allowance, no block, and the record
// of a block that ended; nothing says when the minutes would end.
func TestTodayAfterAWin(t *testing.T) {
	h, s := newHandler(t)
	ctx := context.Background()
	p := blockedSam(t, s)
	group := domain.GroupID(1)
	r := domain.GameRound{
		ID: "a1", Person: p.ID, Group: &group, Game: "flags", Status: domain.RoundActive, Rewarded: true,
		StartedAt: t0, ExpiresAt: t0.Add(time.Hour), AskedAt: t0, Seq: 1, State: []byte("{}"),
	}
	if err := s.CreateRound(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.Status, r.FinishedAt = domain.RoundWon, t0
	if ok, err := s.SaveAnswer(ctx, store.AnswerCommit{
		Round: r, PrevSeq: 1, Fact: domain.FactStat{Game: "flags", Fact: "FR", LastAt: t0},
		Grant: &domain.Grant{Person: p.ID, Group: group, RoundID: r.ID, CreatedAt: t0, Minutes: 4},
	}); err != nil || !ok {
		t.Fatalf("grant: %v %v", ok, err)
	}
	m := domain.MinuteOf(t0)
	if err := ledger.New(s, time.UTC).Recompute(ctx, domain.MinuteRange{From: m, To: m + 1}, m); err != nil {
		t.Fatal(err)
	}
	w, today := do(t, h, req{method: "GET", path: fmt.Sprintf("/api/today?person=%d", p.ID)})
	g := today["groups"].([]any)[0].(map[string]any)
	q := g["quota"].(map[string]any)
	for k, v := range map[string]any{
		"limit_min": 30.0, "earned_min": 4.0, "allowance_min": 34.0, "used_min": 30.0, "remaining_min": 4.0,
		"limit_used": true, "would_block": false, "blocked_until": nil,
	} {
		if q[k] != v {
			t.Errorf("%s = %v, want %v", k, q[k], v)
		}
	}
	blocks := g["would_be_blocks"].([]any)
	if w.Code != 200 || g["charged_min"] != 40.0 || g["enforcement"] != nil || len(blocks) != 1 ||
		blocks[0].(map[string]any)["end"] != t0.UTC().Format(time.RFC3339) {
		t.Fatalf("today = %d %v", w.Code, g)
	}
	_, ov := do(t, h, req{method: "GET", path: fmt.Sprintf("/api/games?person=%d&group=1", p.ID)})
	if e := ov["eligibility"].(map[string]any); e["rewardable"] != true || e["rounds_today"] != 1.0 || e["blocked_until"] != nil {
		t.Fatalf("eligibility = %v", e)
	}
}

// A blocked person has no endpoint to lift the block with: the former
// unblock route is an ordinary unknown one, also for an admin.
func TestNoUnblockEndpoint(t *testing.T) {
	h, s := newHandlerWith(t, []string{"alex"})
	ctx := context.Background()
	p := blockedSam(t, s)
	todayPath := fmt.Sprintf("/api/today?person=%d", p.ID)
	w, today := do(t, h, req{method: "GET", path: todayPath})
	groups := today["groups"].([]any)
	group := groups[0].(map[string]any)
	if w.Code != 200 || group["mode"] != "enforce" || group["enforcement"] != nil || group["quota"].(map[string]any)["would_block"] != true {
		t.Fatalf("today = %d %v", w.Code, today)
	}
	before := w.Body.String()

	body := fmt.Sprintf(`{"person_id":%d,"group_id":1}`, p.ID)
	w, out := do(t, h, req{method: "POST", path: "/api/unblocks", body: body})
	if w.Code != 404 || out["error"].(map[string]any)["code"] != "not_found" {
		t.Fatalf("unblock = %d %s", w.Code, w.Body)
	}
	if w, _ := do(t, h, req{method: "GET", path: todayPath}); w.Body.String() != before {
		t.Fatalf("today changed: %s", w.Body)
	}
	if grants, err := s.GrantsSince(ctx, time.Unix(0, 0)); err != nil || len(grants) != 0 {
		t.Fatalf("grants = %+v %v", grants, err)
	}

	w, col := do(t, h, req{method: "GET", path: "/api/collector"})
	enf := col["enforcement"].(map[string]any)
	if w.Code != 200 || enf["state"] != "ok" || enf["lan_elements"] != 2.0 || enf["min_sightings"] != 3.0 {
		t.Fatalf("collector = %d %v", w.Code, col)
	}
}

func TestOnlyAdminsChangeThings(t *testing.T) {
	h, _ := newHandlerWith(t, []string{"owner"})
	viewer := map[string]string{"Remote-User": "alex"}
	admin := map[string]string{"Remote-User": "owner"}
	if w, me := do(t, h, req{method: "GET", path: "/api/me", headers: viewer}); w.Code != 200 || me["admin"] != false {
		t.Fatalf("viewer me = %d %v", w.Code, me)
	}
	if w, me := do(t, h, req{method: "GET", path: "/api/me", headers: admin}); w.Code != 200 || me["admin"] != true {
		t.Fatalf("admin me = %d %v", w.Code, me)
	}
	if w, _ := do(t, h, req{method: "GET", path: "/api/groups", headers: viewer}); w.Code != 200 {
		t.Fatalf("viewer read = %d", w.Code)
	}
	for _, rq := range []req{
		{method: "POST", path: "/api/people", body: `{"name":"Kim"}`},
		{method: "PATCH", path: "/api/devices/1", body: `{"label":"x","person_id":null}`},
		{method: "PUT", path: "/api/devices/1/ignored", body: `{"ignored":true}`},
		{method: "DELETE", path: "/api/devices/1/recognition"},
		{method: "POST", path: "/api/devices/claim", body: `{"person_id":1,"label":""}`},
		{method: "POST", path: "/api/groups", body: `{}`},
		{method: "PUT", path: "/api/groups/1", body: `{}`},
	} {
		rq.headers = viewer
		if w, _ := do(t, h, rq); w.Code != 403 {
			t.Errorf("viewer %s %s = %d, want 403", rq.method, rq.path, w.Code)
		}
	}
	if w, _ := do(t, h, req{method: "POST", path: "/api/people", body: `{"name":"Kim"}`, headers: admin}); w.Code != 201 {
		t.Fatalf("admin create = %d", w.Code)
	}
}

func TestNotThisDevice(t *testing.T) {
	h, s := newHandler(t)
	ctx := context.Background()
	p, _ := s.CreatePerson(ctx, "Sam", t0)
	ip := netip.MustParseAddr(phoneIP)
	old, err := s.ClaimDevice(ctx, store.Claim{Key: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}, IP: ip, Person: p.ID, Label: "Laptop", At: t0})
	if err != nil {
		t.Fatal(err)
	}
	key := domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:02"}
	if err := s.CommitPoll(ctx, store.PollCommit{Sightings: []domain.DeviceSighting{{Key: key, IP: ip, At: t0}}}); err != nil {
		t.Fatal(err)
	}
	d, _ := s.DeviceByKey(ctx, key)
	if err := s.LearnDevice(ctx, d.ID, "Zephyr", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.RecogniseDevice(ctx, d.ID, t0, func([]domain.Device) (domain.DeviceID, bool) { return old.ID, true }); !ok || err != nil {
		t.Fatal(ok, err)
	}
	w, _ := do(t, h, req{method: "GET", path: "/api/devices"})
	var list []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list) != 2 {
		t.Fatalf("list = %s %v", w.Body, err)
	}
	for _, item := range list {
		if item["id"] == float64(old.ID) {
			if item["recognised"] != nil || item["learned_name"] != "" {
				t.Fatalf("claimed device = %v", item)
			}
			continue
		}
		r, _ := item["recognised"].(map[string]any)
		if r["device_id"] != float64(old.ID) || r["at"] != "2026-12-21T18:30:00Z" || item["learned_name"] != "Zephyr" {
			t.Fatalf("recognised device = %v", item)
		}
	}
	path := fmt.Sprintf("/api/devices/%d/recognition", d.ID)
	if w, _ := do(t, h, req{method: "DELETE", path: path, headers: map[string]string{"Sec-Fetch-Site": "cross-site"}}); w.Code != 403 {
		t.Fatalf("cross-site = %d", w.Code)
	}
	if w, out := do(t, h, req{method: "DELETE", path: path}); w.Code != 200 || out["person_id"] != nil || out["recognised"] != nil {
		t.Fatalf("reject = %d %v", w.Code, out)
	}
	if w, _ := do(t, h, req{method: "DELETE", path: path}); w.Code != 409 {
		t.Fatalf("reject again = %d", w.Code)
	}
	if w, _ := do(t, h, req{method: "DELETE", path: "/api/devices/99/recognition"}); w.Code != 404 {
		t.Fatalf("missing device = %d", w.Code)
	}
}

func TestGameEndpoints(t *testing.T) {
	h, s := newHandlerWith(t, []string{"owner"})
	ctx := context.Background()
	p, _ := s.CreatePerson(ctx, "Sam", t0)
	viewer := map[string]string{"Remote-User": "sam"} // not an admin: may still play
	w, st := do(t, h, req{method: "GET", path: fmt.Sprintf("/api/games/multiplication?person=%d&group=1", p.ID), headers: viewer})
	el := st["eligibility"].(map[string]any)
	if w.Code != 200 || el["rewardable"] != false || el["reason"] != "shadow" || len(st["mastery"].([]any)) != 77 || st["active"] != nil {
		t.Fatalf("status = %d %v", w.Code, st)
	}
	w, round := do(t, h, req{method: "POST", path: "/api/games/multiplication/rounds", body: fmt.Sprintf(`{"person_id":%d,"group_id":1}`, p.ID), headers: viewer})
	if w.Code != 200 || round["rewarded"] != false || round["seq"] != 1.0 || round["prompt"] == "" {
		t.Fatalf("start = %d %v", w.Code, round)
	}
	if strings.Contains(w.Body.String(), `"answer"`) || strings.Contains(w.Body.String(), "items") {
		t.Fatalf("the round leaks its answers: %s", w.Body)
	}
	id := round["id"].(string)
	path := "/api/games/rounds/" + id + "/answers"
	if w, _ := do(t, h, req{method: "POST", path: path, body: `{"seq":1,"answer":"x"}`, headers: viewer}); w.Code != 400 {
		t.Fatalf("garbage = %d", w.Code)
	}
	if w, _ := do(t, h, req{method: "POST", path: path, body: `{"seq":5,"answer":"12"}`, headers: viewer}); w.Code != 409 {
		t.Fatalf("stale = %d", w.Code)
	}
	if w, _ := do(t, h, req{method: "POST", path: path, body: `{"seq":1,"answer":"12","won":true}`, headers: viewer}); w.Code != 400 {
		t.Fatalf("a client-claimed win = %d", w.Code)
	}
	w, res := do(t, h, req{method: "POST", path: path, body: `{"seq":1,"answer":"0"}`, headers: viewer})
	if w.Code != 200 || res["correct"] != false || len(res["expected"].(string)) == 0 || res["won"] != false ||
		res["round"].(map[string]any)["retry"] != 1.0 {
		t.Fatalf("wrong answer = %d %v", w.Code, res)
	}
	if w, _ := do(t, h, req{method: "POST", path: "/api/games/rounds/nope/answers", body: `{"seq":1,"answer":"1"}`, headers: viewer}); w.Code != 404 {
		t.Fatalf("bad id = %d", w.Code)
	}
	if w, _ := do(t, h, req{method: "POST", path: "/api/games/rounds/" + id + "/abandon", body: `{}`, headers: viewer}); w.Code != 200 {
		t.Fatalf("abandon = %d", w.Code)
	}
	if w, _ := do(t, h, req{method: "GET", path: "/api/games/chess?person=1"}); w.Code != 404 {
		t.Fatalf("unknown game = %d", w.Code)
	}
	w, today := do(t, h, req{method: "GET", path: fmt.Sprintf("/api/today?person=%d", p.ID)})
	g := today["groups"].([]any)[0].(map[string]any)
	if w.Code != 200 || g["quota"].(map[string]any)["earned_min"] != 0.0 || g["reward"].(map[string]any)["minutes"] != 5.0 {
		t.Fatalf("today = %d %v", w.Code, g)
	}
}

func TestGamesOverview(t *testing.T) {
	h, s := newHandler(t)
	p, _ := s.CreatePerson(context.Background(), "Sam", t0)
	w, ov := do(t, h, req{method: "GET", path: fmt.Sprintf("/api/games?person=%d&group=1", p.ID)})
	if w.Code != 200 || ov["active"] != nil || ov["eligibility"].(map[string]any)["reason"] != "shadow" {
		t.Fatalf("overview = %d %v", w.Code, ov)
	}
	games := ov["games"].([]any)
	want := map[string]any{"name": "flags", "total": 195.0, "new": 195.0, "learning": 0.0, "good": 0.0, "mastered": 0.0}
	if len(games) != 4 || !maps.Equal(games[1].(map[string]any), want) {
		t.Fatalf("games = %v", games)
	}
	if w, _ := do(t, h, req{method: "GET", path: "/api/games"}); w.Code != 400 {
		t.Fatalf("without a person = %d", w.Code)
	}
}

func TestFlagRound(t *testing.T) {
	h, s := newHandler(t)
	p, _ := s.CreatePerson(context.Background(), "Sam", t0)
	start := func(name string) map[string]any {
		t.Helper()
		w, round := do(t, h, req{method: "POST", path: "/api/games/" + name + "/rounds", body: fmt.Sprintf(`{"person_id":%d}`, p.ID)})
		if w.Code != 200 {
			t.Fatalf("start %s = %d %s", name, w.Code, w.Body)
		}
		return round
	}
	round := start("flags")
	base := "/api/games/rounds/" + round["id"].(string)
	options := round["options"].([]any)
	if round["question_game"] != "flags" || round["kind"] != "choice" || len(options) != 4 || round["image"] != base+"/questions/1/image" {
		t.Fatalf("round = %v", round)
	}

	w, _ := do(t, h, req{method: "GET", path: round["image"].(string)})
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(w.Body.String(), "<svg") {
		t.Fatalf("image = %d %v", w.Code, w.Header())
	}
	if csp := w.Header().Values("Content-Security-Policy"); len(csp) != 1 || !strings.Contains(csp[0], "default-src 'none'") || !strings.Contains(csp[0], "sandbox") {
		t.Fatalf("policy = %q", csp)
	}
	for _, o := range options {
		if all := fmt.Sprint(w.Header()) + w.Body.String(); strings.Contains(all, o.(string)) {
			t.Fatalf("the image response names %s", o)
		}
	}
	for _, path := range []string{"/questions/2/image", "/questions/0/image", "/questions/x/image", "/questions/99999999999999999999/image"} {
		if w, _ := do(t, h, req{method: "GET", path: base + path}); w.Code != 404 {
			t.Fatalf("%s = %d", path, w.Code)
		}
	}
	if w, _ := do(t, h, req{method: "GET", path: "/api/games/rounds/nope/questions/1/image"}); w.Code != 404 {
		t.Fatalf("bad id = %d", w.Code)
	}

	w, res := do(t, h, req{method: "POST", path: base + "/answers", body: `{"seq":1,"answer":"Atlantis"}`})
	if w.Code != 400 || res["error"].(map[string]any)["fields"].(map[string]any)["answer"] == nil {
		t.Fatalf("no option = %d %v", w.Code, res)
	}
	w, res = do(t, h, req{method: "POST", path: base + "/answers", body: fmt.Sprintf(`{"seq":1,"answer":%q}`, options[0])})
	if w.Code != 200 || !slices.Contains(options, res["expected"]) || res["round"].(map[string]any)["seq"] != 2.0 {
		t.Fatalf("answer = %d %v", w.Code, res)
	}
	if w, _ := do(t, h, req{method: "GET", path: round["image"].(string)}); w.Code != 404 {
		t.Fatalf("image of an answered question = %d", w.Code)
	}

	// Another game ends this round and has no images.
	other := start("multiplication")
	if other["kind"] != "number" || other["image"] != nil || len(other["options"].([]any)) != 0 {
		t.Fatalf("multiplication round = %v", other)
	}
	if w, _ := do(t, h, req{method: "GET", path: base + "/questions/2/image"}); w.Code != 404 {
		t.Fatalf("image of an abandoned round = %d", w.Code)
	}
}

func TestMasteryNamesTheFacts(t *testing.T) {
	h, s := newHandler(t)
	p, _ := s.CreatePerson(context.Background(), "Sam", t0)
	for name, want := range map[string]map[string]any{
		"multiplication": {"fact": "3x3", "label": "3 × 3", "answer": "9", "region": ""},
		"flags":          {"fact": "AF", "label": "Afghanistan", "answer": "Afghanistan", "region": "Asia"},
		"capitals":       {"fact": "AF", "label": "Afghanistan", "answer": "Kabul", "region": "Asia"},
	} {
		_, st := do(t, h, req{method: "GET", path: fmt.Sprintf("/api/games/%s?person=%d", name, p.ID)})
		cell := st["mastery"].([]any)[0].(map[string]any)
		for k, v := range want {
			if cell[k] != v {
				t.Errorf("%s: %s = %v, want %v", name, k, cell[k], v)
			}
		}
	}
	if _, st := do(t, h, req{method: "GET", path: fmt.Sprintf("/api/games/mixed?person=%d", p.ID)}); st["mastery"] == nil || len(st["mastery"].([]any)) != 0 {
		t.Errorf("mixed mastery = %v, want an empty list", st["mastery"])
	}
}

func TestClockAndScore(t *testing.T) {
	h, s := newHandler(t)
	p, _ := s.CreatePerson(context.Background(), "Sam", t0)
	body := fmt.Sprintf(`{"person_id":%d,"group_id":1}`, p.ID)
	has := func(got map[string]any, want map[string]any) {
		t.Helper()
		for k, v := range want {
			if g, ok := got[k]; !ok || g != v {
				t.Fatalf("%s = %v, want %v in %v", k, g, v, got)
			}
		}
	}
	_, round := do(t, h, req{method: "POST", path: "/api/games/multiplication/rounds", body: body})
	has(round, map[string]any{
		"stage": 1.0, "stages": 3.0, "stage_total": 6.0, "stage_correct": 0.0, "total": 18.0,
		"limit_ms": 8000.0, "full_speed_ms": 5000.0, "remaining_ms": nil, "score": 0.0, "max_score": 1800.0,
	})
	base := "/api/games/rounds/" + round["id"].(string)
	for range 2 {
		w, started := do(t, h, req{method: "POST", path: base + "/questions/1/start"})
		if w.Code != 200 {
			t.Fatalf("start = %d %s", w.Code, w.Body)
		}
		has(started, map[string]any{"id": round["id"], "remaining_ms": 8000.0})
	}
	if w, _ := do(t, h, req{method: "POST", path: base + "/questions/2/start"}); w.Code != 409 {
		t.Fatalf("start of another question = %d", w.Code)
	}
	if w, _ := do(t, h, req{method: "POST", path: "/api/games/rounds/nope/questions/1/start"}); w.Code != 404 {
		t.Fatalf("start of an unknown round = %d", w.Code)
	}

	var a, b int
	if _, err := fmt.Sscanf(round["prompt"].(string), "%d × %d", &a, &b); err != nil {
		t.Fatal(err)
	}
	_, res := do(t, h, req{method: "POST", path: base + "/answers", body: fmt.Sprintf(`{"seq":1,"answer":"%d"}`, a*b)})
	has(res, map[string]any{"correct": true, "points": 100.0, "speed_points": 50.0, "timed_out": false, "result": nil, "won": false})
	has(res["round"].(map[string]any), map[string]any{"score": 100.0, "stage_correct": 1.0, "correct": 1.0})
	_, res = do(t, h, req{method: "POST", path: base + "/answers", body: `{"seq":2,"answer":"","timed_out":true}`})
	has(res, map[string]any{"correct": false, "points": 0.0, "speed_points": 0.0, "timed_out": true})

	// Finish the game: the missed question comes back without a clock.
	seq, returned := 3, false
	for res["won"] != true {
		now := res["round"].(map[string]any)
		if now["limit_ms"] == nil {
			returned = true
			has(now, map[string]any{"full_speed_ms": nil, "remaining_ms": nil})
		}
		_, _ = fmt.Sscanf(now["prompt"].(string), "%d × %d", &a, &b)
		_, res = do(t, h, req{method: "POST", path: base + "/answers", body: fmt.Sprintf(`{"seq":%d,"answer":"%d"}`, seq, a*b)})
		seq++
	}
	if !returned {
		t.Fatal("the missed question did not come back")
	}
	has(res["result"].(map[string]any), map[string]any{"score": 1700.0, "max_score": 1800.0, "stars": 5.0, "max_stars": 5.0, "earned_min": 0.0})
	has(res["round"].(map[string]any), map[string]any{"status": "won", "stage": 3.0, "limit_ms": nil, "full_speed_ms": nil, "remaining_ms": nil, "score": 1700.0})

	_, flags := do(t, h, req{method: "POST", path: "/api/games/flags/rounds", body: body})
	has(flags, map[string]any{"limit_ms": 7000.0, "full_speed_ms": 0.0})
	_, ov := do(t, h, req{method: "GET", path: fmt.Sprintf("/api/games?person=%d&group=1", p.ID)})
	steps := ov["eligibility"].(map[string]any)["stars"].([]any)
	if len(steps) != 5 {
		t.Fatalf("stars = %v", steps)
	}
	has(steps[3].(map[string]any), map[string]any{"stars": 4.0, "min_percent": 70.0, "minutes": 4.0})
}
