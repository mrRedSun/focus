package service

import (
	"context"
	"fmt"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/enforce"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/store"
)

// DashboardStore is the persistence the dashboard needs.
type DashboardStore interface {
	ListPeople(ctx context.Context) ([]domain.Person, error)
	ListGroups(ctx context.Context) ([]domain.Group, error)
	ListDevices(ctx context.Context) ([]domain.Device, error)
	UsageMinutes(ctx context.Context, r domain.MinuteRange) ([]domain.UsageMinute, error)
	UsageTotals(ctx context.Context, r domain.MinuteRange) ([]store.UsageTotal, error)
	ChargedMinutes(ctx context.Context, r domain.MinuteRange) ([]domain.ChargedMinute, error)
	ChargedCounts(ctx context.Context, r domain.MinuteRange) ([]store.ChargedCount, error)
	Blocks(ctx context.Context, r domain.MinuteRange) ([]domain.WouldBeBlock, error)
	EnforcedBlocks(ctx context.Context, r domain.MinuteRange) ([]domain.EnforcedBlock, error)
	GrantsOverlapping(ctx context.Context, from, to time.Time) ([]domain.Grant, error)
}

// EnforcementViews gives the router's block state (the enforcement runner).
type EnforcementViews interface {
	View() enforce.View
}

// QuotaStates evaluates quotas (the ledger).
type QuotaStates interface {
	States(ctx context.Context, now domain.Minute) ([]ledger.State, error)
}

// Dashboard builds the Today and History views. Days are local calendar
// days (midnight to midnight), the same as Screen Time, so totals can be
// compared during calibration.
type Dashboard struct {
	store       DashboardStore
	quotas      QuotaStates
	enforcement EnforcementViews
	loc         *time.Location
	now         func() time.Time
}

// NewDashboard returns the dashboard service.
func NewDashboard(s DashboardStore, q QuotaStates, loc *time.Location, now func() time.Time) *Dashboard {
	return &Dashboard{store: s, quotas: q, loc: loc, now: now}
}

// WithEnforcement adds the router's block state to Today.
func (d *Dashboard) WithEnforcement(v EnforcementViews) *Dashboard {
	d.enforcement = v
	return d
}

// Day is one local calendar day.
type Day struct {
	Date  string // YYYY-MM-DD
	Range domain.MinuteRange
}

func (d *Dashboard) day(y int, m time.Month, dd int) Day {
	start := time.Date(y, m, dd, 0, 0, 0, 0, d.loc)
	end := time.Date(y, m, dd+1, 0, 0, 0, 0, d.loc)
	return Day{Date: start.Format(time.DateOnly), Range: domain.MinuteRange{From: domain.MinuteOf(start), To: domain.MinuteOf(end)}}
}

// personContext loads the person and their devices.
func (d *Dashboard) personContext(ctx context.Context, id domain.PersonID) (domain.Person, []domain.Device, []domain.Group, error) {
	people, err := d.store.ListPeople(ctx)
	if err != nil {
		return domain.Person{}, nil, nil, err
	}
	var person domain.Person
	for _, p := range people {
		if p.ID == id {
			person = p
		}
	}
	if person.ID == 0 {
		return person, nil, nil, fmt.Errorf("person %d: %w", id, domain.ErrNotFound)
	}
	all, err := d.store.ListDevices(ctx)
	if err != nil {
		return person, nil, nil, err
	}
	var devices []domain.Device
	for _, dev := range all {
		if dev.PersonID != nil && *dev.PersonID == id {
			devices = append(devices, dev)
		}
	}
	groups, err := d.store.ListGroups(ctx)
	return person, devices, groups, err
}

func deviceSet(devices []domain.Device) map[domain.DeviceID]bool {
	out := make(map[domain.DeviceID]bool, len(devices))
	for _, dev := range devices {
		out[dev.ID] = true
	}
	return out
}

// HistoryGroup is one group's calibration numbers for one day.
type HistoryGroup struct {
	Group domain.GroupID
	// ChargedMin is what the quota counts.
	ChargedMin int
	// ActiveDeviceMin sums active minutes over the person's devices
	// (before the union and gap bridging).
	ActiveDeviceMin int
	ExemptMin       int
	Bytes           int64
	AmbiguousBytes  int64
	// AmbiguousMin counts device-minutes with ambiguous addresses.
	AmbiguousMin int
	// SharedBytes is the part of Bytes attributed through the shared
	// address table; SharedActiveMin counts active device-minutes with such
	// bytes.
	SharedBytes     int64
	SharedActiveMin int
	WouldBeBlocks   int
	// EnforcedBlocks are blocks the router confirmed that started that day.
	EnforcedBlocks int
}

