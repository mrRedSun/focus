package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// CreateUnblock stores an unblock and returns it with its ID.
func (s *Store) CreateUnblock(ctx context.Context, u domain.Unblock) (domain.Unblock, error) {
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO unblocks (person_id, group_id, created_at, until, created_by) VALUES (?, ?, ?, ?, ?) RETURNING id`,
		u.Person, u.Group, u.CreatedAt.Unix(), u.Until.Unix(), u.CreatedBy).Scan(&u.ID)
	return u, err
}

// Unblocks returns the unblocks that last beyond at, oldest first.
func (s *Store) Unblocks(ctx context.Context, at time.Time) ([]domain.Unblock, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, person_id, group_id, created_at, until, created_by FROM unblocks
		WHERE until > ? ORDER BY created_at, id`, at.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Unblock
	for rows.Next() {
		var u domain.Unblock
		var created, until int64
		if err := rows.Scan(&u.ID, &u.Person, &u.Group, &created, &until, &u.CreatedBy); err != nil {
			return nil, err
		}
		u.CreatedAt, u.Until = unixOrZero(created), unixOrZero(until)
		out = append(out, u)
	}
	return out, rows.Err()
}

// RecordEnforcedBlocks stores blocks the router just confirmed: new blocks
// are added, known ones get their last confirmation, end and counts.
func (s *Store) RecordEnforcedBlocks(ctx context.Context, blocks []domain.EnforcedBlock) error {
	if len(blocks) == 0 {
		return nil
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO enforced_blocks (person_id, group_id, start_min, end_min, first_applied, last_applied, addresses, devices)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (person_id, group_id, start_min) DO UPDATE SET
				end_min = excluded.end_min, last_applied = excluded.last_applied,
				addresses = excluded.addresses, devices = excluded.devices`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, b := range blocks {
			if _, err := stmt.ExecContext(ctx, b.Person, b.Group, b.Start, b.End, b.FirstApplied.Unix(), b.LastApplied.Unix(),
				b.Addresses, b.Devices); err != nil {
				return err
			}
		}
		return nil
	})
}

// EnforcedBlocks returns confirmed blocks that overlap r, by start.
func (s *Store) EnforcedBlocks(ctx context.Context, r domain.MinuteRange) ([]domain.EnforcedBlock, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT person_id, group_id, start_min, end_min, first_applied, last_applied, addresses, devices
		FROM enforced_blocks WHERE start_min < ? AND end_min > ? ORDER BY start_min, person_id, group_id`, r.To, r.From)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.EnforcedBlock
	for rows.Next() {
		var b domain.EnforcedBlock
		var first, last int64
		if err := rows.Scan(&b.Person, &b.Group, &b.Start, &b.End, &first, &last, &b.Addresses, &b.Devices); err != nil {
			return nil, err
		}
		b.FirstApplied, b.LastApplied = unixOrZero(first), unixOrZero(last)
		out = append(out, b)
	}
	return out, rows.Err()
}

// EnforcementStatus returns the outcome of the latest apply.
func (s *Store) EnforcementStatus(ctx context.Context) (domain.EnforcementStatus, error) {
	var st domain.EnforcementStatus
	var attempt, success int64
	err := s.db.QueryRowContext(ctx, `
		SELECT state, last_attempt_at, last_success_at, last_error, lan_elements, wg_elements
		FROM enforcement_status WHERE id = 1`).Scan(&st.State, &attempt, &success, &st.LastError, &st.LANElements, &st.WGElements)
	st.LastAttemptAt, st.LastSuccessAt = unixOrZero(attempt), unixOrZero(success)
	return st, err
}

// SaveEnforcementStatus replaces the outcome of the latest apply.
func (s *Store) SaveEnforcementStatus(ctx context.Context, st domain.EnforcementStatus) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE enforcement_status SET state = ?, last_attempt_at = ?, last_success_at = ?, last_error = ?,
			lan_elements = ?, wg_elements = ?
		WHERE id = 1`, st.State, unixOf(st.LastAttemptAt), unixOf(st.LastSuccessAt), st.LastError, st.LANElements, st.WGElements)
	return err
}
