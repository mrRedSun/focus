// Package sshlink implements router.Link and router.Enforcer over one
// long-lived SSH connection. Each call opens a new session (channel) on the
// same connection, so there is no handshake per poll. The server uses one
// Link for snapshots and another for applies, so a slow or failing apply
// never delays or drops the snapshot connection.
package sshlink

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/mrRedSun/focus/internal/router"
)

// MaxOutput bounds a snapshot: 8 MiB of query log plus the other sections.
const MaxOutput = 24 << 20

// maxApplyOutput bounds the agent's apply confirmation.
const maxApplyOutput = 4096

// usageStatus is the agent's exit status for an unknown command, which is
// how an agent from before enforcement answers "apply".
const usageStatus = 2

// Backoff limits for reconnecting.
const (
	backoffBase = 2 * time.Second
	backoffMax  = 5 * time.Minute
)

// ErrBackoff is returned while waiting before the next connection attempt.
var ErrBackoff = errors.New("waiting before reconnecting to the router")

// Config is what the link needs.
type Config struct {
	Addr    string // host:port
	User    string
	Signer  ssh.Signer
	HostKey ssh.PublicKey
	// Timeout bounds the connection handshake and each snapshot.
	Timeout time.Duration
}

// LoadSigner reads an unencrypted private key file.
func LoadSigner(path string) (ssh.Signer, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read router key: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(raw)
	if err != nil {
		return nil, fmt.Errorf("parse router key %s: %w", path, err)
	}
	return signer, nil
}

// Link is a router.Link over SSH. It is safe for concurrent use; calls are
// serialised.
type Link struct {
	cfg Config
	now func() time.Time

	mu          sync.Mutex
	client      *ssh.Client
	failures    int
	nextAttempt time.Time
}

// New returns a link; it connects on the first snapshot.
func New(cfg Config) *Link { return &Link{cfg: cfg, now: time.Now} }

// Snapshot runs "snapshot <inode> <offset>" and parses the frame.
func (l *Link) Snapshot(ctx context.Context, cursor router.Cursor) (router.Snapshot, error) {
	cmd := "snapshot " + strconv.FormatUint(cursor.Inode, 10) + " " + strconv.FormatInt(cursor.Offset, 10)
	out, err := l.call(ctx, cmd, nil, MaxOutput)
	if err != nil {
		return router.Snapshot{}, err
	}
	return router.ParseFrame(out)
}

// Apply sends the complete desired block state to "apply". An agent that
// does not know the command yields router.ErrUnsupported.
func (l *Link) Apply(ctx context.Context, elements []router.Element) (router.ApplyResult, error) {
	in, err := router.EncodeApply(elements)
	if err != nil {
		return router.ApplyResult{}, err
	}
	out, err := l.call(ctx, "apply", in, maxApplyOutput)
	var exit *exitError
	if errors.As(err, &exit) && exit.status == usageStatus {
		return router.ApplyResult{}, router.ErrUnsupported
	}
	if err != nil {
		return router.ApplyResult{}, err
	}
	return router.ParseApplyOutput(out)
}

// call runs cmd with stdin on the kept connection, reconnecting once when
// the connection went stale (for example the router rebooted).
func (l *Link) call(ctx context.Context, cmd string, stdin []byte, limit int) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, l.cfg.Timeout)
	defer cancel()

	reused := l.client != nil
	client, err := l.connect(ctx)
	if err != nil {
		return nil, err
	}
	out, err := l.run(ctx, client, cmd, stdin, limit)
	if errors.Is(err, errSession) && reused && ctx.Err() == nil {
		if client, err = l.connect(ctx); err != nil {
			return nil, err
		}
		out, err = l.run(ctx, client, cmd, stdin, limit)
	}
	return out, err
}

// exitError is a command that ran and exited non-zero.
type exitError struct {
	status int
	stderr string
}

