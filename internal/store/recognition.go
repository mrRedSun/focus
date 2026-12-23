package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

// LearnDevice stores the name and model a device gave. A device that is
// ignored by now keeps nothing.
func (s *Store) LearnDevice(ctx context.Context, id domain.DeviceID, name, model string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE devices SET learned_name = ?1, learned_model = ?2
		WHERE id = ?3 AND ignored = 0 AND (learned_name <> ?1 OR learned_model <> ?2)`, name, model, id)
	return err
}

// Match decides, from every device as stored right now, which assigned
// device the unassigned one is; ok is false when it stays unassigned.
type Match func(devices []domain.Device) (from domain.DeviceID, ok bool)

// RecogniseDevice assigns an unassigned device to the owner of the device
// match names, with usage stored from at on. match runs inside the write
// transaction, so no edit can come between the decision and its effect. The
// device takes over the label and host name it does not have itself.
func (s *Store) RecogniseDevice(ctx context.Context, id domain.DeviceID, at time.Time, match Match) (from domain.DeviceID, ok bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		devices, err := listDevices(ctx, tx)
		if err != nil {
			return err
		}
		if from, ok = match(devices); !ok {
			return nil
		}
		if err := startUsage(ctx, tx, id, at); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
			UPDATE devices SET
				person_id = src.person_id,
				label = CASE WHEN devices.label <> '' THEN devices.label ELSE src.label END,
				hostname = CASE WHEN devices.hostname <> '' THEN devices.hostname ELSE src.hostname END,
				recognised_from = src.id,
				recognised_at = ?
			FROM (SELECT id, person_id, label, hostname FROM devices WHERE id = ? AND person_id IS NOT NULL) AS src
			WHERE devices.id = ? AND devices.person_id IS NULL`, at.Unix(), from, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return fmt.Errorf("recognise device %d as %d: %d rows changed: %w", id, from, n, errOr(err, domain.ErrConflict))
		}
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return from, ok, nil
}

func errOr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

// RejectRecognition undoes a recognition: the device is unassigned, loses
// the names it took over and is never recognised again. ErrConflict means it
// is not assigned by recognition (any more).
func (s *Store) RejectRecognition(ctx context.Context, id domain.DeviceID) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var recognised bool
		if err := tx.QueryRowContext(ctx, `SELECT recognised_at <> 0 FROM devices WHERE id = ?`, id).Scan(&recognised); err != nil {
			return notFound(err)
		}
		if !recognised {
			return fmt.Errorf("device %d was not recognised automatically: %w", id, domain.ErrConflict)
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE devices SET
				label = CASE WHEN devices.label = src.label THEN '' ELSE devices.label END,
				hostname = CASE WHEN devices.hostname = src.hostname THEN '' ELSE devices.hostname END
			FROM devices AS src
			WHERE devices.id = ? AND src.id = devices.recognised_from`, id)
		if err != nil {
			return err
		}
		return unassign(ctx, tx, id, domain.AutoAssignRejected)
	})
}
