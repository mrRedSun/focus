package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mrRedSun/focus/internal/domain"
)

// PollCommit is everything one successful poll writes, atomically, so the
// query log cursor never advances without the data it covered.
type PollCommit struct {
	Sightings []domain.DeviceSighting
	Usage     []domain.UsageDelta
	Status    domain.CollectorStatus
}

// CommitPoll upserts devices, adds the usage deltas and stores the status.
// Usage for a device without a sighting is an error.
func (s *Store) CommitPoll(ctx context.Context, c PollCommit) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		ids := make(map[domain.DeviceKey]domain.DeviceID, len(c.Sightings))
		for _, sg := range c.Sightings {
			var id domain.DeviceID
			err := tx.QueryRowContext(ctx, `
				INSERT INTO devices (kind, ident, hostname, last_ip, first_seen, last_seen)
				VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT (kind, ident) DO UPDATE SET
					hostname = CASE WHEN excluded.hostname <> '' THEN excluded.hostname ELSE devices.hostname END,
					last_ip = excluded.last_ip,
					last_seen = MAX(devices.last_seen, excluded.last_seen)
				RETURNING id`,
				sg.Key.Kind, sg.Key.Ident, sg.Hostname, sg.IP.String(), sg.At.Unix(), sg.At.Unix()).Scan(&id)
			if err != nil {
				return fmt.Errorf("upsert device %s: %w", sg.Key, err)
			}
			ids[sg.Key] = id
		}
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO usage_minutes (device_id, group_id, minute, bytes, ambiguous_bytes, ambiguous_addrs, shared_lookup, marker_lookup)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (device_id, group_id, minute) DO UPDATE SET
				bytes = bytes + excluded.bytes,
				ambiguous_bytes = ambiguous_bytes + excluded.ambiguous_bytes,
				ambiguous_addrs = MAX(ambiguous_addrs, excluded.ambiguous_addrs),
				shared_lookup = MAX(shared_lookup, excluded.shared_lookup),
				marker_lookup = MAX(marker_lookup, excluded.marker_lookup)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, u := range c.Usage {
			id, ok := ids[u.Device]
			if !ok {
				return fmt.Errorf("usage for unknown device %s", u.Device)
			}
			_, err := stmt.ExecContext(ctx, id, u.Group, u.Minute, u.Bytes, u.AmbiguousBytes, u.AmbiguousAddrs,
				boolInt(u.SharedLookup), boolInt(u.MarkerLookup))
			if err != nil {
				return err
			}
		}
		return writeStatus(ctx, tx, c.Status)
	})
}

// UsageMinutes returns raw rows in r ordered by device, group and minute.
func (s *Store) UsageMinutes(ctx context.Context, r domain.MinuteRange) ([]domain.UsageMinute, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT device_id, group_id, minute, bytes, ambiguous_bytes, ambiguous_addrs, shared_lookup, marker_lookup, active, exempt
		FROM usage_minutes WHERE minute >= ? AND minute < ?
		ORDER BY device_id, group_id, minute`, r.From, r.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.UsageMinute
	for rows.Next() {
		var u domain.UsageMinute
		if err := rows.Scan(&u.Device, &u.Group, &u.Minute, &u.Bytes, &u.AmbiguousBytes, &u.AmbiguousAddrs,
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
	// BlockStarts is where would-be blocks are replaced (by start minute).
	BlockStarts domain.MinuteRange
	Blocks      []domain.WouldBeBlock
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
		if _, err := tx.ExecContext(ctx, `DELETE FROM would_be_blocks WHERE start_min >= ? AND start_min < ?`, r.BlockStarts.From, r.BlockStarts.To); err != nil {
			return err
		}
		for _, b := range r.Blocks {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO would_be_blocks (person_id, group_id, start_min, end_min, used_min, limit_min, model)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, b.Person, b.Group, b.Start, b.End, b.UsedMin, b.LimitMin, b.Model)
			if err != nil {
				return err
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

// Prune deletes raw minutes before rawBefore and charged minutes and
// blocks before chargedBefore.
func (s *Store) Prune(ctx context.Context, rawBefore, chargedBefore domain.Minute) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, q := range []struct {
			sql string
			arg domain.Minute
		}{
			{`DELETE FROM usage_minutes WHERE minute < ?`, rawBefore},
			{`DELETE FROM charged_minutes WHERE minute < ?`, chargedBefore},
			{`DELETE FROM would_be_blocks WHERE end_min < ?`, chargedBefore},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.arg); err != nil {
				return err
			}
		}
		return nil
	})
}
