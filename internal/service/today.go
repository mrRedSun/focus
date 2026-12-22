package service

import (
	"context"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/enforce"
	"github.com/mrRedSun/focus/internal/quota"
)

// Span is a run of consecutive minutes [Start, End).
type Span struct {
	Start domain.Minute
	End   domain.Minute
}

// spans compresses sorted, unique minutes into runs.
func spans(ms []domain.Minute) []Span {
	var out []Span
	for _, m := range ms {
		if n := len(out); n > 0 && out[n-1].End == m {
			out[n-1].End = m + 1
			continue
		}
		out = append(out, Span{Start: m, End: m + 1})
	}
	return out
}

// DeviceToday is one device's share of a group today.
type DeviceToday struct {
	Device    domain.Device
	ActiveMin int
	ExemptMin int
	Bytes     int64
	Active    []Span
}

// GroupToday is one group's status for the person today.
type GroupToday struct {
	Group      domain.Group
	ChargedMin int
	Charged    []Span
	// Quota is the state now; in shadow mode a block is only "would block".
	Quota   quota.State
	Blocks  []domain.WouldBeBlock
	Devices []DeviceToday
	// Enforcement is the router's state of the person's current block of
	// an enforced group; nil when there is none.
	Enforcement *enforce.BlockView
	// Status is the latest apply's outcome (for its error message).
	Status domain.EnforcementStatus
	// EarnedMin is the charged minutes that fell into earned breaks; they
	// count like any other minute and are shown apart.
	EarnedMin int
}

// Today is the person's current day.
type Today struct {
	Person domain.Person
	Day    Day
	Now    domain.Minute
	Groups []GroupToday
}

// Today returns the current local day for a person.
func (d *Dashboard) Today(ctx context.Context, person domain.PersonID) (Today, error) {
	p, devices, groups, err := d.personContext(ctx, person)
	if err != nil {
		return Today{}, err
	}
	now := domain.MinuteOf(d.now())
	y, m, dd := now.Time().In(d.loc).Date()
	day := d.day(y, m, dd)
	usage, err := d.store.UsageMinutes(ctx, day.Range)
	if err != nil {
		return Today{}, err
	}
	charged, err := d.store.ChargedMinutes(ctx, day.Range)
	if err != nil {
		return Today{}, err
	}
	blocks, err := d.store.Blocks(ctx, day.Range)
	if err != nil {
		return Today{}, err
	}
	states, err := d.quotas.States(ctx, now)
	if err != nil {
		return Today{}, err
	}
	grants, err := d.store.GrantsOverlapping(ctx, day.Range.From.Time(), day.Range.To.Time())
	if err != nil {
		return Today{}, err
	}

	var view enforce.View
	if d.enforcement != nil {
		view = d.enforcement.View()
	}
	out := Today{Person: p, Day: day, Now: now}
	for _, g := range groups {
		gt := GroupToday{Group: g, Status: view.Status}
		for i, b := range view.Blocks {
			if b.Person == person && b.Group == g.ID && g.Mode == domain.ModeEnforce {
				gt.Enforcement = &view.Blocks[i]
			}
		}
		var mins []domain.Minute
		for _, c := range charged {
			if c.Person == person && c.Group == g.ID {
				mins = append(mins, c.Minute)
			}
		}
		gt.ChargedMin, gt.Charged = len(mins), spans(mins)
		gt.EarnedMin = earnedMinutes(mins, grants, person, g.ID)
		for _, st := range states {
			if st.Person == person && st.Group == g.ID {
				gt.Quota = st.State
			}
		}
		for _, b := range blocks {
			if b.Person == person && b.Group == g.ID {
				gt.Blocks = append(gt.Blocks, b)
			}
		}
		for _, dev := range devices {
			gt.Devices = append(gt.Devices, deviceToday(dev, g.ID, usage))
		}
		out.Groups = append(out.Groups, gt)
	}
	return out, nil
}

func deviceToday(dev domain.Device, g domain.GroupID, usage []domain.UsageMinute) DeviceToday {
	dt := DeviceToday{Device: dev}
	var active []domain.Minute
	for _, u := range usage {
		if u.Device != dev.ID || u.Group != g {
			continue
		}
		dt.Bytes += u.Bytes
		if u.Active {
			dt.ActiveMin++
			active = append(active, u.Minute)
		}
		if u.Exempt {
			dt.ExemptMin++
		}
	}
	dt.Active = spans(active)
	return dt
}

// earnedMinutes counts the minutes that start inside one of the person's
// grants for the group.
func earnedMinutes(mins []domain.Minute, grants []domain.Grant, person domain.PersonID, group domain.GroupID) int {
	n := 0
	for _, m := range mins {
		t := m.Time()
		for _, g := range grants {
			if g.Person == person && g.Group == group && !t.Before(g.Start.Truncate(time.Minute)) && t.Before(g.Until) {
				n++
				break
			}
		}
	}
	return n
}
