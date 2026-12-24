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
	Games     *service.Games
}

// Options configure the transport.
type Options struct {
	// TrustedProxies may assert Remote-User and X-Forwarded-For.
	TrustedProxies []netip.Prefix
	// AdminUsers may change people, devices and groups; empty
	// means every authenticated user may.
	AdminUsers []string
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
// else requires the trusted proxy, and changes require an admin.
func New(svc Services, opt Options) http.Handler {
	a := &api{svc: svc, tz: opt.Timezone}

	app := http.NewServeMux()
	app.HandleFunc("GET /api/me", a.me)
	app.HandleFunc("GET /api/people", a.listPeople)
	app.HandleFunc("POST /api/people", adminOnly(a.createPerson))
	app.HandleFunc("GET /api/devices", a.listDevices)
	app.HandleFunc("PATCH /api/devices/{id}", adminOnly(a.updateDevice))
	app.HandleFunc("PUT /api/devices/{id}/ignored", adminOnly(a.setDeviceIgnored))
	app.HandleFunc("DELETE /api/devices/{id}/recognition", adminOnly(a.rejectRecognition))
	app.HandleFunc("POST /api/devices/claim", adminOnly(a.claimDevice))
	app.HandleFunc("GET /api/groups", a.listGroups)
	app.HandleFunc("POST /api/groups", adminOnly(a.createGroup))
	app.HandleFunc("GET /api/groups/{id}", a.getGroup)
	app.HandleFunc("PUT /api/groups/{id}", adminOnly(a.updateGroup))
	app.HandleFunc("GET /api/today", a.today)
	app.HandleFunc("GET /api/history", a.history)
	app.HandleFunc("GET /api/collector", a.collector)
	// Anyone may play: the server decides every reward.
	app.HandleFunc("GET /api/games", a.gamesOverview)
	app.HandleFunc("GET /api/games/{game}", a.gameStatus)
	app.HandleFunc("POST /api/games/{game}/rounds", a.startRound)
	app.HandleFunc("GET /api/games/rounds/{id}/questions/{seq}/image", a.questionImage)
	app.HandleFunc("POST /api/games/rounds/{id}/questions/{seq}/start", a.startQuestion)
	app.HandleFunc("POST /api/games/rounds/{id}/answers", a.answerRound)
	app.HandleFunc("POST /api/games/rounds/{id}/abandon", a.abandonRound)
	app.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, errorBody{Error: errorDTO{Code: "not_found", Message: "no such endpoint"}})
	})
	if opt.UI != nil {
		app.Handle("/", opt.UI)
	}

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", a.healthz)
	root.HandleFunc("GET /readyz", a.readyz)
	root.Handle("/", requireProxy(opt.TrustedProxies, opt.AdminUsers, sameOriginWrites(app)))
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
