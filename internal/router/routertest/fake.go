// Package routertest provides a scripted router.Link for tests.
package routertest

import (
	"context"
	"errors"
	"sync"

	"github.com/mrRedSun/focus/internal/router"
)

// Step is one scripted response.
type Step struct {
	Snapshot router.Snapshot
	Err      error
}

// Fake returns its steps in order and records the cursors it was given.
type Fake struct {
	mu      sync.Mutex
	steps   []Step
	cursors []router.Cursor
	closed  bool
}

// New returns a fake with the given steps.
func New(steps ...Step) *Fake { return &Fake{steps: steps} }

// Push appends steps.
func (f *Fake) Push(steps ...Step) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps = append(f.steps, steps...)
}

// Snapshot returns the next step; it fails when the script is exhausted.
func (f *Fake) Snapshot(_ context.Context, c router.Cursor) (router.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cursors = append(f.cursors, c)
	if len(f.steps) == 0 {
		return router.Snapshot{}, errors.New("routertest: no more scripted snapshots")
	}
	s := f.steps[0]
	f.steps = f.steps[1:]
	return s.Snapshot, s.Err
}

// Cursors returns the cursors passed to Snapshot so far.
func (f *Fake) Cursors() []router.Cursor {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]router.Cursor(nil), f.cursors...)
}

// Close marks the fake closed.
func (f *Fake) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

// Closed reports whether Close was called.
func (f *Fake) Closed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

var _ router.Link = (*Fake)(nil)
