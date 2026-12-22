// Package service holds the application services behind the HTTP API.
// Handlers stay thin: they decode a request, call one service method and
// encode the result.
package service

import (
	"context"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// GroupStore is the persistence for groups.
type GroupStore interface {
	ListGroups(ctx context.Context) ([]domain.Group, error)
	GetGroup(ctx context.Context, id domain.GroupID) (domain.Group, error)
	CreateGroup(ctx context.Context, g domain.Group, at time.Time) (domain.Group, error)
	UpdateGroup(ctx context.Context, g domain.Group, at time.Time) error
}

// Groups edits the domain catalogue, thresholds and quotas. Changes apply
// from the next poll; past days change only after a replay.
type Groups struct {
	store   GroupStore
	now     func() time.Time
	changed func()
}

// NewGroups returns the groups service.
func NewGroups(s GroupStore, now func() time.Time) *Groups { return &Groups{store: s, now: now} }

// OnChange sets a function to call after a group was created or changed
// (the enforcement kick: a group switched to shadow has its block lifted at once).
func (g *Groups) OnChange(f func()) { g.changed = f }

func (g *Groups) notify() {
	if g.changed != nil {
		g.changed()
	}
}

// List returns every group.
func (g *Groups) List(ctx context.Context) ([]domain.Group, error) { return g.store.ListGroups(ctx) }

// Get returns one group.
func (g *Groups) Get(ctx context.Context, id domain.GroupID) (domain.Group, error) {
	return g.store.GetGroup(ctx, id)
}

// Create validates and adds a group.
func (g *Groups) Create(ctx context.Context, in domain.Group) (domain.Group, error) {
	clean, err := in.Normalize()
	if err != nil {
		return domain.Group{}, err
	}
	clean.ID = 0
	created, err := g.store.CreateGroup(ctx, clean, g.now())
	if err == nil {
		g.notify()
	}
	return created, err
}

// Update validates and replaces a group's settings and domains.
func (g *Groups) Update(ctx context.Context, id domain.GroupID, in domain.Group) (domain.Group, error) {
	clean, err := in.Normalize()
	if err != nil {
		return domain.Group{}, err
	}
	clean.ID = id
	if err := g.store.UpdateGroup(ctx, clean, g.now()); err != nil {
		return domain.Group{}, err
	}
	g.notify()
	return g.store.GetGroup(ctx, id)
}

// PeopleStore is the persistence for people.
type PeopleStore interface {
	ListPeople(ctx context.Context) ([]domain.Person, error)
	CreatePerson(ctx context.Context, name string, at time.Time) (domain.Person, error)
}

// People manages people.
type People struct {
	store PeopleStore
	now   func() time.Time
}

// NewPeople returns the people service.
func NewPeople(s PeopleStore, now func() time.Time) *People { return &People{store: s, now: now} }

// List returns everyone.
func (p *People) List(ctx context.Context) ([]domain.Person, error) { return p.store.ListPeople(ctx) }

// Create adds a person.
func (p *People) Create(ctx context.Context, name string) (domain.Person, error) {
	clean, err := domain.ValidatePersonName(name)
	if err != nil {
		return domain.Person{}, err
	}
	return p.store.CreatePerson(ctx, clean, p.now())
}