// HistoryDay is one day of history.
type HistoryDay struct {
	Date   string
	Groups []HistoryGroup
}

// History is the per-day calibration view.
type History struct {
	Person domain.Person
	Groups []domain.Group
	Days   []HistoryDay
}

// MaxHistoryDays bounds one history request.
const MaxHistoryDays = 31

// History returns one row per day and group for [from, to] (inclusive
// local dates, newest first).
func (d *Dashboard) History(ctx context.Context, person domain.PersonID, from, to string) (History, error) {
	days, err := d.days(from, to)
	if err != nil {
		return History{}, err
	}
	p, devices, groups, err := d.personContext(ctx, person)
	if err != nil {
		return History{}, err
	}
	mine := deviceSet(devices)
	out := History{Person: p, Groups: groups}
	for i := len(days) - 1; i >= 0; i-- {
		day := days[i]
		row, err := d.historyDay(ctx, day, person, groups, mine)
		if err != nil {
			return History{}, err
		}
		out.Days = append(out.Days, row)
	}
	return out, nil
}

func (d *Dashboard) historyDay(ctx context.Context, day Day, person domain.PersonID, groups []domain.Group, mine map[domain.DeviceID]bool) (HistoryDay, error) {
	totals, err := d.store.UsageTotals(ctx, day.Range)
	if err != nil {
		return HistoryDay{}, err
	}
	counts, err := d.store.ChargedCounts(ctx, day.Range)
	if err != nil {
		return HistoryDay{}, err
	}
	blocks, err := d.store.Blocks(ctx, day.Range)
	if err != nil {
		return HistoryDay{}, err
	}
	enforced, err := d.store.EnforcedBlocks(ctx, day.Range)
	if err != nil {
		return HistoryDay{}, err
	}
	row := HistoryDay{Date: day.Date}
	for _, g := range groups {
		h := HistoryGroup{Group: g.ID}
		for _, t := range totals {
			if t.Group == g.ID && mine[t.Device] {
				h.ActiveDeviceMin += t.ActiveMin
				h.ExemptMin += t.ExemptMin
				h.Bytes += t.Bytes
				h.AmbiguousBytes += t.AmbiguousBytes
				h.AmbiguousMin += t.AmbiguousMin
				h.SharedBytes += t.SharedBytes
				h.SharedActiveMin += t.SharedActiveMin
			}
		}
		for _, c := range counts {
			if c.Group == g.ID && c.Person == person {
				h.ChargedMin = c.Minutes
			}
		}
		for _, b := range blocks {
			if b.Group == g.ID && b.Person == person && day.Range.Contains(b.Start) {
				h.WouldBeBlocks++
			}
		}
		for _, b := range enforced {
			if b.Group == g.ID && b.Person == person && day.Range.Contains(b.Start) {
				h.EnforcedBlocks++
			}
		}
		row.Groups = append(row.Groups, h)
	}
	return row, nil
}

// days parses an inclusive date range.
func (d *Dashboard) days(from, to string) ([]Day, error) {
	p := domain.Problems{}
	f, err := time.ParseInLocation(time.DateOnly, from, d.loc)
	if err != nil {
		p.Add("from", "must be a date (YYYY-MM-DD)")
	}
	t, err := time.ParseInLocation(time.DateOnly, to, d.loc)
	if err != nil {
		p.Add("to", "must be a date (YYYY-MM-DD)")
	}
	if len(p) == 0 && t.Before(f) {
		p.Add("to", "must not be before from")
	}
	var out []Day
	if len(p) == 0 {
		for i := 0; ; i++ {
			y, m, dd := f.Date()
			day := d.day(y, m, dd+i)
			if day.Date > t.Format(time.DateOnly) {
				break
			}
			if len(out) == MaxHistoryDays {
				p.Add("to", fmt.Sprintf("at most %d days per request", MaxHistoryDays))
				break
			}
			out = append(out, day)
		}
	}
	return out, p.Err()
}
