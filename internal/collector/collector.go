// Package collector polls the router, attributes traffic to groups and
// devices, stores raw per-minute usage and triggers the ledger.
package collector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mrRedSun/focus/internal/attribution"
	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/flows"
	"github.com/mrRedSun/focus/internal/netdata"
	"github.com/mrRedSun/focus/internal/presence"
	"github.com/mrRedSun/focus/internal/router"
	"github.com/mrRedSun/focus/internal/store"
)

// Store is the persistence the collector needs.
type Store interface {
	ListGroups(ctx context.Context) ([]domain.Group, error)
	CollectorStatus(ctx context.Context) (domain.CollectorStatus, error)
	SharedAddresses(ctx context.Context) ([]domain.SharedAddress, error)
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
	// SharedFallback attributes a flow through the shared address table
	// when the device's own answers leave it Unknown. The table is learned
	// and stored either way.
	SharedFallback bool
	Shared         attribution.SharedSettings
	// BlockMinSightings is the strong sightings an address needs in the
	// shared table before it may be blocked; BlockMaxAddresses bounds the
	// blockable addresses per group.
	BlockMinSightings int
	BlockMaxAddresses int
}

const (
	// recomputeWindow is how much recent history each poll re-derives, so
	// gap bridging, late lookups and backfilled bytes settle.
	recomputeWindow = 60
	// rewindBytes is how far the query log is re-read after a restart to
	// rebuild the in-memory attribution table.
	rewindBytes = 1 << 20
	// maxAttribution bounds the attribution table.
	maxAttribution = 200_000
	// collisionsPerGroup is how many collision causes per group the
	// Collector page shows.
	collisionsPerGroup = 10
	rawRetention       = 30 * 24 * 60
	chargedRetention   = 366 * 24 * 60
	pruneEvery         = time.Hour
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
	shared  *attribution.SharedTable
	flows   *flows.Tracker[attribution.Result]
	pending *pendingFlows
	// tracker follows which Wi-Fi devices send something.
	tracker *presence.Tracker
	// backfilled is the bytes charged late since the collector started.
	backfilled int64
	// sharedBytes is the strong bytes attributed through the shared table
	// since the collector started.
	sharedBytes int64
	// sightingNames is each group's strong and co-hosted suffixes at the last
	// poll, so the shared table forgets a group that lost one.
	sightingNames map[domain.GroupID]map[string]bool
	// catalogue is the whole catalogue at the last poll (group, suffix and
	// class of every rule), so remembered collisions are healed when it
	// changes; empty before the first poll.
	catalogue string

	started   bool
	request   router.Cursor
	aligned   router.Cursor
	lastPrune time.Time

	// onPoll runs after every successful poll (the enforcement kick).
	onPoll func()

	mu        sync.RWMutex
	neighbors netdata.Neighbors
	// blockable is each group's blockable addresses as of the last poll;
	// polled is set once there was one.
	blockable map[domain.GroupID][]netip.Addr
	polled    bool
	presence  presence.Snapshot
}