func (e *exitError) Error() string {
	return fmt.Sprintf("agent exited with status %d: %s", e.status, e.stderr)
}

// errSession marks a failure to open a session on the connection.
var errSession = errors.New("open session")

// Close closes the connection.
func (l *Link) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.drop()
}

func (l *Link) connect(ctx context.Context) (*ssh.Client, error) {
	if l.client != nil {
		return l.client, nil
	}
	if now := l.now(); now.Before(l.nextAttempt) {
		return nil, fmt.Errorf("%w until %s", ErrBackoff, l.nextAttempt.Format(time.TimeOnly))
	}
	client, err := l.dial(ctx)
	if err != nil {
		l.failures++
		wait := min(backoffBase<<min(l.failures-1, 16), backoffMax)
		l.nextAttempt = l.now().Add(wait)
		return nil, fmt.Errorf("connect to router: %w", err)
	}
	l.failures, l.nextAttempt, l.client = 0, time.Time{}, client
	return client, nil
}

func (l *Link) dial(ctx context.Context) (*ssh.Client, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", l.cfg.Addr)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	cc, chans, reqs, err := ssh.NewClientConn(conn, l.cfg.Addr, &ssh.ClientConfig{
		User:              l.cfg.User,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(l.cfg.Signer)},
		HostKeyCallback:   ssh.FixedHostKey(l.cfg.HostKey),
		HostKeyAlgorithms: []string{l.cfg.HostKey.Type()},
		Timeout:           l.cfg.Timeout,
	})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(cc, chans, reqs), nil
}

// run executes cmd in a new session, feeding stdin when it is not nil. A
// failure to open the session or a timeout drops the connection so the next
// call reconnects; a command that exits non-zero keeps it.
func (l *Link) run(ctx context.Context, client *ssh.Client, cmd string, stdin []byte, limit int) ([]byte, error) {
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = client.Close() // unblocks any read on a dead connection
		case <-done:
		}
	}()

	sess, err := client.NewSession()
	if err != nil {
		_ = l.drop()
		return nil, fmt.Errorf("%w: %w", errSession, l.ctxErr(ctx, err))
	}
	defer sess.Close()
	var stderr limitedBuffer
	stderr.limit = 4096
	sess.Stderr = &stderr
	if stdin != nil {
		sess.Stdin = bytes.NewReader(stdin)
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := sess.Start(cmd); err != nil {
		_ = l.drop()
		return nil, fmt.Errorf("start agent: %w", l.ctxErr(ctx, err))
	}
	out, readErr := io.ReadAll(io.LimitReader(stdout, int64(limit)+1))
	waitErr := sess.Wait()
	switch {
	case ctx.Err() != nil:
		_ = l.drop()
		return nil, fmt.Errorf("%s: %w", cmdName(cmd), ctx.Err())
	case readErr != nil:
		_ = l.drop()
		return nil, fmt.Errorf("read %s output: %w", cmdName(cmd), readErr)
	case len(out) > limit:
		return nil, fmt.Errorf("%s: output larger than %d bytes", cmdName(cmd), limit)
	}
	var exit *ssh.ExitError
	if errors.As(waitErr, &exit) {
		return nil, &exitError{status: exit.ExitStatus(), stderr: string(bytes.TrimSpace(stderr.Bytes()))}
	}
	if waitErr != nil {
		_ = l.drop()
		return nil, fmt.Errorf("agent session: %w", waitErr)
	}
	return out, nil
}

func cmdName(cmd string) string {
	name, _, _ := strings.Cut(cmd, " ")
	return name
}

func (l *Link) ctxErr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (l *Link) drop() error {
	if l.client == nil {
		return nil
	}
	err := l.client.Close()
	l.client = nil
	return err
}

// limitedBuffer keeps the first limit bytes written to it.
type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

var (
	_ router.Link     = (*Link)(nil)
	_ router.Enforcer = (*Link)(nil)
)
