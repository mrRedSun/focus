package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Sentinel errors that services return and the HTTP layer maps to status
// codes in one place.
var (
	ErrNotFound    = errors.New("not found")
	ErrConflict    = errors.New("conflict")
	ErrUnavailable = errors.New("unavailable")
)

// ValidationError lists invalid fields and why. It matches ErrInvalid with
// errors.Is.
type ValidationError struct {
	Fields map[string]string
}

// ErrInvalid is the sentinel every ValidationError matches.
var ErrInvalid = errors.New("invalid input")

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s: %s", k, e.Fields[k]))
	}
	return "invalid input: " + strings.Join(parts, "; ")
}

// Is makes errors.Is(err, ErrInvalid) true.
func (e *ValidationError) Is(target error) bool { return target == ErrInvalid }

// Problems collects field errors; Err returns nil when there are none.
type Problems map[string]string

// Add records a problem for field unless one is already recorded.
func (p Problems) Add(field, msg string) {
	if _, ok := p[field]; !ok {
		p[field] = msg
	}
}

// Err returns a *ValidationError, or nil when p is empty.
func (p Problems) Err() error {
	if len(p) == 0 {
		return nil
	}
	return &ValidationError{Fields: p}
}
