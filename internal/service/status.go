package service

import (
	"context"
	"fmt"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/store"
)

// StatusStore is the persistence the status service needs.
type StatusStore interface {
	CollectorStatus(ctx context.Context) (domain.CollectorStatus, error)
	SharedSummary(ctx context.Context) ([]store.SharedGroupStat, error)
	Collisions(ctx context.Context) ([]store.GroupCollisions, error)
	Ping(ctx context.Context) error
}

// Status reports collector health.
type Status struct {
	store    StatusStore
	settings StatusSettings
	now      func() time.Time
}

// StatusSettings is the configuration the status view reports.
type StatusSettings struct {
	PollInterval time.Duration
	// SharedFallback says whether flows are attributed through the shared
	// address table.
	SharedFallback bool
}

// NewStatus returns the status service.
func NewStatus(s StatusStore, settings StatusSettings, now func() time.Time) *Status {
	return &Status{store: s, settings: settings, now: now}
}

// CollectorView is the collector status with derived readiness.
type CollectorView struct {
	domain.CollectorStatus
	PollInterval   time.Duration
	Ready          bool
	SharedFallback bool
	// SharedGroups are the shared address table's counts per group.
	SharedGroups []store.SharedGroupStat
	// Collisions are, per group, the causes that make its addresses
	// ambiguous in the shared address table.
	Collisions []store.GroupCollisions
}

// Collector returns the collector status.
func (s *Status) Collector(ctx context.Context) (CollectorView, error) {
	st, err := s.store.CollectorStatus(ctx)
	if err != nil {
		return CollectorView{}, err
	}
	groups, err := s.store.SharedSummary(ctx)
	if err != nil {
		return CollectorView{}, err
	}
	collisions, err := s.store.Collisions(ctx)
	if err != nil {
		return CollectorView{}, err
	}
	return CollectorView{
		CollectorStatus: st, PollInterval: s.settings.PollInterval, Ready: s.fresh(st),
		SharedFallback: s.settings.SharedFallback, SharedGroups: groups, Collisions: collisions,
	}, nil
}

// Ready returns nil when the database answers and the last successful
// poll is younger than three poll intervals.
func (s *Status) Ready(ctx context.Context) error {
	if err := s.store.Ping(ctx); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	st, err := s.store.CollectorStatus(ctx)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	if !s.fresh(st) {
		if st.LastSuccessAt.IsZero() {
			return fmt.Errorf("no successful poll yet")
		}
		return fmt.Errorf("last successful poll %s ago", s.now().Sub(st.LastSuccessAt).Round(time.Second))
	}
	return nil
}

func (s *Status) fresh(st domain.CollectorStatus) bool {
	return !st.LastSuccessAt.IsZero() && s.now().Sub(st.LastSuccessAt) < 3*s.settings.PollInterval
}
