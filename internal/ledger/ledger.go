// Package ledger derives activity, charged minutes and would-be blocks from
// the stored raw minutes. The collector runs it over the last hour after
// every poll; the replay command runs it over any range after a settings
// change.
package ledger

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/mrRedSun/focus/internal/accounting"
	"github.com/mrRedSun/focus/internal/activity"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/quota"
	"github.com/mrRedSun/focus/internal/store"
)

// Store is the persistence the ledger needs.
type Store interface {
	ListGroups(ctx context.Context) ([]domain.Group, error)
	ListPeople(ctx context.Context) ([]domain.Person, error)
	DeviceOwners(ctx context.Context) (map[domain.DeviceID]domain.PersonID, error)
	UsageMinutes(ctx context.Context, r domain.MinuteRange) ([]domain.UsageMinute, error)
	ChargedMinutes(ctx context.Context, r domain.MinuteRange) ([]domain.ChargedMinute, error)
	GrantsSince(ctx context.Context, since time.Time) ([]domain.Grant, error)
	SaveRecompute(ctx context.Context, r store.Recomputed) error
}

// quotaHistory is how far before a range the quota replay starts. Daily
// quotas need the whole current day; rolling quotas need enough history
// for earlier blocks (at least one window plus one block).
const quotaHistory = 24 * 60

// Ledger recomputes derived data.
type Ledger struct {
	store Store
	loc   *time.Location
}

// New returns a ledger; loc is the timezone of daily resets.
func New(s Store, loc *time.Location) *Ledger { return &Ledger{store: s, loc: loc} }

type pg struct {
	person domain.PersonID
	group  domain.GroupID
}

// Recompute rewrites device outcomes and charged minutes in r and the
// would-be blocks that start in (r.From, r.To] or earlier in the quota
// period at the end of r, because a win ends a block that began long before
// it. now caps the quota evaluation for ranges that reach into the present.
func (l *Ledger) Recompute(ctx context.Context, r domain.MinuteRange, now domain.Minute) error {
	groups, err := l.store.ListGroups(ctx)
	if err != nil {
		return fmt.Errorf("load groups: %w", err)
	}
	owners, err := l.store.DeviceOwners(ctx)
	if err != nil {
		return fmt.Errorf("load device owners: %w", err)
	}
	people, err := l.store.ListPeople(ctx)
	if err != nil {
		return fmt.Errorf("load people: %w", err)
	}
	byID := map[domain.GroupID]domain.Group{}
	before, after := 0, 0
	for _, g := range groups {
		byID[g.ID] = g
		d := g.Detection
		before = max(before, max(d.ExemptMarkerWindowMin, d.ForegroundWindowMin)+d.GapBridgeMin)
		after = max(after, d.GapBridgeMin)
	}
	usage, err := l.store.UsageMinutes(ctx, domain.MinuteRange{From: r.From.Add(-before), To: r.To.Add(after)})
	if err != nil {
		return fmt.Errorf("load usage: %w", err)
	}

	out := store.Recomputed{Range: r}
	active := map[pg][][]domain.Minute{}
	for _, series := range splitSeries(usage) {
		g, ok := byID[series[0].Group]
		if !ok {
			continue
		}
		var mins []domain.Minute
		for _, o := range activity.Classify(samples(series), g.Detection) {
			if r.Contains(o.Minute) {
				out.Outcomes = append(out.Outcomes, domain.UsageMinute{
					Device: series[0].Device, Group: g.ID, Minute: o.Minute, Active: o.Active, Exempt: o.Exempt,
				})
			}
			if o.Active {
				mins = append(mins, o.Minute)
			}
		}
		if p, ok := owners[series[0].Device]; ok {
			k := pg{person: p, group: g.ID}
			active[k] = append(active[k], mins)
		}
	}

	start := historyStart(groups, r.From)
	history, err := l.chargedByKey(ctx, domain.MinuteRange{From: start, To: r.From})
	if err != nil {
		return err
	}
	wins, err := l.winsByKey(ctx, start)
	if err != nil {
		return err
	}
	evalNow := min(now, r.To-1)
	for _, p := range people {
		for _, g := range groups {
			k := pg{person: p.ID, group: g.ID}
			charged := accounting.Charge(active[k], g.Detection.GapBridgeMin, r)
			for _, m := range charged {
				out.Charged = append(out.Charged, domain.ChargedMinute{Person: p.ID, Group: g.ID, Minute: m})
			}
			all := slices.Concat(history[k], charged)
			ev := quota.Evaluate(g.Quota, l.loc, all, wins[k], evaluationStart(g.Quota, r.From), evalNow)
			w := store.BlockRewrite{Person: p.ID, Group: g.ID, Starts: domain.MinuteRange{
				From: min(r.From+1, l.periodStart(g.Quota, evalNow)), To: r.To + 1,
			}}
			for _, b := range ev.Blocks {
				if w.Starts.Contains(b.Start) {
					w.Blocks = append(w.Blocks, domain.WouldBeBlock{
						Person: p.ID, Group: g.ID, Start: b.Start, End: b.End,
						UsedMin: b.UsedMin, LimitMin: b.UsedMin, Model: g.Quota.Model,
					})
				}
			}
			out.Blocks = append(out.Blocks, w)
		}
	}
	return l.store.SaveRecompute(ctx, out)
}

