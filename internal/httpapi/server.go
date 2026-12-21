// Package httpapi is the HTTP transport: routing, authentication, DTOs and
// the mapping of service errors to status codes.
package httpapi

import (
	"net/http"
	"net/netip"

	"github.com/mrRedSun/focus/internal/service"
)

// Services are the application services the handlers call.
type Services struct {
	People    *service.People
	Devices   *service.Devices
	Groups    *service.Groups
	Dashboard *service.Dashboard
	Status    *service.Status
}

// Options configure the transport.
type Options struct {
	// TrustedProxies may assert Remote-User and X-Forwarded-For.
	TrustedProxies []netip.Prefix
	// Timezone is reported to the dashboard for formatting times.
	Timezone string
	// UI serves the embedded dashboard for every non-API path.
	UI http.Handler
}

type api struct {
	svc Services
	tz  string
}

// New returns the HTTP handler. /healthz and /readyz are open; everything
// else requires the trusted proxy.
func New(svc Services, opt Options) http.Handler {
	a := &api{svc: svc, tz: opt.Timezone}

	app := http.NewServeMux()
	app.HandleFunc("GET /api/me", a.me)
	app.HandleFunc("GET /api/people", a.listPeople)
	app.HandleFunc("POST /api/people", a.createPerson)
	app.HandleFunc("GET /api/devices", a.listDevices)
	app.HandleFunc("PATCH /api/devices/{id}", a.updateDevice)
	app.HandleFunc("PUT /api/devices/{id}/ignored", a.setDeviceIgnored)
	app.HandleFunc("POST /api/devices/claim", a.claimDevice)
	app.HandleFunc("GET /api/groups", a.listGroups)
	app.HandleFunc("POST /api/groups", a.createGroup)
	app.HandleFunc("GET /api/groups/{id}", a.getGroup)
	app.HandleFunc("PUT /api/groups/{id}", a.updateGroup)
	app.HandleFunc("GET /api/today", a.today)
	app.HandleFunc("GET /api/history", a.history)
	app.HandleFunc("GET /api/collector", a.collector)
	app.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, errorBody{Error: errorDTO{Code: "not_found", Message: "no such endpoint"}})
	})
	if opt.UI != nil {
		app.Handle("/", opt.UI)
	}

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", a.healthz)
	root.HandleFunc("GET /readyz", a.readyz)
	root.Handle("/", requireProxy(opt.TrustedProxies, sameOriginWrites(app)))
	return securityHeaders(root)
}

func (a *api) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *api) readyz(w http.ResponseWriter, r *http.Request) {
	if err := a.svc.Status.Ready(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not ready", "reason": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}
