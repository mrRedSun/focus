package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

const groupColumns = `id, name, active_bytes_per_min, audio_max_bytes_per_min, exempt_marker_window_min,
	foreground_window_min, gap_bridge_min, quota_model, limit_min, reset_at_min, window_min, block_min, mode, reward_min, reward_rounds`

func scanGroup(sc scanner) (domain.Group, error) {
	var g domain.Group
	err := sc.Scan(&g.ID, &g.Name, &g.Detection.ActiveBytesPerMin, &g.Detection.AudioMaxBytesPerMin,
		&g.Detection.ExemptMarkerWindowMin, &g.Detection.ForegroundWindowMin, &g.Detection.GapBridgeMin,
		&g.Quota.Model, &g.Quota.LimitMin, &g.Quota.ResetAt, &g.Quota.WindowMin, &g.Quota.BlockMin, &g.Mode,
		&g.Reward.Minutes, &g.Reward.Rounds)
	return g, err
}

// ListGroups returns every group with its domains, by name.
func (s *Store) ListGroups(ctx context.Context) ([]domain.Group, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+groupColumns+` FROM groups ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var groups []domain.Group
	index := map[domain.GroupID]int{}
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		index[g.ID] = len(groups)
		groups = append(groups, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	drows, err := s.db.QueryContext(ctx, `SELECT group_id, suffix, class FROM group_domains ORDER BY class, suffix`)
	if err != nil {
		return nil, err
	}
	defer drows.Close()
	for drows.Next() {
		var id domain.GroupID
		var d domain.DomainRule
		if err := drows.Scan(&id, &d.Suffix, &d.Class); err != nil {
			return nil, err
		}
		if i, ok := index[id]; ok {
			groups[i].Domains = append(groups[i].Domains, d)
		}
	}
	return groups, drows.Err()
}

// GetGroup returns one group or ErrNotFound.
func (s *Store) GetGroup(ctx context.Context, id domain.GroupID) (domain.Group, error) {
	groups, err := s.ListGroups(ctx)
	if err != nil {
		return domain.Group{}, err
	}
	for _, g := range groups {
		if g.ID == id {
			return g, nil
		}
	}
	return domain.Group{}, errNotFound
}

// CreateGroup inserts a validated group.
func (s *Store) CreateGroup(ctx context.Context, g domain.Group, at time.Time) (domain.Group, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `
			INSERT INTO groups (name, active_bytes_per_min, audio_max_bytes_per_min, exempt_marker_window_min,
				foreground_window_min, gap_bridge_min, quota_model, limit_min, reset_at_min, window_min, block_min, mode,
				reward_min, reward_rounds, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, groupArgs(g, at)...).Scan(&g.ID)
		if err != nil {
			return groupConflict(err, g)
		}
		return replaceDomains(ctx, tx, g)
	})
	return g, err
}

// UpdateGroup replaces a group's settings and domains.
func (s *Store) UpdateGroup(ctx context.Context, g domain.Group, at time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		args := append(groupArgs(g, at), g.ID)
		res, err := tx.ExecContext(ctx, `
			UPDATE groups SET name = ?, active_bytes_per_min = ?, audio_max_bytes_per_min = ?,
				exempt_marker_window_min = ?, foreground_window_min = ?, gap_bridge_min = ?, quota_model = ?,
				limit_min = ?, reset_at_min = ?, window_min = ?, block_min = ?, mode = ?,
				reward_min = ?, reward_rounds = ?, updated_at = ?
			WHERE id = ?`, args...)
		if err != nil {
			return groupConflict(err, g)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errNotFound
		}
		return replaceDomains(ctx, tx, g)
	})
}

// SeedGroups inserts groups when the table is empty and reports whether it
// did.
func (s *Store) SeedGroups(ctx context.Context, groups []domain.Group, at time.Time) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM groups`).Scan(&n); err != nil || n > 0 {
		return false, err
	}
	for _, g := range groups {
		if _, err := s.CreateGroup(ctx, g, at); err != nil {
			return false, fmt.Errorf("seed group %s: %w", g.Name, err)
		}
	}
	return true, nil
}

func groupArgs(g domain.Group, at time.Time) []any {
	return []any{g.Name, g.Detection.ActiveBytesPerMin, g.Detection.AudioMaxBytesPerMin,
		g.Detection.ExemptMarkerWindowMin, g.Detection.ForegroundWindowMin, g.Detection.GapBridgeMin,
		g.Quota.Model, g.Quota.LimitMin, int(g.Quota.ResetAt), g.Quota.WindowMin, g.Quota.BlockMin, mode(g.Mode),
		reward(g.Reward).Minutes, reward(g.Reward).Rounds, at.Unix()}
}

// reward stores a zero reward as the default.
func reward(r domain.Reward) domain.Reward {
	if r == (domain.Reward{}) {
		return domain.DefaultReward
	}
	return r
}

// mode stores a zero mode as shadow.
func mode(m domain.EnforcementMode) domain.EnforcementMode {
	if m == "" {
		return domain.ModeShadow
	}
	return m
}

func replaceDomains(ctx context.Context, tx *sql.Tx, g domain.Group) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM group_domains WHERE group_id = ?`, g.ID); err != nil {
		return err
	}
	for _, d := range g.Domains {
		_, err := tx.ExecContext(ctx, `INSERT INTO group_domains (group_id, suffix, class) VALUES (?, ?, ?)`, g.ID, d.Suffix, d.Class)
		if isUniqueViolation(err) {
			return fmt.Errorf("domain %s already belongs to another group: %w", d.Suffix, domain.ErrConflict)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func groupConflict(err error, g domain.Group) error {
	if isUniqueViolation(err) {
		return fmt.Errorf("a group named %q already exists: %w", g.Name, domain.ErrConflict)
	}
	return err
}