// State is the quota situation of one person and group.
type State struct {
	Person domain.PersonID
	Group  domain.GroupID
	quota.State
}

// States evaluates every person's quota for every group at now from the
// stored charged minutes and wins.
func (l *Ledger) States(ctx context.Context, now domain.Minute) ([]State, error) {
	groups, err := l.store.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	people, err := l.store.ListPeople(ctx)
	if err != nil {
		return nil, err
	}
	start := historyStart(groups, now)
	charged, err := l.chargedByKey(ctx, domain.MinuteRange{From: start, To: now + 1})
	if err != nil {
		return nil, err
	}
	wins, err := l.winsByKey(ctx, start)
	if err != nil {
		return nil, err
	}
	var out []State
	for _, p := range people {
		for _, g := range groups {
			k := pg{person: p.ID, group: g.ID}
			ev := quota.Evaluate(g.Quota, l.loc, charged[k], wins[k], evaluationStart(g.Quota, now), now)
			out = append(out, State{Person: p.ID, Group: g.ID, State: ev.State})
		}
	}
	return out, nil
}

// periodStart is the earliest start of a block that a win at now can end:
// in the same quota day, or a block length ago for a rolling quota.
func (l *Ledger) periodStart(q domain.Quota, now domain.Minute) domain.Minute {
	if q.Model == domain.QuotaRolling {
		return now.Add(-q.BlockMin)
	}
	return quota.DayStart(q.ResetAt, l.loc, now)
}

// evaluationStart is where the quota replay begins for a range starting
// at from.
func evaluationStart(q domain.Quota, from domain.Minute) domain.Minute {
	h := quotaHistory
	if q.Model == domain.QuotaRolling {
		h = max(h, q.WindowMin+q.BlockMin)
	}
	return from.Add(-h)
}

// historyStart is the earliest charged minute any group's evaluation
// needs; a day more than the replay start, because daily quotas start at
// the beginning of the day that contains it.
func historyStart(groups []domain.Group, from domain.Minute) domain.Minute {
	start := from
	for _, g := range groups {
		start = min(start, evaluationStart(g.Quota, from))
	}
	return start.Add(-24 * 60)
}

func (l *Ledger) chargedByKey(ctx context.Context, r domain.MinuteRange) (map[pg][]domain.Minute, error) {
	rows, err := l.store.ChargedMinutes(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("load charged minutes: %w", err)
	}
	out := map[pg][]domain.Minute{}
	for _, c := range rows {
		k := pg{person: c.Person, group: c.Group}
		out[k] = append(out[k], c.Minute)
	}
	return out, nil
}

func (l *Ledger) winsByKey(ctx context.Context, since domain.Minute) (map[pg][]quota.Win, error) {
	grants, err := l.store.GrantsSince(ctx, since.Time())
	if err != nil {
		return nil, fmt.Errorf("load grants: %w", err)
	}
	out := map[pg][]quota.Win{}
	for _, g := range grants {
		k := pg{person: g.Person, group: g.Group}
		out[k] = append(out[k], quota.Win{At: domain.MinuteOf(g.CreatedAt), Minutes: g.Minutes})
	}
	return out, nil
}

// splitSeries cuts rows ordered by device, group and minute into one
// series per (device, group).
func splitSeries(rows []domain.UsageMinute) [][]domain.UsageMinute {
	var out [][]domain.UsageMinute
	start := 0
	for i := 1; i <= len(rows); i++ {
		if i == len(rows) || rows[i].Device != rows[start].Device || rows[i].Group != rows[start].Group {
			if i > start {
				out = append(out, rows[start:i])
			}
			start = i
		}
	}
	return out
}

func samples(rows []domain.UsageMinute) []activity.Sample {
	out := make([]activity.Sample, len(rows))
	for i, u := range rows {
		out[i] = activity.Sample{Minute: u.Minute, Bytes: u.Bytes, SharedLookup: u.SharedLookup, MarkerLookup: u.MarkerLookup}
	}
	return out
}
