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
		SELECT a.addr, a.other_seen, a.shared_seen, g.group_id, g.first_seen, g.last_seen, g.sightings,
			g.strong_sightings, g.strong_last_seen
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
		var group, first, last, n, strong, strongLast sql.NullInt64
		if err := rows.Scan(&addr, &other, &shared, &group, &first, &last, &n, &strong, &strongLast); err != nil {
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
				StrongSightings: int(strong.Int64), StrongLastSeen: unixOrZero(strongLast.Int64),
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.loadCauses(ctx, out)
}

// loadCauses adds the stored collision causes to addrs (sorted by address,
// as SharedAddresses returns them).
func (s *Store) loadCauses(ctx context.Context, addrs []domain.SharedAddress) error {
	index := make(map[netip.Addr]int, len(addrs))
	for i, a := range addrs {
		index[a.Addr] = i
	}
	rows, err := s.db.QueryContext(ctx, `SELECT addr, domain, kind, last_seen FROM shared_address_causes ORDER BY addr, domain, kind`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var addr string
		var c domain.CollisionCause
		var last int64
		if err := rows.Scan(&addr, &c.Domain, &c.Kind, &last); err != nil {
			return err
		}
		ip, err := netip.ParseAddr(addr)
		if err != nil {
			return fmt.Errorf("shared address %q: %w", addr, err)
		}
		if i, ok := index[ip]; ok {
			c.LastSeen = unixOrZero(last)
			addrs[i].Causes = append(addrs[i].Causes, c)
		}
	}
	return rows.Err()
}

// writeShared applies the shared address table's changes: each upserted
// address is written in full (its group and cause rows replaced), deleted
// addresses go with their group and cause rows.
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
		INSERT INTO shared_address_groups (addr, group_id, first_seen, last_seen, sightings, strong_sightings, strong_last_seen)
		VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer group.Close()
	clearCauses, err := tx.PrepareContext(ctx, `DELETE FROM shared_address_causes WHERE addr = ?`)
	if err != nil {
		return err
	}
	defer clearCauses.Close()
	cause, err := tx.PrepareContext(ctx, `
		INSERT INTO shared_address_causes (addr, domain, kind, last_seen) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer cause.Close()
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
			if _, err := group.ExecContext(ctx, addr, g.Group, unixOf(g.FirstSeen), unixOf(g.LastSeen), g.Sightings,
				g.StrongSightings, unixOf(g.StrongLastSeen)); err != nil {
				return err
			}
		}
		if _, err := clearCauses.ExecContext(ctx, addr); err != nil {
			return err
		}
		for _, c := range a.Causes {
			if _, err := cause.ExecContext(ctx, addr, c.Domain, c.Kind, unixOf(c.LastSeen)); err != nil {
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

// writeCollisions replaces the per-group collision causes.
func writeCollisions(ctx context.Context, tx *sql.Tx, cs []domain.GroupCollision) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM shared_collisions`); err != nil {
		return err
	}
	for _, c := range cs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO shared_collisions (group_id, domain, kind, addresses, last_seen) VALUES (?, ?, ?, ?, ?)`,
			c.Group, c.Domain, c.Kind, c.Addresses, unixOf(c.LastSeen)); err != nil {
			return err
		}
	}
	return nil
}

// GroupCollisions is one group's collision causes from the last poll.
type GroupCollisions struct {
	Group domain.GroupID
	Name  string
	// Causes are most addresses first.
	Causes []domain.GroupCollision
}

// Collisions returns, for every group by name, the collision causes the
// last poll found (none when its addresses are not ambiguous).
func (s *Store) Collisions(ctx context.Context) ([]GroupCollisions, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.id, g.name, c.domain, c.kind, c.addresses, c.last_seen
		FROM groups g LEFT JOIN shared_collisions c ON c.group_id = g.id
		ORDER BY g.name, g.id, c.addresses DESC, c.last_seen DESC, c.domain, c.kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GroupCollisions
	for rows.Next() {
		var id domain.GroupID
		var name string
		var d, kind sql.NullString
		var addrs, last sql.NullInt64
		if err := rows.Scan(&id, &name, &d, &kind, &addrs, &last); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Group != id {
			out = append(out, GroupCollisions{Group: id, Name: name})
		}
		if kind.Valid {
			g := &out[len(out)-1]
			g.Causes = append(g.Causes, domain.GroupCollision{
				Group: id, Domain: d.String, Kind: domain.CollisionKind(kind.String),
				Addresses: int(addrs.Int64), LastSeen: unixOrZero(last.Int64),
			})
		}
	}
	return out, rows.Err()
}
