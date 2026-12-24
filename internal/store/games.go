package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

const roundColumns = `id, person_id, group_id, game, status, rewarded, started_at, expires_at, finished_at, asked_at_ms, seq, state`

func scanRound(sc scanner) (domain.GameRound, error) {
	var r domain.GameRound
	var group sql.NullInt64
	var started, expires, finished, asked int64
	var state string
	err := sc.Scan(&r.ID, &r.Person, &group, &r.Game, &r.Status, &r.Rewarded, &started, &expires, &finished, &asked, &r.Seq, &state)
	if err != nil {
		return r, err
	}
	if group.Valid {
		g := domain.GroupID(group.Int64)
		r.Group = &g
	}
	r.StartedAt, r.ExpiresAt, r.FinishedAt = unixOrZero(started), unixOrZero(expires), unixOrZero(finished)
	r.AskedAt = time.UnixMilli(asked).UTC()
	r.State = []byte(state)
	return r, nil
}

// CreateRound stores a new active round. A person with an active round
// already gets ErrConflict (one round at a time).
func (s *Store) CreateRound(ctx context.Context, r domain.GameRound) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO game_rounds (`+roundColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
		r.ID, r.Person, r.Group, r.Game, domain.RoundActive, boolInt(r.Rewarded), r.StartedAt.Unix(), r.ExpiresAt.Unix(),
		r.AskedAt.UnixMilli(), r.Seq, string(r.State))
	if isUniqueViolation(err) {
		return fmt.Errorf("a round is already running: %w", domain.ErrConflict)
	}
	return err
}

// GetRound returns a round or ErrNotFound.
func (s *Store) GetRound(ctx context.Context, id string) (domain.GameRound, error) {
	r, err := scanRound(s.db.QueryRowContext(ctx, `SELECT `+roundColumns+` FROM game_rounds WHERE id = ?`, id))
	return r, notFound(err)
}

// ActiveRound returns the person's active round; ok is false without one.
func (s *Store) ActiveRound(ctx context.Context, person domain.PersonID) (domain.GameRound, bool, error) {
	r, err := scanRound(s.db.QueryRowContext(ctx, `SELECT `+roundColumns+` FROM game_rounds WHERE person_id = ? AND status = 'active'`, person))
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	return r, err == nil, err
}

// FinishRound ends an active round without a win (expired, abandoned). It
// reports whether the round was still active.
func (s *Store) FinishRound(ctx context.Context, id string, status domain.RoundStatus, at time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE game_rounds SET status = ?, finished_at = ? WHERE id = ? AND status = 'active'`,
		status, at.Unix(), id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ReplaceState writes a round's state if the round is still active and its
// state is still old. It reports whether it was written.
func (s *Store) ReplaceState(ctx context.Context, id string, old, state []byte) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE game_rounds SET state = ? WHERE id = ? AND state = ? AND status = 'active'`,
		string(state), id, string(old))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// AnswerCommit is what one answer writes.
type AnswerCommit struct {
	// Round is the round after the answer; PrevSeq is the question it
	// answered, which must still be the stored one.
	Round   domain.GameRound
	PrevSeq int
	Fact    domain.FactStat
	// Grant, when set, is added unless the person already has MaxGrants
	// grants for the group created since GrantsSince (0 = no limit).
	Grant       *domain.Grant
	MaxGrants   int
	GrantsSince time.Time
}

// SaveAnswer writes an answer atomically. The round must still be active
// at PrevSeq, otherwise nothing is written and ErrConflict is returned (a
// concurrent or replayed answer). It reports whether the grant was added.
func (s *Store) SaveAnswer(ctx context.Context, c AnswerCommit) (granted bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		r := c.Round
		res, err := tx.ExecContext(ctx, `
			UPDATE game_rounds SET status = ?, finished_at = ?, asked_at_ms = ?, seq = ?, state = ?
			WHERE id = ? AND seq = ? AND status = 'active'`,
			r.Status, unixOf(r.FinishedAt), r.AskedAt.UnixMilli(), r.Seq, string(r.State), r.ID, c.PrevSeq)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("the question was already answered: %w", domain.ErrConflict)
		}
		f := c.Fact
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO game_facts (person_id, game, fact, attempts, wrong, streak, total_ms, last_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (person_id, game, fact) DO UPDATE SET attempts = excluded.attempts, wrong = excluded.wrong,
				streak = excluded.streak, total_ms = excluded.total_ms, last_at = excluded.last_at`,
			r.Person, f.Game, f.Fact, f.Attempts, f.Wrong, f.Streak, f.TotalMS, f.LastAt.Unix()); err != nil {
			return err
		}
		if c.Grant == nil {
			return nil
		}
		g := c.Grant
		if c.MaxGrants > 0 {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM grants WHERE person_id = ? AND group_id = ? AND created_at >= ?`,
				g.Person, g.Group, c.GrantsSince.Unix()).Scan(&n); err != nil {
				return err
			}
			if n >= c.MaxGrants {
				return nil
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO grants (person_id, group_id, round_id, created_at, start, until) VALUES (?, ?, ?, ?, ?, ?)`,
			g.Person, g.Group, g.RoundID, g.CreatedAt.Unix(), g.Start.Unix(), g.Until.Unix()); err != nil {
			return err
		}
		granted = true
		return nil
	})
	return granted, err
}

// FactStats returns a person's statistics for a game.
func (s *Store) FactStats(ctx context.Context, person domain.PersonID, game string) ([]domain.FactStat, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT fact, attempts, wrong, streak, total_ms, last_at FROM game_facts WHERE person_id = ? AND game = ? ORDER BY fact`,
		person, game)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.FactStat
	for rows.Next() {
		f := domain.FactStat{Game: game}
		var last int64
		if err := rows.Scan(&f.Fact, &f.Attempts, &f.Wrong, &f.Streak, &f.TotalMS, &last); err != nil {
			return nil, err
		}
		f.LastAt = unixOrZero(last)
		out = append(out, f)
	}
	return out, rows.Err()
}

func scanGrants(rows *sql.Rows) ([]domain.Grant, error) {
	defer rows.Close()
	var out []domain.Grant
	for rows.Next() {
		var g domain.Grant
		var created, start, until int64
		if err := rows.Scan(&g.ID, &g.Person, &g.Group, &g.RoundID, &created, &start, &until); err != nil {
			return nil, err
		}
		g.CreatedAt, g.Start, g.Until = unixOrZero(created), unixOrZero(start), unixOrZero(until)
		out = append(out, g)
	}
	return out, rows.Err()
}

const grantColumns = `id, person_id, group_id, round_id, created_at, start, until`

// Grants returns the grants that last beyond at, by start.
func (s *Store) Grants(ctx context.Context, at time.Time) ([]domain.Grant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+grantColumns+` FROM grants WHERE until > ? ORDER BY start, id`, at.Unix())
	if err != nil {
		return nil, err
	}
	return scanGrants(rows)
}

// GrantsOverlapping returns the grants overlapping [from, to), by start.
func (s *Store) GrantsOverlapping(ctx context.Context, from, to time.Time) ([]domain.Grant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+grantColumns+` FROM grants WHERE start < ? AND until > ? ORDER BY start, id`,
		to.Unix(), from.Unix())
	if err != nil {
		return nil, err
	}
	return scanGrants(rows)
}

// CountGrants counts a person's grants for a group created since since.
func (s *Store) CountGrants(ctx context.Context, person domain.PersonID, group domain.GroupID, since time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM grants WHERE person_id = ? AND group_id = ? AND created_at >= ?`,
		person, group, since.Unix()).Scan(&n)
	return n, err
}
