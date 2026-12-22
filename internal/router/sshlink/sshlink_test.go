package sshlink

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/mrRedSun/focus/internal/router"
)

const frame = "@@focus-snapshot 1\n@@now 1766305563\n@@leases\n@@arp\n@@conntrack\n@@querylog current 9 3 0 3\nab\n\n@@end\n"

func signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// server is a minimal SSH server that answers exec requests.
type server struct {
	t        *testing.T
	ln       net.Listener
	host     ssh.Signer
	conns    atomic.Int32
	mu       sync.Mutex
	commands []string
	stdins   []string
	live     []net.Conn
	respond  func(cmd string) (stdout, stderr string, status uint32)
}

func newServer(t *testing.T, client ssh.PublicKey) *server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &server{t: t, ln: ln, host: signer(t), respond: func(string) (string, string, uint32) { return frame, "", 0 }}
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if bytes.Equal(key.Marshal(), client.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("unknown key")
		},
	}
	cfg.AddHostKey(s.host)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.live = append(s.live, conn)
			s.mu.Unlock()
			go s.handle(conn, cfg)
		}
	}()
	t.Cleanup(func() { _ = ln.Close(); s.dropAll() })
	return s
}

func (s *server) handle(conn net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	s.conns.Add(1)
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		ch, creqs, err := nc.Accept()
		if err != nil {
			return
		}
		go func() {
			defer ch.Close()
			for req := range creqs {
				if req.Type != "exec" {
					_ = req.Reply(false, nil)
					continue
				}
				n := binary.BigEndian.Uint32(req.Payload)
				cmd := string(req.Payload[4 : 4+n])
				_ = req.Reply(true, nil)
				in, _ := io.ReadAll(ch) // the client always closes stdin
				s.mu.Lock()
				s.commands = append(s.commands, cmd)
				s.stdins = append(s.stdins, string(in))
				s.mu.Unlock()
				out, errOut, status := s.respond(cmd)
				_, _ = ch.Write([]byte(out))
				_, _ = ch.Stderr().Write([]byte(errOut))
				_, _ = ch.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, status))
				return
			}
		}()
	}
}

func (s *server) dropAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.live {
		_ = c.Close()
	}
	s.live = nil
}