// New returns a collector.
func New(link router.Link, s Store, ledger Recomputer, settings Settings, log *slog.Logger) *Collector {
	return &Collector{
		link: link, store: s, ledger: ledger, settings: settings, log: log, now: time.Now,
		attr:   attribution.New(settings.AddressHold, maxAttribution),
		shared: attribution.NewShared(settings.Shared),
		// Deltas older than three intervals are dropped rather than charged
		// in one burst.
		flows:   flows.New[attribution.Result](3 * settings.PollInterval),
		pending: newPendingFlows(settings.BackfillWindow, settings.BackfillMaxFlows),
		tracker: presence.New(3 * settings.PollInterval),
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

// OnPoll sets a function to call after every successful poll. Call it
// before Run.
func (c *Collector) OnPoll(f func()) { c.onPoll = f }

// Blockable returns each group's blockable addresses as of the latest
// successful poll (see attribution.SharedTable.Blockable); ok is false
// before the first one. The maps are shared: callers must not modify them.
func (c *Collector) Blockable() (map[domain.GroupID][]netip.Addr, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.blockable, c.polled
}

// Presence returns which Wi-Fi devices of the client networks were on the
// network as of the latest successful poll.
func (c *Collector) Presence() presence.Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.presence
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

	var fallback *attribution.SharedTable
	if c.settings.SharedFallback {
		fallback = c.shared
	}
	p := newPollState(groups, c.settings, neighbors)
	c.applyCatalogue(groups, p.cat, snap.Now, fallback)
	read := snap.QuerylogLines(c.aligned)
	p.ingestQuerylog(read.Lines, c.attr, c.shared)
	conntrack, cres := netdata.ParseConntrack(snap.Conntrack)
	update := p.ingestFlows(conntrack, snap.Now, c.flows, c.attr, fallback, c.pending)
	present := c.tracker.Update(snap.Now, conntrack, func(ip netip.Addr) (domain.DeviceKey, bool) {
		return wifiDevice(ip, c.settings, neighbors)
	})
	c.attr.Prune(snap.Now)
	c.shared.Prune(snap.Now)
	c.backfilled += p.backfilled
	c.sharedBytes += p.sharedBytes

	sightings, usage := p.result(snap.Now)
	status := domain.CollectorStatus{
		LastPollAt: start, LastSuccessAt: start, LastDurationMS: c.now().Sub(start).Milliseconds(),
		RouterNow: snap.Now, Flows: update.Flows, NewFlows: update.NewFlows,
		QuerylogLines: len(read.Lines), QuerylogBytes: querylogBytes(snap), SkippedBytes: int64(read.SkippedBytes),
		ParseErrors:   nres.Malformed + cres.Malformed + p.parseErrors,
		UnresolvedIPs: len(p.unresolved), AttributionSize: c.attr.Len(),
		CursorInode: read.Next.Inode, CursorOffset: read.Next.Offset,
		PendingFlows: c.pending.len(), BackfilledBytes: c.backfilled, PendingDropped: c.pending.dropped,
		SharedSize: c.shared.Len(), SharedDropped: c.shared.Dropped(), SharedBytes: c.sharedBytes,
	}
	commit := store.PollCommit{
		Sightings: sightings, Usage: usage, Status: status,
		Shared: c.shared.Changes(), SharedSummary: c.shared.Summary(snap.Now),
		Collisions: c.shared.Collisions(snap.Now, collisionsPerGroup),
	}
	if err := c.store.CommitPoll(ctx, commit); err != nil {
		return fmt.Errorf("store poll: %w", err)
	}
	c.shared.Saved()
	c.request, c.aligned = read.Next, read.Next

	now := domain.MinuteOf(snap.Now)
	if err := c.ledger.Recompute(ctx, domain.MinuteRange{From: now - recomputeWindow, To: now + 1}, now); err != nil {
		return fmt.Errorf("recompute: %w", err)
	}
	c.prune(ctx, now)
	blockable := c.shared.Blockable(snap.Now, c.settings.BlockMinSightings, c.settings.BlockMaxAddresses)
	c.mu.Lock()
	c.blockable, c.polled, c.presence = blockable, true, present
	c.mu.Unlock()
	if c.onPoll != nil {
		c.onPoll()
	}
	return nil
}

// resume loads the stored cursor and shared address table once and rewinds
// the cursor a little, so the per-client attribution table is rebuilt from
// recent lookups after a restart (re-reading them does not add shared
// sightings twice).
func (c *Collector) resume(ctx context.Context) error {
	if c.started {
		return nil
	}
	st, err := c.store.CollectorStatus(ctx)
	if err != nil {
		return fmt.Errorf("load collector status: %w", err)
	}
	shared, err := c.store.SharedAddresses(ctx)
	if err != nil {
		return fmt.Errorf("load shared addresses: %w", err)
	}
	c.shared.Load(shared)
	c.aligned = router.Cursor{Inode: st.CursorInode, Offset: st.CursorOffset}
	c.request = c.aligned
	if c.request.Inode != 0 {
		c.request.Offset = max(0, c.request.Offset-rewindBytes)
	}
	c.started = true
	return nil
}

// applyCatalogue brings both attribution tables in line with the groups
// of this poll.
//
// A group that lost a strong or co-hosted suffix since the last poll (or no
// longer exists) has its shared sightings forgotten: they may have been
// learned from names that no longer belong to it. Adding names keeps them.
//
// When anything in the catalogue changed, and on the first poll after a
// start (an edit just before a restart), remembered collisions whose cause
// is now a strong or co-hosted name are healed in both tables, so adding a
// missing domain to its group takes effect at the next poll. Live flows
// that stuck as ambiguous are then judged again at now: they take the fresh
// result unless it is Unknown (a long flow whose DNS entry expired stays
// ambiguous).
func (c *Collector) applyCatalogue(groups []domain.Group, cat *catalogue.Catalogue, now time.Time, fallback *attribution.SharedTable) {
	sighting := make(map[domain.GroupID]map[string]bool, len(groups))
	var rules []string
	for _, g := range groups {
		names := map[string]bool{}
		for _, d := range g.Domains {
			rules = append(rules, fmt.Sprintf("%d %s %s", g.ID, d.Suffix, d.Class))
			if d.Class.Sighting() {
				names[d.Suffix] = true
			}
		}
		sighting[g.ID] = names
	}
	if c.sightingNames != nil {
		for id, before := range c.sightingNames {
			now, ok := sighting[id]
			if !ok || !subset(before, now) {
				c.shared.Forget(id)
			}
		}
	}
	c.sightingNames = sighting
	slices.Sort(rules)
	if all := strings.Join(rules, "\n"); all != c.catalogue {
		c.catalogue = all
		n := c.attr.Heal(cat) + c.shared.Heal(cat)
		if n == 0 {
			return
		}
		c.log.Info("catalogue now covers collision causes; healed", "causes", n)
		c.flows.Relabel(func(k netdata.FlowKey, memo attribution.Result) attribution.Result {
			if memo.Status != attribution.Ambiguous {
				return memo
			}
			if fresh := classify(attribution.Result{}, k, now, c.attr, fallback); fresh.Status != attribution.Unknown {
				return fresh
			}
			return memo
		})
	}
}

func subset(a, b map[string]bool) bool {
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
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
