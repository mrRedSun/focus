package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/netip"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

const deviceColumns = `id, kind, ident, label, hostname, person_id, last_ip, first_seen, last_seen, claimed_by, ignored, assigned_at`

type scanner interface{ Scan(...any) error }

func scanDevice(sc scanner) (domain.Device, error) {
	var d domain.Device
	var person *int64
	var lastIP string
	var first, last, assigned int64
	if err := sc.Scan(&d.ID, &d.Key.Kind, &d.Key.Ident, &d.Label, &d.Hostname, &person, &lastIP, &first, &last, &d.ClaimedBy,
		&d.Ignored, &assigned); err != nil {
		return d, err
	}
	if person != nil {
		p := domain.PersonID(*person)
		d.PersonID = &p
	}
	d.LastIP, _ = netip.ParseAddr(lastIP)
	d.FirstSeen, d.LastSeen, d.AssignedAt = unixOrZero(first), unixOrZero(last), unixOrZero(assigned)
	return d, nil
}

// ListDevices returns every device, most recently seen first.
func (s *Store) ListDevices(ctx context.Context) ([]domain.Device, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+deviceColumns+` FROM devices ORDER BY last_seen DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDevice returns one device or ErrNotFound.
func (s *Store) GetDevice(ctx context.Context, id domain.DeviceID) (domain.Device, error) {
	d, err := scanDevice(s.db.QueryRowContext(ctx, `SELECT `+deviceColumns+` FROM devices WHERE id = ?`, id))
	return d, notFound(err)
}

// DeviceByKey returns the device with this identity or ErrNotFound.
func (s *Store) DeviceByKey(ctx context.Context, key domain.DeviceKey) (domain.Device, error) {
	d, err := scanDevice(s.db.QueryRowContext(ctx, `SELECT `+deviceColumns+` FROM devices WHERE kind = ? AND ident = ?`, key.Kind, key.Ident))
	return d, notFound(err)
}

// UpdateDevice sets a device's label and owner (nil clears the owner) at
// time at. Assigning an unassigned device starts its usage from at (no
// history) and ends ignoring it; unassigning deletes its per-minute usage
// and keeps only which groups it touched.
func (s *Store) UpdateDevice(ctx context.Context, id domain.DeviceID, label string, person *domain.PersonID, at time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var assigned bool
		err := tx.QueryRowContext(ctx, `SELECT person_id IS NOT NULL FROM devices WHERE id = ?`, id).Scan(&assigned)
		if err != nil {
			return notFound(err)
		}
		switch {
		case person != nil && !assigned:
			if _, err := tx.ExecContext(ctx, `UPDATE devices SET ignored = 0, assigned_at = ? WHERE id = ?`, at.Unix(), id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM device_groups WHERE device_id = ?`, id); err != nil {
				return err
			}
		case person == nil && assigned:
			if err := forgetUsage(ctx, tx, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE devices SET assigned_at = 0 WHERE id = ?`, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE devices SET label = ?, person_id = ? WHERE id = ?`, label, person, id)
		return err
	})
}

// forgetUsage turns a device's per-minute usage into the last time it
// touched each group, then deletes the usage.
func forgetUsage(ctx context.Context, tx *sql.Tx, id domain.DeviceID) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO device_groups (device_id, group_id, last_seen)
		SELECT device_id, group_id, MAX(minute) * 60 FROM usage_minutes WHERE device_id = ? GROUP BY group_id
		ON CONFLICT (device_id, group_id) DO UPDATE SET last_seen = MAX(last_seen, excluded.last_seen)`, id)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM usage_minutes WHERE device_id = ?`, id)
	return err
}

// SetDeviceIgnored marks a device ignored, deleting everything about it but
// its identity, or ends ignoring it. Only unassigned devices can be ignored.
func (s *Store) SetDeviceIgnored(ctx context.Context, id domain.DeviceID, ignored bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var assigned bool
		err := tx.QueryRowContext(ctx, `SELECT person_id IS NOT NULL FROM devices WHERE id = ?`, id).Scan(&assigned)
		if err != nil {
			return notFound(err)
		}
		if !ignored {
			_, err := tx.ExecContext(ctx, `UPDATE devices SET ignored = 0 WHERE id = ?`, id)
			return err
		}
		if assigned {
			return fmt.Errorf("device %d is assigned to a person: %w", id, domain.ErrConflict)
		}
		for _, q := range []string{
			`UPDATE devices SET ignored = 1, label = '', hostname = '', last_ip = '', first_seen = 0, last_seen = 0,
				claimed_by = '', assigned_at = 0 WHERE id = ?`,
			`DELETE FROM device_groups WHERE device_id = ?`,
			`DELETE FROM usage_minutes WHERE device_id = ?`,
		} {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeviceGroup is the last time an unassigned device touched a group.
type DeviceGroup struct {
	Device   domain.DeviceID
	Group    domain.GroupID
	LastSeen time.Time
}

// DeviceGroups returns the group sightings of unassigned devices, newest
// first.
func (s *Store) DeviceGroups(ctx context.Context) ([]DeviceGroup, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT device_id, group_id, last_seen FROM device_groups ORDER BY last_seen DESC, device_id, group_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeviceGroup
	for rows.Next() {
		var g DeviceGroup
		var last int64
		if err := rows.Scan(&g.Device, &g.Group, &last); err != nil {
			return nil, err
		}
		g.LastSeen = time.Unix(last, 0).UTC()
		out = append(out, g)
	}
	return out, rows.Err()
}

// Claim is a "this is my device" request.
type Claim struct {
	Key       domain.DeviceKey
	IP        netip.Addr
	Person    domain.PersonID
	Label     string
	ClaimedBy string
	At        time.Time
}

// ClaimDevice creates or updates the device and assigns it. A device that
// was not assigned before stores usage from c.At on (no history) and is no
// longer ignored.
func (s *Store) ClaimDevice(ctx context.Context, c Claim) (domain.Device, error) {
	var id domain.DeviceID
	err := s.tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `
			INSERT INTO devices (kind, ident, label, person_id, last_ip, first_seen, last_seen, claimed_by, assigned_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (kind, ident) DO UPDATE SET
				label = CASE WHEN excluded.label <> '' THEN excluded.label ELSE devices.label END,
				person_id = excluded.person_id,
				last_ip = excluded.last_ip,
				first_seen = CASE WHEN devices.first_seen = 0 THEN excluded.first_seen ELSE devices.first_seen END,
				last_seen = MAX(devices.last_seen, excluded.last_seen),
				claimed_by = excluded.claimed_by,
				ignored = 0,
				assigned_at = CASE WHEN devices.person_id IS NULL THEN excluded.assigned_at ELSE devices.assigned_at END
			RETURNING id`,
			c.Key.Kind, c.Key.Ident, c.Label, c.Person, c.IP.String(), c.At.Unix(), c.At.Unix(), c.ClaimedBy, c.At.Unix()).Scan(&id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM device_groups WHERE device_id = ?`, id)
		return err
	})
	if err != nil {
		return domain.Device{}, err
	}
	return s.GetDevice(ctx, id)
}

// DeviceOwners maps each assigned device to its person.
func (s *Store) DeviceOwners(ctx context.Context) (map[domain.DeviceID]domain.PersonID, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, person_id FROM devices WHERE person_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[domain.DeviceID]domain.PersonID{}
	for rows.Next() {
		var d domain.DeviceID
		var p domain.PersonID
		if err := rows.Scan(&d, &p); err != nil {
			return nil, err
		}
		out[d] = p
	}
	return out, rows.Err()
}
