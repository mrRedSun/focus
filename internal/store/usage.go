package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// PollCommit is everything one successful poll writes, atomically, so the
// query log cursor never advances without the data it covered.
type PollCommit struct {
	Sightings []domain.DeviceSighting
	Usage     []domain.UsageDelta
	Status    domain.CollectorStatus
	// Shared is what changed in the shared address table this poll.
	Shared domain.SharedChanges
	// SharedSummary replaces the per-group counts of the shared table.
	SharedSummary []domain.SharedGroupCount
	// Collisions replaces the per-group collision causes.
	Collisions []domain.GroupCollision
}

// CommitPoll upserts devices, adds the usage deltas, writes the shared
// address table's changes and stores the status.
// Usage for a device without a sighting is an error.
//
// Only devices assigned to a person get per-minute usage, and only from the
// minute they were assigned. Unassigned devices keep their identity, last
// sighting and the last time they touched each group; ignored devices keep
// nothing but their identity.
func (s *Store) CommitPoll(ctx context.Context, c PollCommit) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		devices := make(map[domain.DeviceKey]sightedDevice, len(c.Sightings))
		for _, sg := range c.Sightings {
			d, err := upsertSighting(ctx, tx, sg)
			if err != nil {
				return fmt.Errorf("upsert device %s: %w", sg.Key, err)
			}
			devices[sg.Key] = d
		}
		usage, err := tx.PrepareContext(ctx, `
			INSERT INTO usage_minutes (device_id, group_id, minute, bytes, ambiguous_bytes, ambiguous_addrs, shared_bytes, shared_lookup, marker_lookup)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (device_id, group_id, minute) DO UPDATE SET
				bytes = bytes + excluded.bytes,
				ambiguous_bytes = ambiguous_bytes + excluded.ambiguous_bytes,
				shared_bytes = shared_bytes + excluded.shared_bytes,
				ambiguous_addrs = MAX(ambiguous_addrs, excluded.ambiguous_addrs),
				shared_lookup = MAX(shared_lookup, excluded.shared_lookup),
				marker_lookup = MAX(marker_lookup, excluded.marker_lookup)`)
		if err != nil {
			return err
		}
		defer usage.Close()
		touched, err := tx.PrepareContext(ctx, touchGroupSQL)
		if err != nil {
			return err
		}
		defer touched.Close()
		for _, u := range c.Usage {
			d, ok := devices[u.Device]
			switch {
			case !ok:
				return fmt.Errorf("usage for unknown device %s", u.Device)
			case d.ignored:
				continue
			case !d.assigned:
				if _, err := touched.ExecContext(ctx, d.id, u.Group, u.Minute.Time().Unix()); err != nil {
					return err
				}
			case u.Minute >= d.usageFrom:
				_, err := usage.ExecContext(ctx, d.id, u.Group, u.Minute, u.Bytes, u.AmbiguousBytes, u.AmbiguousAddrs,
					u.SharedBytes, boolInt(u.SharedLookup), boolInt(u.MarkerLookup))
				if err != nil {
					return err
				}
			}
		}
		if err := writeShared(ctx, tx, c.Shared); err != nil {
			return fmt.Errorf("shared addresses: %w", err)
		}
		if err := writeSharedSummary(ctx, tx, c.SharedSummary); err != nil {
			return fmt.Errorf("shared address summary: %w", err)
		}
		if err := writeCollisions(ctx, tx, c.Collisions); err != nil {
			return fmt.Errorf("collisions: %w", err)
		}
		return writeStatus(ctx, tx, c.Status)
	})
}

const touchGroupSQL = `
	INSERT INTO device_groups (device_id, group_id, last_seen) VALUES (?, ?, ?)
	ON CONFLICT (device_id, group_id) DO UPDATE SET last_seen = MAX(last_seen, excluded.last_seen)`

// sightedDevice is what CommitPoll needs to know about a sighted device.
type sightedDevice struct {
	id       domain.DeviceID
	assigned bool
	ignored  bool
	// usageFrom is the first minute whose usage is stored.
	usageFrom domain.Minute
}

// upsertSighting creates the device or refreshes its address and last
// sighting; an ignored device is left untouched.
func upsertSighting(ctx context.Context, tx *sql.Tx, sg domain.DeviceSighting) (sightedDevice, error) {
	var d sightedDevice
	var assignedAt int64
	err := tx.QueryRowContext(ctx, `SELECT id, person_id IS NOT NULL, ignored, assigned_at FROM devices WHERE kind = ? AND ident = ?`,
		sg.Key.Kind, sg.Key.Ident).Scan(&d.id, &d.assigned, &d.ignored, &assignedAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		err = tx.QueryRowContext(ctx, `
			INSERT INTO devices (kind, ident, hostname, last_ip, first_seen, last_seen) VALUES (?, ?, ?, ?, ?, ?)
			RETURNING id`, sg.Key.Kind, sg.Key.Ident, sg.Hostname, sg.IP.String(), sg.At.Unix(), sg.At.Unix()).Scan(&d.id)
		return d, err
	case err != nil:
		return d, err
	case d.ignored:
		return d, nil
	}
	d.usageFrom = domain.MinuteOf(time.Unix(assignedAt, 0))
	_, err = tx.ExecContext(ctx, `
		UPDATE devices SET
			hostname = CASE WHEN ? <> '' THEN ? ELSE hostname END,
			last_ip = ?,
			first_seen = CASE WHEN first_seen = 0 THEN ? ELSE first_seen END,
			last_seen = MAX(last_seen, ?)
		WHERE id = ?`, sg.Hostname, sg.Hostname, sg.IP.String(), sg.At.Unix(), sg.At.Unix(), d.id)
	return d, err
}

