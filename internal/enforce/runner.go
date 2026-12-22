package enforce

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/router"
)

// Store is the persistence the runner needs.
type Store interface {
	ListGroups(ctx context.Context) ([]domain.Group, error)
	ListDevices(ctx context.Context) ([]domain.Device, error)
	Unblocks(ctx context.Context, at time.Time) ([]domain.Unblock, error)
	Grants(ctx context.Context, at time.Time) ([]domain.Grant, error)
	RecordEnforcedBlocks(ctx context.Context, blocks []domain.EnforcedBlock) error
	EnforcementStatus(ctx context.Context) (domain.EnforcementStatus, error)
	SaveEnforcementStatus(ctx context.Context, st domain.EnforcementStatus) error
}

// Quotas evaluates every person's quota (the ledger).
type Quotas interface {
	States(ctx context.Context, now domain.Minute) ([]ledger.State, error)
}

// Addresses gives each group's blockable destinations as of the latest
// poll (the collector). ok is false before the first poll, when nothing is
// known yet.
type Addresses interface {
	Blockable() (map[domain.GroupID][]netip.Addr, bool)
}

// Settings tune the runner.
type Settings struct {
	// Refresh is the longest element lifetime (a few poll intervals); the
	// runner re-applies at least every Interval while blocks are active.
	Refresh time.Duration
	// Interval is the longest time between two syncs without a kick.
	Interval time.Duration
}

// RefreshFor is the element lifetime for a poll interval: three intervals,
// so one or two failed applies do not lift a block, and a dead server lifts
// every block within minutes. Never more than the agent accepts.
func RefreshFor(poll time.Duration) time.Duration { return min(3*poll, router.MaxTTL) }

// RouterState says whether the router holds what the plan wants for a
// block.
type RouterState string

const (
	// RouterApplied: the router confirmed it, and its elements are live.
	RouterApplied RouterState = "applied"
	// RouterPending: not confirmed yet (no apply since the change).
	RouterPending RouterState = "pending"
	// RouterFailed: the latest apply failed.
	RouterFailed RouterState = "failed"
	// RouterUnavailable: the installed agent has no apply command.
	RouterUnavailable RouterState = "unavailable"
)

// BlockView is a block as the dashboard shows it.
type BlockView struct {
	Block
	Router RouterState
	// ConfirmedAt is the last apply that confirmed the block's current
	// state; zero when never.
	ConfirmedAt time.Time
	// Applied are the addresses the router confirmed for the block (empty
	// unless Router is applied and the block is blocking).
	Applied []netip.Addr
}

// View is the runner's current picture.
type View struct {
	Status domain.EnforcementStatus
	// Ready is false before the first plan (no poll yet since the start).
	Ready  bool
	Blocks []BlockView
	// Dropped counts elements left out for the router's limit.
	Dropped int
}

type pgKey struct {
	person domain.PersonID
	group  domain.GroupID
}

type confirmation struct {
	status Status
	at     time.Time
	addrs  []netip.Addr
}

// Runner keeps the router's block state in line with the plan. Sync runs
// from Run's goroutine only; View and Kick are safe from any goroutine.
type Runner struct {
	store    Store
	quotas   Quotas
	addrs    Addresses
	router   router.Enforcer
	settings Settings
	log      *slog.Logger
	now      func() time.Time
	kick     chan struct{}

	// loaded is set once the stored status has been read; mayHold says
	// the router may still hold elements from an earlier apply, so an empty
	// plan must be applied to clear them.
	loaded  bool
	mayHold bool

	mu        sync.Mutex
	status    domain.EnforcementStatus
	plan      Plan
	planned   bool
	confirmed map[pgKey]confirmation
}

// NewRunner returns a runner.
func NewRunner(s Store, q Quotas, a Addresses, r router.Enforcer, settings Settings, log *slog.Logger, now func() time.Time) *Runner {
	return &Runner{
		store: s, quotas: q, addrs: a, router: r, settings: settings, log: log, now: now,
		kick: make(chan struct{}, 1), confirmed: map[pgKey]confirmation{},
	}
}

