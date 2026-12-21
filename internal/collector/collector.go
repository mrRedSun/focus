// Package collector polls the router, attributes traffic to groups and
// devices, stores raw per-minute usage and triggers the ledger.
package collector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/mrRedSun/focus/internal/attribution"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/flows"
	"github.com/mrRedSun/focus/internal/netdata"
	"github.com/mrRedSun/focus/internal/router"
	"github.com/mrRedSun/focus/internal/store"
)

// Store is the persistence the collector needs.
type Store interface {
	ListGroups(ctx context.Context) ([]domain.Group, error)
	CollectorStatus(ctx context.Context) (domain.CollectorStatus, error)
	CommitPoll(ctx context.Context, c store.PollCommit) error
	RecordPollFailure(ctx context.Context, at time.Time, d time.Duration, msg string) error
	Prune(ctx context.Context, rawBefore, chargedBefore domain.Minute) error
}

// Recomputer rewrites derived data for a range (the ledger).
type Recomputer interface {
	Recompute(ctx context.Context, r domain.MinuteRange, now domain.Minute) error
}

// Settings tune the collector.
type Settings struct {
	PollInterval  time.Duration
	ClientNets    []netip.Prefix
	WireGuardNets []netip.Prefix
	// LocalNets are destinations whose flows are ignored (they never leave
	// the network); config includes the client networks.
	LocalNets   []netip.Prefix
	AddressHold time.Duration
	// BackfillWindow keeps an unattributed flow's bytes for a late DNS
	// answer; 0 turns backfill off. It must stay below recomputeWindow
	// (config.MaxBackfillWindow).
	BackfillWindow   time.Duration
	BackfillMaxFlows int
}

const (
	// recomputeWindow is how much recent history each poll re-derives, so
	// gap bridging, late lookups and backfilled bytes settle.
	recomputeWindow = 60
	// rewindBytes is how far the query log is re-read after a restart to
	// rebuild the in-memory attribution table.
	rewindBytes = 1 << 20
	// maxAttribution bounds the attribution table.
	maxAttribution   = 200_000
	rawRetention     = 30 * 24 * 60
	chargedRetention = 366 * 24 * 60
	pruneEvery       = time.Hour
)

// Collector runs the poll loop. Poll must not be called concurrently;
// Neighbor is safe from any goroutine.
type Collector struct {
	link     router.Link
	store    Store
	ledger   Recomputer
	settings Settings
	log      *slog.Logger
	now      func() time.Time

	attr    *attribution.Tracker
	flows   *flows.Tracker[attribution.Result]
	pending *pendingFlows
	// backfilled is the bytes charged late since the collector started.
	backfilled int64

	started   bool
	request   router.Cursor
	aligned   router.Cursor
	lastPrune time.Time

	mu        sync.RWMutex
	neighbors netdata.Neighbors
}

// New returns a collector.
func New(link router.Link, s Store, ledger Recomputer, settings Settings, log *slog.Logger) *Collector {
	return &Collector{
		link: link, store: s, ledger: ledger, settings: settings, log: log, now: time.Now,
		attr: attribution.New(settings.AddressHold, maxAttribution),
		// Deltas older than three intervals are dropped rather than charged
		// in one burst.
		flows:   flows.New[attribution.Result](3 * settings.PollInterval),
		pending: newPendingFlows(settings.BackfillWindow, settings.BackfillMaxFlows),
	}
}

