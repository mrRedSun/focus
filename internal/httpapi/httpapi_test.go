package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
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

type resolver struct{}

func (resolver) ResolveDevice(ip netip.Addr) (domain.DeviceKey, string, bool, error) {
	if ip == netip.MustParseAddr(phoneIP) {
		return domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}, "phone", true, nil
	}
	return domain.DeviceKey{}, "", false, nil
}

func newHandler(t *testing.T) (http.Handler, *store.Store) {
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
	svc := Services{
		People:    service.NewPeople(s, now),
		Devices:   service.NewDevices(s, resolver{}, []netip.Prefix{netip.MustParsePrefix("10.20.0.0/24")}, now),
		Groups:    service.NewGroups(s, now),
		Dashboard: service.NewDashboard(s, ledger.New(s, time.UTC), time.UTC, now),
		Status:    service.NewStatus(s, service.StatusSettings{PollInterval: time.Minute, SharedFallback: true}, now),
	}
	ui := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>ui</html>") })
	return New(svc, Options{TrustedProxies: trusted, Timezone: "UTC", UI: ui}), s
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
