package domain

import (
	"errors"
	"fmt"
)

// QuotaModel selects how a group's quota is counted.
type QuotaModel string

const (
	// QuotaDaily allows LimitMin per day; the day resets at ResetAt local
	// time and a block lasts until the next reset.
	QuotaDaily QuotaModel = "daily"
	// QuotaRolling allows LimitMin within any WindowMin; a block lasts
	// BlockMin and the window restarts when it ends.
	QuotaRolling QuotaModel = "rolling"
)

// Quota is a group's limit.
type Quota struct {
	Model     QuotaModel
	LimitMin  int
	ResetAt   ClockTime // daily only
	WindowMin int       // rolling only
	BlockMin  int       // rolling only
}

func (q Quota) validate(p Problems) {
	if q.LimitMin < 1 || q.LimitMin > 24*60 {
		p.Add("quota.limit_min", "must be 1 to 1440")
	}
	switch q.Model {
	case QuotaDaily:
		if !q.ResetAt.Valid() {
			p.Add("quota.reset_at", "must be a time of day")
		}
	case QuotaRolling:
		if q.WindowMin < 1 || q.WindowMin > maxWindowMin {
			p.Add("quota.window_min", fmt.Sprintf("must be 1 to %d", maxWindowMin))
		} else if q.LimitMin > q.WindowMin {
			p.Add("quota.limit_min", "must not exceed window_min")
		}
		if q.BlockMin < 1 || q.BlockMin > maxWindowMin {
			p.Add("quota.block_min", fmt.Sprintf("must be 1 to %d", maxWindowMin))
		}
	default:
		p.Add("quota.model", "must be daily or rolling")
	}
}

var errClockTime = errors.New("time of day must be HH:MM")

// ClockTime is a local time of day in minutes after midnight.
type ClockTime int

// ParseClockTime parses "HH:MM" (24-hour).
func ParseClockTime(s string) (ClockTime, error) {
	digit := func(b byte) (int, bool) { return int(b - '0'), b >= '0' && b <= '9' }
	if len(s) != 5 || s[2] != ':' {
		return 0, errClockTime
	}
	h1, ok1 := digit(s[0])
	h2, ok2 := digit(s[1])
	m1, ok3 := digit(s[3])
	m2, ok4 := digit(s[4])
	h, m := h1*10+h2, m1*10+m2
	if !ok1 || !ok2 || !ok3 || !ok4 || h > 23 || m > 59 {
		return 0, errClockTime
	}
	return ClockTime(h*60 + m), nil
}

// Valid reports whether c is within a day.
func (c ClockTime) Valid() bool { return c >= 0 && c < 24*60 }

// Hour returns the hour part.
func (c ClockTime) Hour() int { return int(c) / 60 }

// Min returns the minute part.
func (c ClockTime) Min() int { return int(c) % 60 }

func (c ClockTime) String() string { return fmt.Sprintf("%02d:%02d", c.Hour(), c.Min()) }
