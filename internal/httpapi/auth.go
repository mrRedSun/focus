package httpapi

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"unicode"

	"github.com/mrRedSun/focus/internal/netdata"
)

// Identity is the authenticated viewer, as asserted by the trusted proxy.
type Identity struct {
	User string
	// ClientIP is the viewer's address from X-Forwarded-For; invalid when
	// the proxy did not send one.
	ClientIP netip.Addr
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
func requireProxy(trusted []netip.Prefix, next http.Handler) http.Handler {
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
		id := Identity{User: user, ClientIP: clientIP(r.Header.Values("X-Forwarded-For"), trusted)}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, id)))
	})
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

// clientIP walks X-Forwarded-For from the right, skipping trusted proxies,
// and returns the first other address. Anything unparsable on the way
// makes the address unknown rather than guessed.
func clientIP(headers []string, trusted []netip.Prefix) netip.Addr {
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