// Run polls until ctx is done. The first poll starts immediately.
func (c *Collector) Run(ctx context.Context) {
	ticker := time.NewTicker(c.settings.PollInterval)
	defer ticker.Stop()
	for {
		if err := c.Poll(ctx); err != nil && ctx.Err() == nil {
			c.log.Warn("poll failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ErrNoSnapshot is returned by ResolveDevice before the first snapshot.
var ErrNoSnapshot = errors.New("no router snapshot yet")

// ResolveDevice maps a client address to a device identity using the
// latest leases and ARP table. ok is false when the address is unknown.
func (c *Collector) ResolveDevice(ip netip.Addr) (key domain.DeviceKey, hostname string, ok bool, err error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.neighbors == nil {
		return key, "", false, ErrNoSnapshot
	}
	key, hostname, ok = resolveDevice(ip, c.settings.WireGuardNets, c.neighbors)
	return key, hostname, ok, nil
}

// Poll runs one cycle: snapshot, attribute, store, recompute.
func (c *Collector) Poll(ctx context.Context) error {
	start := c.now()
	if err := c.resume(ctx); err != nil {
		return err
	}
	snap, err := c.link.Snapshot(ctx, c.request)
	if err != nil {
		c.recordFailure(ctx, start, err)
		return err
	}
	groups, err := c.store.ListGroups(ctx)
	if err != nil {
		return fmt.Errorf("load groups: %w", err)
	}
	neighbors, nres := netdata.ParseNeighbors(snap.Leases, snap.ARP)
	c.mu.Lock()
	c.neighbors = neighbors
	c.mu.Unlock()

	p := newPollState(groups, c.settings, neighbors)
	read := snap.QuerylogLines(c.aligned)
	p.ingestQuerylog(read.Lines, c.attr)
	conntrack, cres := netdata.ParseConntrack(snap.Conntrack)
	update := p.ingestFlows(conntrack, snap.Now, c.flows, c.attr, c.pending)
	c.attr.Prune(snap.Now)
	c.backfilled += p.backfilled

	sightings, usage := p.result(snap.Now)
	status := domain.CollectorStatus{
		LastPollAt: start, LastSuccessAt: start, LastDurationMS: c.now().Sub(start).Milliseconds(),
		RouterNow: snap.Now, Flows: update.Flows, NewFlows: update.NewFlows,
		QuerylogLines: len(read.Lines), QuerylogBytes: querylogBytes(snap), SkippedBytes: int64(read.SkippedBytes),
		ParseErrors:   nres.Malformed + cres.Malformed + p.parseErrors,
		UnresolvedIPs: len(p.unresolved), AttributionSize: c.attr.Len(),
		CursorInode: read.Next.Inode, CursorOffset: read.Next.Offset,
		PendingFlows: c.pending.len(), BackfilledBytes: c.backfilled, PendingDropped: c.pending.dropped,
	}
	if err := c.store.CommitPoll(ctx, store.PollCommit{Sightings: sightings, Usage: usage, Status: status}); err != nil {
		return fmt.Errorf("store poll: %w", err)
	}
	c.request, c.aligned = read.Next, read.Next

	now := domain.MinuteOf(snap.Now)
	if err := c.ledger.Recompute(ctx, domain.MinuteRange{From: now - recomputeWindow, To: now + 1}, now); err != nil {
		return fmt.Errorf("recompute: %w", err)
	}
	c.prune(ctx, now)
	return nil
}

// resume loads the stored cursor once and rewinds it a little, so the
// attribution table is rebuilt from recent lookups after a restart.
func (c *Collector) resume(ctx context.Context) error {
	if c.started {
		return nil
	}
	st, err := c.store.CollectorStatus(ctx)
	if err != nil {
		return fmt.Errorf("load collector status: %w", err)
	}
	c.aligned = router.Cursor{Inode: st.CursorInode, Offset: st.CursorOffset}
	c.request = c.aligned
	if c.request.Inode != 0 {
		c.request.Offset = max(0, c.request.Offset-rewindBytes)
	}
	c.started = true
	return nil
}

func (c *Collector) recordFailure(ctx context.Context, start time.Time, err error) {
	if ctx.Err() != nil {
		return
	}
	msg := err.Error()
	if errors.Is(err, context.DeadlineExceeded) {
		msg = "router did not answer in time: " + msg
	}
	if serr := c.store.RecordPollFailure(ctx, start, c.now().Sub(start), msg); serr != nil {
		c.log.Error("record poll failure", "err", serr)
	}
}

func (c *Collector) prune(ctx context.Context, now domain.Minute) {
	if c.now().Sub(c.lastPrune) < pruneEvery {
		return
	}
	if err := c.store.Prune(ctx, now-rawRetention, now-chargedRetention); err != nil {
		c.log.Error("prune old data", "err", err)
		return
	}
	c.lastPrune = c.now()
}

func querylogBytes(s router.Snapshot) int64 {
	var n int64
	for _, p := range s.Querylog {
		n += int64(len(p.Data))
	}
	return n
}