// Kick asks for a sync as soon as possible (a quota, unblock, device or
// group changed). It never blocks.
func (r *Runner) Kick() {
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

// Run syncs on every kick, when the plan changes by itself (an exception or
// a block ends) and at least every Interval, until ctx is done.
func (r *Runner) Run(ctx context.Context) {
	timer := time.NewTimer(r.settings.Interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.kick:
		case <-timer.C:
		}
		next, err := r.Sync(ctx)
		if err != nil && ctx.Err() == nil {
			r.log.Warn("enforcement sync failed", "err", err)
		}
		wait := r.settings.Interval
		if !next.IsZero() {
			// A little after the change, so the plan sees it.
			wait = min(wait, max(next.Sub(r.now())+100*time.Millisecond, 0))
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(wait)
	}
}

// Sync computes the plan and applies it when the router needs it: while any
// element is planned (which also refreshes their lifetimes), or once more
// to clear what an earlier apply left. With every group in shadow mode and
// nothing applied before, it never calls the router. It returns the plan's
// next change. An apply failure is recorded in the status and returned; it
// never touches snapshot collection, which uses another connection.
func (r *Runner) Sync(ctx context.Context) (time.Time, error) {
	if !r.loaded {
		st, err := r.store.EnforcementStatus(ctx)
		if err != nil {
			return time.Time{}, fmt.Errorf("load enforcement status: %w", err)
		}
		r.mayHold = st.LANElements+st.WGElements > 0
		r.mu.Lock()
		r.status = st
		r.mu.Unlock()
		r.loaded = true
	}
	addrs, ok := r.addrs.Blockable()
	if !ok {
		return time.Time{}, nil // no poll yet: nothing known to plan with
	}
	now := r.now()
	in, err := r.input(ctx, now, addrs)
	if err != nil {
		return time.Time{}, err
	}
	plan := Build(in)
	r.mu.Lock()
	r.plan, r.planned = plan, true
	if len(plan.Elements) == 0 && !r.mayHold {
		// The router holds nothing and nothing is wanted: lifted and
		// unmatched blocks are as the plan says without an apply.
		clear(r.confirmed)
		for _, b := range plan.Blocks {
			r.confirmed[pgKey{b.Person, b.Group}] = confirmation{status: b.Status, at: now}
		}
		r.mu.Unlock()
		return plan.NextChange, nil
	}
	r.mu.Unlock()
	if plan.Dropped > 0 {
		r.log.Warn("router element limit reached; some addresses are not blocked", "dropped", plan.Dropped)
	}
	res, applyErr := r.router.Apply(ctx, plan.Elements)
	if applyErr == nil {
		applyErr = checkResult(plan, res)
	}
	r.record(ctx, plan, now, res, applyErr)
	return plan.NextChange, applyErr
}

func checkResult(p Plan, res router.ApplyResult) error {
	lan := 0
	for _, e := range p.Elements {
		if e.LAN() {
			lan++
		}
	}
	if res.LAN != lan || res.WG != len(p.Elements)-lan {
		return fmt.Errorf("router applied %d LAN and %d WireGuard elements, expected %d and %d", res.LAN, res.WG, lan, len(p.Elements)-lan)
	}
	return nil
}

// record stores the outcome of an apply.
func (r *Runner) record(ctx context.Context, plan Plan, at time.Time, res router.ApplyResult, applyErr error) {
	r.mu.Lock()
	prev := r.status
	st := prev
	st.LastAttemptAt = at
	switch {
	case errors.Is(applyErr, router.ErrUnsupported):
		st.State, st.LastError = domain.ApplyUnavailable, applyErr.Error()
	case applyErr != nil:
		st.State, st.LastError = domain.ApplyFailed, applyErr.Error()
	default:
		st.State, st.LastError, st.LastSuccessAt = domain.ApplyOK, "", at
		st.LANElements, st.WGElements = res.LAN, res.WG
		r.mayHold = res.LAN+res.WG > 0
		for _, b := range plan.Blocks {
			r.confirmed[pgKey{b.Person, b.Group}] = confirmation{status: b.Status, at: at, addrs: b.Addresses}
		}
		for k := range r.confirmed {
			if !slices.ContainsFunc(plan.Blocks, func(b Block) bool { return b.Person == k.person && b.Group == k.group }) {
				delete(r.confirmed, k)
			}
		}
	}
	r.status = st
	r.mu.Unlock()

	if st.State != prev.State || st.LastError != prev.LastError {
		if applyErr != nil {
			r.log.Warn("router apply failed", "state", st.State, "err", applyErr)
		} else {
			r.log.Info("router apply ok", "lan_elements", res.LAN, "wg_elements", res.WG)
		}
	}
	if err := r.store.SaveEnforcementStatus(ctx, st); err != nil {
		r.log.Error("save enforcement status", "err", err)
	}
	if applyErr != nil {
		return
	}
	var blocks []domain.EnforcedBlock
	for _, b := range plan.Blocks {
		if b.Status == StatusBlocking && b.Elements > 0 {
			blocks = append(blocks, domain.EnforcedBlock{
				Person: b.Person, Group: b.Group, Start: b.Since, End: domain.MinuteOf(b.Until),
				FirstApplied: at, LastApplied: at, Addresses: len(b.Addresses), Devices: len(b.Devices),
			})
		}
	}
	if err := r.store.RecordEnforcedBlocks(ctx, blocks); err != nil {
		r.log.Error("record enforced blocks", "err", err)
	}
}

func (r *Runner) input(ctx context.Context, now time.Time, addrs map[domain.GroupID][]netip.Addr) (Input, error) {
	groups, err := r.store.ListGroups(ctx)
	if err != nil {
		return Input{}, fmt.Errorf("load groups: %w", err)
	}
	states, err := r.quotas.States(ctx, domain.MinuteOf(now))
	if err != nil {
		return Input{}, fmt.Errorf("evaluate quotas: %w", err)
	}
	all, err := r.store.ListDevices(ctx)
	if err != nil {
		return Input{}, fmt.Errorf("load devices: %w", err)
	}
	unblocks, err := r.store.Unblocks(ctx, now)
	if err != nil {
		return Input{}, fmt.Errorf("load unblocks: %w", err)
	}
	grants, err := r.store.Grants(ctx, now)
	if err != nil {
		return Input{}, fmt.Errorf("load grants: %w", err)
	}
	in := Input{Now: now, Groups: groups, Addresses: addrs, Refresh: r.settings.Refresh}
	for _, s := range states {
		in.States = append(in.States, QuotaState{Person: s.Person, Group: s.Group, State: s.State})
	}
	for _, d := range all {
		if d.PersonID != nil && !d.Ignored {
			in.Devices = append(in.Devices, Device{ID: d.ID, Person: *d.PersonID, Key: d.Key})
		}
	}
	for _, u := range unblocks {
		in.Exceptions = append(in.Exceptions, Exception{Person: u.Person, Group: u.Group, Kind: ExceptionUnblock, Start: u.CreatedAt, Until: u.Until})
	}
	for _, g := range grants {
		in.Exceptions = append(in.Exceptions, Exception{Person: g.Person, Group: g.Group, Kind: ExceptionEarned, Start: g.Start, Until: g.Until})
	}
	return in, nil
}

// View returns the current picture. A block counts as applied only when the
// router confirmed its current state and, for a blocking one, its elements
// can still be live (confirmed within Refresh).
func (r *Runner) View() View {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	v := View{Status: r.status, Ready: r.planned, Dropped: r.plan.Dropped}
	for _, b := range r.plan.Blocks {
		bv := BlockView{Block: b, Router: RouterPending}
		c, ok := r.confirmed[pgKey{b.Person, b.Group}]
		live := ok && c.status == b.Status && (b.Status != StatusBlocking || now.Before(c.at.Add(r.settings.Refresh)))
		switch {
		case live:
			bv.Router, bv.ConfirmedAt = RouterApplied, c.at
			if b.Status == StatusBlocking {
				bv.Applied = c.addrs
			}
		case r.status.State == domain.ApplyUnavailable:
			bv.Router = RouterUnavailable
		case r.status.State == domain.ApplyFailed:
			bv.Router = RouterFailed
		}
		v.Blocks = append(v.Blocks, bv)
	}
	return v
}
