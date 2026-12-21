package store

import (
	"context"
	"net/netip"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

const deviceColumns = `id, kind, ident, label, hostname, person_id, last_ip, first_seen, last_seen, claimed_by`

type scanner interface{ Scan(...any) error }

func scanDevice(sc scanner) (domain.Device, error) {
	var d domain.Device
	var person *int64
	var lastIP string
	var first, last int64
	if err := sc.Scan(&d.ID, &d.Key.Kind, &d.Key.Ident, &d.Label, &d.Hostname, &person, &lastIP, &first, &last, &d.ClaimedBy); err != nil {
		return d, err
	}
	if person != nil {
		p := domain.PersonID(*person)
		d.PersonID = &p
	}
	d.LastIP, _ = netip.ParseAddr(lastIP)
	d.FirstSeen, d.LastSeen = time.Unix(first, 0).UTC(), time.Unix(last, 0).UTC()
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

// UpdateDevice sets a device's label and owner (nil clears the owner).
func (s *Store) UpdateDevice(ctx context.Context, id domain.DeviceID, label string, person *domain.PersonID) error {
	res, err := s.db.ExecContext(ctx, `UPDATE devices SET label = ?, person_id = ? WHERE id = ?`, label, person, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	return nil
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

// ClaimDevice creates or updates the device and assigns it.
func (s *Store) ClaimDevice(ctx context.Context, c Claim) (domain.Device, error) {
	var id domain.DeviceID
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO devices (kind, ident, label, person_id, last_ip, first_seen, last_seen, claimed_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (kind, ident) DO UPDATE SET
			label = CASE WHEN excluded.label <> '' THEN excluded.label ELSE devices.label END,
			person_id = excluded.person_id,
			last_ip = excluded.last_ip,
			last_seen = MAX(devices.last_seen, excluded.last_seen),
			claimed_by = excluded.claimed_by
		RETURNING id`,
		c.Key.Kind, c.Key.Ident, c.Label, c.Person, c.IP.String(), c.At.Unix(), c.At.Unix(), c.ClaimedBy).Scan(&id)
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
