package recognise

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/mdns"
	"github.com/mrRedSun/focus/internal/presence"
	"github.com/mrRedSun/focus/internal/store"
)

// maxProbes bounds the devices asked at the same time.
const maxProbes = 4

// Store is the persistence the runner needs.
type Store interface {
	ListDevices(ctx context.Context) ([]domain.Device, error)
	LearnDevice(ctx context.Context, id domain.DeviceID, name, model string) error
}

// Assigner assigns a recognised device like a person would (the devices
// service).
type Assigner interface {
	Recognise(ctx context.Context, id domain.DeviceID, match store.Match) (from domain.DeviceID, ok bool, err error)
}

// Prober asks a device for its name (package mdns).
type Prober interface {
	Probe(ctx context.Context, ip netip.Addr) (mdns.Identity, error)
}

// Presence tells who is on the network (the collector).
type Presence interface {
	Presence() presence.Snapshot
}

// Runner learns device names and recognises devices after each poll, in its
// own goroutine: a silent device delays only this, never a poll, the
// accounting or a block. Kick is safe from any goroutine.
type Runner struct {
	store    Store
	assigner Assigner
	prober   Prober
	presence Presence
	log      *slog.Logger
	kick     chan struct{}

	schedule schedule
	// answered is when a device last answered a question: it was on the
	// network then, whatever its connections say.
	answered map[domain.DeviceKey]time.Time
}

// NewRunner returns a runner.
func NewRunner(s Store, a Assigner, p Prober, n Presence, log *slog.Logger) *Runner {
	return &Runner{
		store: s, assigner: a, prober: p, presence: n, log: log, kick: make(chan struct{}, 1),
		schedule: schedule{}, answered: map[domain.DeviceKey]time.Time{},
	}
}

// Kick asks for a round (there was a poll). It never blocks; kicks during a
// round become one.
func (r *Runner) Kick() {
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

// Run does a round per kick until ctx is done.
func (r *Runner) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.kick:
		}
		if err := r.Round(ctx); err != nil && ctx.Err() == nil {
			r.log.Warn("recognising devices failed", "err", err)
		}
	}
}

// Round asks the devices that are due for their name, then assigns those
// that are recognised.
func (r *Runner) Round(ctx context.Context) error {
	if err := r.learn(ctx); err != nil {
		return err
	}
	devices, err := r.store.ListDevices(ctx)
	if err != nil {
		return fmt.Errorf("load devices: %w", err)
	}
	network := r.network()
	for _, d := range devices {
		if d.PersonID != nil || d.LearnedName == "" {
			continue
		}
		if err := r.recognise(ctx, d.ID, devices, network); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) recognise(ctx context.Context, id domain.DeviceID, devices []domain.Device, network Network) error {
	if _, reason := Decide(id, devices, network); reason != Matched {
		r.log.Debug("device not recognised", "device", id, "reason", reason)
		return nil
	}
	// Decided again on what is stored inside the transaction.
	from, ok, err := r.assigner.Recognise(ctx, id, func(now []domain.Device) (domain.DeviceID, bool) {
		from, reason := Decide(id, now, network)
		return from, reason == Matched
	})
	if err != nil {
		return fmt.Errorf("assign a recognised device: %w", err)
	}
	if ok {
		r.log.Info("device recognised after its address changed", "device", id, "recognised_as", from)
	}
	return nil
}

// network joins the devices that sent something with those that answered.
func (r *Runner) network() Network {
	snap := r.presence.Presence()
	n := Network{Settled: snap.Settled(), Live: make(map[domain.DeviceKey]bool, len(snap.Live))}
	for key := range snap.Live {
		n.Live[key] = true
	}
	for key, at := range r.answered {
		if snap.At.Sub(at) >= presence.Window {
			delete(r.answered, key)
			continue
		}
		n.Live[key] = true
	}
	return n
}

type question struct {
	device domain.Device
	ip     netip.Addr
}

// learn asks every device that is due and stores the answers.
func (r *Runner) learn(ctx context.Context) error {
	snap := r.presence.Presence()
	devices, err := r.store.ListDevices(ctx)
	if err != nil {
		return fmt.Errorf("load devices: %w", err)
	}
	var due []question
	for _, d := range devices {
		if seen := snap.Live[d.Key]; r.schedule.due(d, seen, snap.At) {
			due = append(due, question{device: d, ip: seen.IP})
		}
	}
	for i, answer := range r.ask(ctx, due) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		d := due[i].device
		r.schedule.record(d, due[i].ip, snap.At, answer != nil)
		if answer == nil {
			continue
		}
		r.answered[d.Key] = snap.At
		if err := r.store.LearnDevice(ctx, d.ID, answer.Name, answer.Model); err != nil {
			return fmt.Errorf("store a device's name: %w", err)
		}
	}
	return nil
}

// ask probes at most maxProbes devices at a time; the answers are in the
// order of the questions, nil for silence.
func (r *Runner) ask(ctx context.Context, due []question) []*mdns.Identity {
	answers := make([]*mdns.Identity, len(due))
	slots := make(chan struct{}, maxProbes)
	var wg sync.WaitGroup
	for i, q := range due {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			found, err := r.prober.Probe(ctx, q.ip)
			switch {
			case err == nil:
				answers[i] = &found
			case !errors.Is(err, mdns.ErrNoAnswer) && ctx.Err() == nil:
				r.log.Debug("asking a device for its name failed", "device", q.device.ID, "err", err)
			}
		})
	}
	wg.Wait()
	return answers
}
