package mdns

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"time"
)

const (
	port = 5353
	// attempts is the first query and one retry (Wi-Fi drops packets, and a
	// dozing phone wakes up on the first one).
	attempts = 2
	// attemptTimeout is generous for a LAN: devices answer in milliseconds.
	attemptTimeout = time.Second
	// maxReplies bounds the unusable packets read during one attempt.
	maxReplies = 8
)

// ErrNoAnswer means the device stayed silent (asleep, or it does not speak
// mDNS) or sent nothing usable. It is normal.
var ErrNoAnswer = errors.New("mdns: no answer")

// Prober asks devices for their name.
type Prober struct {
	port    uint16
	timeout time.Duration
}

// NewProber returns a prober.
func NewProber() *Prober { return &Prober{port: port, timeout: attemptTimeout} }

// Probe asks the device at ip who it is. It returns ErrNoAnswer when the
// device does not say, within about two seconds.
func (p *Prober) Probe(ctx context.Context, ip netip.Addr) (Identity, error) {
	if !ip.Is4() {
		return Identity{}, fmt.Errorf("mdns: %s is not an IPv4 address", ip)
	}
	// A connected socket: the kernel drops packets from any other address
	// or port.
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp4", netip.AddrPortFrom(ip, p.port).String())
	if err != nil {
		return Identity{}, fmt.Errorf("mdns: %w", err)
	}
	defer conn.Close()
	// Unblocks a read when ctx ends.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	id := uint16(1 + rand.IntN(1<<16-1)) // never 0, which means "no ID"
	query, err := buildQuery(id, ip)
	if err != nil {
		return Identity{}, fmt.Errorf("mdns: %w", err)
	}
	for range attempts {
		found, ok := p.attempt(conn, query, id, ip)
		if err := ctx.Err(); err != nil {
			return Identity{}, err
		}
		if ok {
			return found, nil
		}
	}
	return Identity{}, ErrNoAnswer
}

// attempt sends the query once and reads until a usable reply or the
// timeout. Socket errors (nothing listens there, no route) are silence.
func (p *Prober) attempt(conn net.Conn, query []byte, id uint16, ip netip.Addr) (Identity, bool) {
	if err := conn.SetDeadline(time.Now().Add(p.timeout)); err != nil {
		return Identity{}, false
	}
	if _, err := conn.Write(query); err != nil {
		return Identity{}, false
	}
	buf := make([]byte, maxPacket+1) // one more, to notice a longer packet
	for range maxReplies {
		n, err := conn.Read(buf)
		if err != nil {
			return Identity{}, false
		}
		if found, err := parseReply(buf[:n], id, ip); err == nil {
			return found, true
		}
	}
	return Identity{}, false
}
