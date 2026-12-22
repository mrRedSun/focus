package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/enforce"
)

// EnforcementStore is the persistence the enforcement service needs.
type EnforcementStore interface {
	GetGroup(ctx context.Context, id domain.GroupID) (domain.Group, error)
	PersonExists(ctx context.Context, id domain.PersonID) (bool, error)
	Unblocks(ctx context.Context, at time.Time) ([]domain.Unblock, error)
	CreateUnblock(ctx context.Context, u domain.Unblock) (domain.Unblock, error)
}

// EnforcementRunner is the part of the enforcement runner the services use.
type EnforcementRunner interface {
	View() enforce.View
	Kick()
}

// Enforcement is the dashboard's side of blocking: the router's state and
// "Unblock for today".
type Enforcement struct {
	store  EnforcementStore
	quotas QuotaStates
	runner EnforcementRunner
	log    *slog.Logger
	now    func() time.Time
}

// NewEnforcement returns the enforcement service.
func NewEnforcement(s EnforcementStore, q QuotaStates, r EnforcementRunner, log *slog.Logger, now func() time.Time) *Enforcement {
	return &Enforcement{store: s, quotas: q, runner: r, log: log, now: now}
}

// View returns the runner's current picture.
func (e *Enforcement) View() enforce.View { return e.runner.View() }

// Unblock lifts a person's current block of an enforced group until the
// block's end (for a daily quota, the next reset). It is logged with the
// dashboard user, stored, and applied at once.
func (e *Enforcement) Unblock(ctx context.Context, user string, person domain.PersonID, group domain.GroupID) (domain.Unblock, error) {
	ok, err := e.store.PersonExists(ctx, person)
	if err != nil {
		return domain.Unblock{}, err
	}
	if !ok {
		return domain.Unblock{}, domain.Problems{"person_id": "unknown person"}.Err()
	}
	g, err := e.store.GetGroup(ctx, group)
	if err != nil {
		return domain.Unblock{}, err
	}
	if g.Mode != domain.ModeEnforce {
		return domain.Unblock{}, domain.Problems{"group_id": "the group is in shadow mode; nothing is blocked"}.Err()
	}
	now := e.now()
	states, err := e.quotas.States(ctx, domain.MinuteOf(now))
	if err != nil {
		return domain.Unblock{}, err
	}
	var until time.Time
	for _, s := range states {
		if s.Person == person && s.Group == group && s.Blocked {
			until = s.BlockedUntil.Time()
		}
	}
	if !until.After(now) {
		return domain.Unblock{}, domain.Problems{"group_id": "the group is not blocked"}.Err()
	}
	active, err := e.store.Unblocks(ctx, now)
	if err != nil {
		return domain.Unblock{}, err
	}
	for _, u := range active {
		if u.Person == person && u.Group == group && !u.Until.Before(until) {
			return domain.Unblock{}, fmt.Errorf("already unblocked until %s: %w", u.Until.UTC().Format(time.RFC3339), domain.ErrConflict)
		}
	}
	u, err := e.store.CreateUnblock(ctx, domain.Unblock{Person: person, Group: group, CreatedAt: now, Until: until, CreatedBy: user})
	if err != nil {
		return domain.Unblock{}, err
	}
	e.log.Info("unblocked for today", "person", person, "group", g.Name, "until", until.UTC().Format(time.RFC3339), "by", user)
	e.runner.Kick()
	return u, nil
}
