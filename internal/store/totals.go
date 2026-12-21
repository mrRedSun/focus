package store

import (
	"context"

	"github.com/mrRedSun/focus/internal/domain"
)

// UsageTotal aggregates raw minutes for one device and group.
type UsageTotal struct {
	Device         domain.DeviceID
	Group          domain.GroupID
	Bytes          int64
	AmbiguousBytes int64
	// AmbiguousMin counts minutes with at least one ambiguous address.
	AmbiguousMin int
	ActiveMin    int
	ExemptMin    int
	// LookupMin counts minutes with a shared or exempt-marker lookup.
	LookupMin int
	// SharedBytes is the part of Bytes attributed through the shared
	// address table; SharedActiveMin counts active minutes with such bytes.
	SharedBytes     int64
	SharedActiveMin int
	LastMinute      domain.Minute
}

// UsageTotals aggregates raw minutes in r per device and group.
func (s *Store) UsageTotals(ctx context.Context, r domain.MinuteRange) ([]UsageTotal, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT device_id, group_id, SUM(bytes), SUM(ambiguous_bytes), SUM(ambiguous_addrs > 0),
			SUM(active), SUM(exempt), SUM(shared_lookup OR marker_lookup),
			SUM(shared_bytes), SUM(active AND shared_bytes > 0), MAX(minute)
		FROM usage_minutes WHERE minute >= ? AND minute < ?
		GROUP BY device_id, group_id ORDER BY device_id, group_id`, r.From, r.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UsageTotal
	for rows.Next() {
		var u UsageTotal
		if err := rows.Scan(&u.Device, &u.Group, &u.Bytes, &u.AmbiguousBytes, &u.AmbiguousMin,
			&u.ActiveMin, &u.ExemptMin, &u.LookupMin, &u.SharedBytes, &u.SharedActiveMin, &u.LastMinute); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ChargedCount is the number of charged minutes of a person and group.
type ChargedCount struct {
	Person  domain.PersonID
	Group   domain.GroupID
	Minutes int
}

// ChargedCounts counts charged minutes in r per person and group.
func (s *Store) ChargedCounts(ctx context.Context, r domain.MinuteRange) ([]ChargedCount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT person_id, group_id, COUNT(*) FROM charged_minutes
		WHERE minute >= ? AND minute < ? GROUP BY person_id, group_id`, r.From, r.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChargedCount
	for rows.Next() {
		var c ChargedCount
		if err := rows.Scan(&c.Person, &c.Group, &c.Minutes); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
