package store

import (
	"context"
	"fmt"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

var errNotFound = domain.ErrNotFound

// ListPeople returns everyone, by name.
func (s *Store) ListPeople(ctx context.Context) ([]domain.Person, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM people ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Person
	for rows.Next() {
		var p domain.Person
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreatePerson adds a person; a duplicate name is ErrConflict.
func (s *Store) CreatePerson(ctx context.Context, name string, at time.Time) (domain.Person, error) {
	var id domain.PersonID
	err := s.db.QueryRowContext(ctx, `INSERT INTO people (name, created_at) VALUES (?, ?) RETURNING id`, name, at.Unix()).Scan(&id)
	if isUniqueViolation(err) {
		return domain.Person{}, fmt.Errorf("a person named %q already exists: %w", name, domain.ErrConflict)
	}
	if err != nil {
		return domain.Person{}, err
	}
	return domain.Person{ID: id, Name: name}, nil
}

// PersonExists reports whether id exists.
func (s *Store) PersonExists(ctx context.Context, id domain.PersonID) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM people WHERE id = ?`, id).Scan(&n)
	return n > 0, err
}
