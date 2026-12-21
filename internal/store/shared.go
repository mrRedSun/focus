package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/netip"

	"github.com/mrRedSun/focus/internal/domain"
)

// SharedAddresses returns the stored shared address table, by address.
func (s *Store) SharedAddresses(ctx context.Context) ([]domain.SharedAddress, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.addr, a.other_seen, a.shared_seen, g.group_id, g.first_seen, g.last_seen, g.sightings
		FROM shared_addresses a LEFT JOIN shared_address_groups g ON g.addr = a.addr
		ORDER BY a.addr, g.group_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SharedAddress
	for rows.Next() {
		var addr string
		var other, shared int64
		var group, first, last, n sql.NullInt64
		if err := rows.Scan(&addr, &other, &shared, &group, &first, &last, &n); err != nil {
			return nil, err
		}
		ip, err := netip.ParseAddr(addr)
		if err != nil {
			return nil, fmt.Errorf("shared address %q: %w", addr, err)
		}
		if len(out) == 0 || out[len(out)-1].Addr != ip {
			out = append(out, domain.SharedAddress{Addr: ip, OtherSeen: unixOrZero(other), SharedSeen: unixOrZero(shared)})
		}
		if group.Valid {
			a := &out[len(out)-1]
			a.Groups = append(a.Groups, domain.SharedSighting{
				Group: domain.GroupID(group.Int64), FirstSeen: unixOrZero(first.Int64),
				LastSeen: unixOrZero(last.Int64), Sightings: int(n.Int64),
			})
		}
	}
	return out, rows.Err()
}

// writeShared applies the shared address table's changes: each upserted
// address is written in full (its group rows replaced), deleted addresses
// go with their group rows.
func writeShared(ctx context.Context, tx *sql.Tx, c domain.SharedChanges) error {
	if len(c.Upserts)+len(c.Deletes) == 0 {
		return nil
	}
	upsert, err := tx.PrepareContext(ctx, `
		INSERT INTO shared_addresses (addr, other_seen, shared_seen) VALUES (?, ?, ?)
		ON CONFLICT (addr) DO UPDATE SET other_seen = excluded.other_seen, shared_seen = excluded.shared_seen`)
	if err != nil {
		return err
	}
	defer upsert.Close()
	clearGroups, err := tx.PrepareContext(ctx, `DELETE FROM shared_address_groups WHERE addr = ?`)
	if err != nil {
		return err
	}
	defer clearGroups.Close()
	group, err := tx.PrepareContext(ctx, `
		INSERT INTO shared_address_groups (addr, group_id, first_seen, last_seen, sightings) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer group.Close()
	del, err := tx.PrepareContext(ctx, `DELETE FROM shared_addresses WHERE addr = ?`)
	if err != nil {
		return err
	}
	defer del.Close()
	for _, a := range c.Upserts {
		addr := a.Addr.String()
		if _, err := upsert.ExecContext(ctx, addr, unixOf(a.OtherSeen), unixOf(a.SharedSeen)); err != nil {
			return err
		}
		if _, err := clearGroups.ExecContext(ctx, addr); err != nil {
			return err
		}
		for _, g := range a.Groups {
			if _, err := group.ExecContext(ctx, addr, g.Group, unixOf(g.FirstSeen), unixOf(g.LastSeen), g.Sightings); err != nil {
				return err
			}
		}
	}
	for _, a := range c.Deletes {
		if _, err := del.ExecContext(ctx, a.String()); err != nil {
			return err
		}
	}
	return nil
}

// writeSharedSummary replaces the per-group counts.
func writeSharedSummary(ctx context.Context, tx *sql.Tx, counts []domain.SharedGroupCount) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM shared_address_summary`); err != nil {
		return err
	}
	for _, c := range counts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO shared_address_summary (group_id, exclusive, ambiguous) VALUES (?, ?, ?)`,
			c.Group, c.Exclusive, c.Ambiguous); err != nil {
			return err
		}
	}
	return nil
}

// SharedGroupStat is one group's row of the shared address summary.
type SharedGroupStat struct {
	domain.SharedGroupCount
	Name string
}

// SharedSummary returns the per-group counts of the last poll for every
// group (zero when the table knows nothing for it), by group name.
func (s *Store) SharedSummary(ctx context.Context) ([]SharedGroupStat, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.id, g.name, COALESCE(s.exclusive, 0), COALESCE(s.ambiguous, 0)
		FROM groups g LEFT JOIN shared_address_summary s ON s.group_id = g.id
		ORDER BY g.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SharedGroupStat
	for rows.Next() {
		var st SharedGroupStat
		if err := rows.Scan(&st.Group, &st.Name, &st.Exclusive, &st.Ambiguous); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}
