package mdns

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

var loopback = netip.MustParseAddr("127.0.0.1")

// device answers each query on a local socket with what respond returns.
func device(t *testing.T, respond func(n int, q dnsmessage.Message) [][]byte) (*Prober, *atomic.Int32) {
	t.Helper()
	conn, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback, 0)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	var queries atomic.Int32
	go func() {
		buf := make([]byte, maxPacket)
		for {
			n, peer, err := conn.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			var q dnsmessage.Message
			if q.Unpack(buf[:n]) != nil {
				continue
			}
			for _, b := range respond(int(queries.Add(1)), q) {
				_, _ = conn.WriteToUDPAddrPort(b, peer)
			}
		}
	}()
	return &Prober{port: conn.LocalAddr().(*net.UDPAddr).AddrPort().Port(), timeout: 100 * time.Millisecond}, &queries
}

func answerTo(q dnsmessage.Message, host string) []byte {
	m := dnsmessage.Message{
		Header: dnsmessage.Header{ID: q.ID, Response: true}, Questions: q.Questions,
		Answers: []dnsmessage.Resource{ptr(q.Questions[0].Name.String(), host)},
	}
	b, _ := m.Pack()
	return b
}

func TestProbe(t *testing.T) {
	garbage := []byte("not dns")
	tests := []struct {
		name    string
		respond func(n int, q dnsmessage.Message) [][]byte
		want    string
		queries int32
	}{
		{"answers", func(_ int, q dnsmessage.Message) [][]byte { return [][]byte{answerTo(q, "zephyr.local.")} }, "zephyr", 1},
		{"answers the retry", func(n int, q dnsmessage.Message) [][]byte {
			if n == 1 {
				return nil
			}
			return [][]byte{answerTo(q, "zephyr.local.")}
		}, "zephyr", 2},
		{"garbage before the answer", func(_ int, q dnsmessage.Message) [][]byte {
			return [][]byte{garbage, make([]byte, maxPacket+100), answerTo(q, "zephyr.local.")}
		}, "zephyr", 1},
		{"silent", func(int, dnsmessage.Message) [][]byte { return nil }, "", 2},
		{"only garbage", func(int, dnsmessage.Message) [][]byte { return [][]byte{garbage} }, "", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, queries := device(t, tt.respond)
			got, err := p.Probe(context.Background(), loopback)
			if got.Name != tt.want || errors.Is(err, ErrNoAnswer) != (tt.want == "") {
				t.Fatalf("got %+v, %v", got, err)
			}
			if n := queries.Load(); n != tt.queries {
				t.Fatalf("%d queries, want %d", n, tt.queries)
			}
		})
	}
}

// TestProbeIgnoresOtherSenders: a valid reply from any other port must not
// count.
func TestProbeIgnoresOtherSenders(t *testing.T) {
	other, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback, 0)))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	queried, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback, 0)))
	if err != nil {
		t.Fatal(err)
	}
	defer queried.Close()
	go func() {
		buf := make([]byte, maxPacket)
		for {
			n, peer, err := queried.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			var q dnsmessage.Message
			if q.Unpack(buf[:n]) == nil {
				_, _ = other.WriteToUDPAddrPort(answerTo(q, "impostor.local."), peer)
			}
		}
	}()
	p := &Prober{port: queried.LocalAddr().(*net.UDPAddr).AddrPort().Port(), timeout: 50 * time.Millisecond}
	if got, err := p.Probe(context.Background(), loopback); !errors.Is(err, ErrNoAnswer) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestProbeStopsWithTheContext(t *testing.T) {
	p, _ := device(t, func(int, dnsmessage.Message) [][]byte { return nil })
	p.timeout = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := p.Probe(ctx, loopback); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %s", d)
	}
}

func TestProbeWantsIPv4(t *testing.T) {
	if _, err := NewProber().Probe(context.Background(), netip.MustParseAddr("2001:db8::1")); err == nil {
		t.Fatal("accepted an IPv6 address")
	}
}