func newLink(t *testing.T, s *server, client ssh.Signer, hostKey ssh.PublicKey) *Link {
	l := New(Config{Addr: s.ln.Addr().String(), User: "focus", Signer: client, HostKey: hostKey, Timeout: 5 * time.Second})
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func TestSnapshotReusesOneConnection(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	l := newLink(t, srv, client, srv.host.PublicKey())
	ctx := context.Background()

	snap, err := l.Snapshot(ctx, router.Cursor{Inode: 5, Offset: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Querylog) != 1 || string(snap.Querylog[0].Data) != "ab\n" {
		t.Fatalf("snapshot = %+v", snap)
	}
	if _, err := l.Snapshot(ctx, router.Cursor{}); err != nil {
		t.Fatal(err)
	}
	if n := srv.conns.Load(); n != 1 {
		t.Fatalf("connections = %d, want 1", n)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if strings.Join(srv.commands, "|") != "snapshot 5 10|snapshot 0 0" {
		t.Fatalf("commands = %v", srv.commands)
	}
}

func TestAgentErrorKeepsConnection(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	srv.respond = func(string) (string, string, uint32) { return "", "usage: focus-agent ...", 2 }
	l := newLink(t, srv, client, srv.host.PublicKey())
	_, err := l.Snapshot(context.Background(), router.Cursor{})
	if err == nil || !strings.Contains(err.Error(), "status 2") || !strings.Contains(err.Error(), "usage: focus-agent") {
		t.Fatalf("err = %v", err)
	}
	srv.respond = func(string) (string, string, uint32) { return frame, "", 0 }
	if _, err := l.Snapshot(context.Background(), router.Cursor{}); err != nil {
		t.Fatal(err)
	}
	if n := srv.conns.Load(); n != 1 {
		t.Fatalf("connections = %d, want 1", n)
	}
}

func TestMalformedFrameIsAnError(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	srv.respond = func(string) (string, string, uint32) { return "hello\n", "", 0 }
	l := newLink(t, srv, client, srv.host.PublicKey())
	if _, err := l.Snapshot(context.Background(), router.Cursor{}); !errors.Is(err, router.ErrFrame) {
		t.Fatalf("err = %v", err)
	}
}

func TestReconnectsAfterTheConnectionDrops(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	l := newLink(t, srv, client, srv.host.PublicKey())
	ctx := context.Background()
	if _, err := l.Snapshot(ctx, router.Cursor{}); err != nil {
		t.Fatal(err)
	}
	srv.dropAll()
	if _, err := l.Snapshot(ctx, router.Cursor{}); err != nil {
		t.Fatalf("snapshot after drop: %v", err)
	}
	if n := srv.conns.Load(); n != 2 {
		t.Fatalf("connections = %d, want 2", n)
	}
}

func TestWrongHostKeyFailsAndBacksOff(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	l := newLink(t, srv, client, signer(t).PublicKey())
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }

	if _, err := l.Snapshot(context.Background(), router.Cursor{}); err == nil || errors.Is(err, ErrBackoff) {
		t.Fatalf("first attempt: %v", err)
	}
	if _, err := l.Snapshot(context.Background(), router.Cursor{}); !errors.Is(err, ErrBackoff) {
		t.Fatalf("second attempt should back off: %v", err)
	}
	now = now.Add(backoffBase)
	if _, err := l.Snapshot(context.Background(), router.Cursor{}); err == nil || errors.Is(err, ErrBackoff) {
		t.Fatalf("third attempt should dial again: %v", err)
	}
	if l.failures != 2 || !l.nextAttempt.Equal(now.Add(2*backoffBase)) {
		t.Fatalf("failures %d next %v", l.failures, l.nextAttempt)
	}
}

func TestTimeout(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	srv.respond = func(string) (string, string, uint32) { <-release; return frame, "", 0 }
	l := newLink(t, srv, client, srv.host.PublicKey())
	l.cfg.Timeout = 200 * time.Millisecond
	start := time.Now()
	_, err := l.Snapshot(context.Background(), router.Cursor{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("timeout not enforced")
	}
	if l.client != nil {
		t.Fatal("connection kept after a timeout")
	}
}

func TestApplySendsTheStateOnStdin(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	srv.respond = func(cmd string) (string, string, uint32) {
		if cmd != "apply" {
			return "", "usage", 2
		}
		return "@@focus-apply 1\napplied 1 1\n", "", 0
	}
	l := newLink(t, srv, client, srv.host.PublicKey())
	res, err := l.Apply(context.Background(), []router.Element{
		{Tunnel: netip.MustParseAddr("10.99.0.2"), Dest: netip.MustParseAddr("203.0.113.10"), TTL: 90 * time.Second},
		{MAC: "02:00:00:00:00:0A", Dest: netip.MustParseAddr("203.0.113.10"), TTL: 2500 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res != (router.ApplyResult{LAN: 1, WG: 1}) {
		t.Fatalf("result = %+v", res)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	want := "focus-apply 1\nlan 02:00:00:00:00:0a 203.0.113.10 2\nwg 10.99.0.2 203.0.113.10 90\nend\n"
	if len(srv.stdins) != 1 || srv.stdins[0] != want {
		t.Fatalf("stdin = %q", srv.stdins)
	}
}

func TestApplyOnAnOldAgentIsUnsupported(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	srv.respond = func(cmd string) (string, string, uint32) {
		if strings.HasPrefix(cmd, "snapshot") {
			return frame, "", 0
		}
		return "", "usage: focus-agent snapshot <querylog-inode> <querylog-offset>", 2
	}
	l := newLink(t, srv, client, srv.host.PublicKey())
	if _, err := l.Apply(context.Background(), nil); !errors.Is(err, router.ErrUnsupported) {
		t.Fatalf("err = %v", err)
	}
	if _, err := l.Snapshot(context.Background(), router.Cursor{}); err != nil {
		t.Fatalf("snapshot after an unsupported apply: %v", err)
	}
}

func TestApplyReportsAgentErrors(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	srv.respond = func(string) (string, string, uint32) {
		return "", "focus-agent: nft failed: Error: Could not process rule", 4
	}
	l := newLink(t, srv, client, srv.host.PublicKey())
	_, err := l.Apply(context.Background(), nil)
	if err == nil || errors.Is(err, router.ErrUnsupported) || !strings.Contains(err.Error(), "nft failed") {
		t.Fatalf("err = %v", err)
	}
	srv.respond = func(string) (string, string, uint32) { return "garbage\n", "", 0 }
	if _, err := l.Apply(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "unexpected apply output") {
		t.Fatalf("err = %v", err)
	}
}

func TestApplyRefusesInvalidElementsWithoutCallingTheRouter(t *testing.T) {
	client := signer(t)
	srv := newServer(t, client.PublicKey())
	l := newLink(t, srv, client, srv.host.PublicKey())
	_, err := l.Apply(context.Background(), []router.Element{{MAC: "02:00:00:00:00:01", Dest: netip.MustParseAddr("10.0.0.1"), TTL: time.Minute}})
	if err == nil {
		t.Fatal("private destination accepted")
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.commands) != 0 {
		t.Fatalf("router called: %v", srv.commands)
	}
}
