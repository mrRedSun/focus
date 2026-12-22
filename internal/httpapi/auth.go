package httpapi

import (
	"context"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"unicode"

	"github.com/mrRedSun/focus/internal/netdata"
)

// Identity is the authenticated viewer, as asserted by the trusted proxy.
type Identity struct {
	User string
	// ClientIP is the viewer's address as the trusted proxy determined it
	// (X-Real-Ip, else X-Forwarded-For); invalid when the proxy did not send
	// one.
	ClientIP netip.Addr
	// Admin may change settings, devices and blocks (see Options.AdminUsers).
	Admin bool
}

type identityKey struct{}

func identityFrom(ctx context.Context) Identity {
	id, _ := ctx.Value(identityKey{}).(Identity)
	return id
}

const maxUserLen = 128

// requireProxy admits a request only when the TCP peer is a trusted proxy
// and it names a user in Remote-User. Everything else gets 401: the
// dashboard is only reachable through the forward-auth proxy.
func requireProxy(trusted []netip.Prefix, admins []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || !netdata.InNets(trusted, peer.Addr().Unmap()) {
			writeError(w, r, errUnauthenticated)
			return
		}
		user := strings.TrimSpace(r.Header.Get("Remote-User"))
		if !validUser(user) {
			writeError(w, r, errUnauthenticated)
			return
		}
		id := Identity{User: user, ClientIP: clientIP(r.Header, trusted), Admin: len(admins) == 0 || slices.Contains(admins, user)}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, id)))
	})
}

// adminOnly refuses a request from a user who is not an admin.
func adminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !identityFrom(r.Context()).Admin {
			writeError(w, r, errNotAdmin)
			return
		}
		next(w, r)
	}
}

func validUser(u string) bool {
	if u == "" || len(u) > maxUserLen {
		return false
	}
	for _, r := range u {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// clientIP returns the viewer's address from the headers of a request whose
// TCP peer is a trusted proxy (requireProxy rejects every other peer).
//
// X-Real-Ip comes first: it is the client the proxy determined, which is
// right when the proxy itself trusts a CDN's forwarded headers (the
// rightmost X-Forwarded-For entry is then the CDN edge). An X-Real-Ip that is
// itself a trusted proxy says nothing about the client and falls back to
// X-Forwarded-For; one that is unparsable, or sent more than once, makes the
// address unknown rather than guessed.
func clientIP(h http.Header, trusted []netip.Prefix) netip.Addr {
	switch real := h.Values("X-Real-Ip"); len(real) {
	case 0:
	case 1:
		addr, err := netip.ParseAddr(strings.TrimSpace(real[0]))
		if err != nil {
			return netip.Addr{}
		}
		if addr = addr.Unmap(); !netdata.InNets(trusted, addr) {
			return addr
		}
	default:
		return netip.Addr{}
	}
	return forwardedFor(h.Values("X-Forwarded-For"), trusted)
}

// forwardedFor walks X-Forwarded-For from the right, skipping trusted
// proxies, and returns the first other address. Anything unparsable on the
// way makes the address unknown rather than guessed.
func forwardedFor(headers []string, trusted []netip.Prefix) netip.Addr {
	var hops []string
	for _, h := range headers {
		hops = append(hops, strings.Split(h, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return netip.Addr{}
		}
		addr = addr.Unmap()
		if !netdata.InNets(trusted, addr) {
			return addr
		}
	}
	return netip.Addr{}
}