// UsageMinutes returns raw rows in r ordered by device, group and minute.
func (s *Store) UsageMinutes(ctx context.Context, r domain.MinuteRange) ([]domain.UsageMinute, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT device_id, group_id, minute, bytes, ambiguous_bytes, ambiguous_addrs, shared_bytes, shared_lookup, marker_lookup, active, exempt
		FROM usage_minutes WHERE minute >= ? AND minute < ?
		ORDER BY device_id, group_id, minute`, r.From, r.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.UsageMinute
	for rows.Next() {
		var u domain.UsageMinute
		if err := rows.Scan(&u.Device, &u.Group, &u.Minute, &u.Bytes, &u.AmbiguousBytes, &u.AmbiguousAddrs, &u.SharedBytes,
			&u.SharedLookup, &u.MarkerLookup, &u.Active, &u.Exempt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ChargedMinutes returns charged minutes in r ordered by person, group and
// minute.
func (s *Store) ChargedMinutes(ctx context.Context, r domain.MinuteRange) ([]domain.ChargedMinute, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT person_id, group_id, minute FROM charged_minutes
		WHERE minute >= ? AND minute < ? ORDER BY person_id, group_id, minute`, r.From, r.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ChargedMinute
	for rows.Next() {
		var c domain.ChargedMinute
		if err := rows.Scan(&c.Person, &c.Group, &c.Minute); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Recomputed is the derived data for a range.
type Recomputed struct {
	// Range is where outcomes and charged minutes are replaced.
	Range domain.MinuteRange
	// Outcomes carry Device, Group, Minute, Active and Exempt for raw rows
	// in Range.
	Outcomes []domain.UsageMinute
	Charged  []domain.ChargedMinute
	Blocks   []BlockRewrite
}

// BlockRewrite replaces a person's would-be blocks of a group that start in
// Starts.
type BlockRewrite struct {
	Person domain.PersonID
	Group  domain.GroupID
	Starts domain.MinuteRange
	Blocks []domain.WouldBeBlock
}

// SaveRecompute replaces the derived data for a range in one transaction.
func (s *Store) SaveRecompute(ctx context.Context, r Recomputed) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE usage_minutes SET active = 0, exempt = 0 WHERE minute >= ? AND minute < ?`, r.Range.From, r.Range.To); err != nil {
			return err
		}
		upd, err := tx.PrepareContext(ctx, `UPDATE usage_minutes SET active = ?, exempt = ? WHERE device_id = ? AND group_id = ? AND minute = ?`)
		if err != nil {
			return err
		}
		defer upd.Close()
		for _, o := range r.Outcomes {
			if !o.Active && !o.Exempt {
				continue
			}
			if _, err := upd.ExecContext(ctx, boolInt(o.Active), boolInt(o.Exempt), o.Device, o.Group, o.Minute); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM charged_minutes WHERE minute >= ? AND minute < ?`, r.Range.From, r.Range.To); err != nil {
			return err
		}
		ins, err := tx.PrepareContext(ctx, `INSERT INTO charged_minutes (person_id, group_id, minute) VALUES (?, ?, ?)`)
		if err != nil {
			return err
		}
		defer ins.Close()
		for _, c := range r.Charged {
			if _, err := ins.ExecContext(ctx, c.Person, c.Group, c.Minute); err != nil {
				return err
			}
		}
		for _, w := range r.Blocks {
			if _, err := tx.ExecContext(ctx, `DELETE FROM would_be_blocks WHERE person_id = ? AND group_id = ? AND start_min >= ? AND start_min < ?`,
				w.Person, w.Group, w.Starts.From, w.Starts.To); err != nil {
				return err
			}
			for _, b := range w.Blocks {
				_, err := tx.ExecContext(ctx, `
					INSERT INTO would_be_blocks (person_id, group_id, start_min, end_min, used_min, limit_min, model)
					VALUES (?, ?, ?, ?, ?, ?, ?)`, b.Person, b.Group, b.Start, b.End, b.UsedMin, b.LimitMin, b.Model)
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// Blocks returns would-be blocks that overlap r, by start.
func (s *Store) Blocks(ctx context.Context, r domain.MinuteRange) ([]domain.WouldBeBlock, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT person_id, group_id, start_min, end_min, used_min, limit_min, model
		FROM would_be_blocks WHERE start_min < ? AND end_min > ? ORDER BY start_min, person_id, group_id`, r.To, r.From)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.WouldBeBlock
	for rows.Next() {
		var b domain.WouldBeBlock
		if err := rows.Scan(&b.Person, &b.Group, &b.Start, &b.End, &b.UsedMin, &b.LimitMin, &b.Model); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Prune deletes raw minutes and unassigned devices' group sightings before
// rawBefore, and charged minutes and blocks before chargedBefore.
func (s *Store) Prune(ctx context.Context, rawBefore, chargedBefore domain.Minute) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, q := range []struct {
			sql string
			arg any
		}{
			{`DELETE FROM usage_minutes WHERE minute < ?`, rawBefore},
			{`DELETE FROM device_groups WHERE last_seen < ?`, rawBefore.Time().Unix()},
			{`DELETE FROM charged_minutes WHERE minute < ?`, chargedBefore},
			{`DELETE FROM would_be_blocks WHERE end_min < ?`, chargedBefore},
			{`DELETE FROM enforced_blocks WHERE end_min < ?`, chargedBefore},
			{`DELETE FROM grants WHERE created_at < ?`, chargedBefore.Time().Unix()},
			{`DELETE FROM game_rounds WHERE status <> 'active' AND started_at < ?`, rawBefore.Time().Unix()},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.arg); err != nil {
				return err
			}
		}
		return nil
	})
}
