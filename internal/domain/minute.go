// Package domain holds the core types shared by the detection pipeline, the
// store and the API: minutes, groups and their settings, people and devices,
// and the typed errors services return.
package domain

import "time"

// Minute is a whole minute in Unix time (seconds since the epoch / 60). A
// Minute m covers the half-open interval [m*60 s, (m+1)*60 s).
type Minute int64

// MinuteOf returns the minute containing t.
func MinuteOf(t time.Time) Minute {
	s := t.Unix()
	if s < 0 && s%60 != 0 {
		return Minute(s/60 - 1)
	}
	return Minute(s / 60)
}

// Time returns the start of the minute in UTC.
func (m Minute) Time() time.Time { return time.Unix(int64(m)*60, 0).UTC() }

// Add returns the minute n minutes later.
func (m Minute) Add(n int) Minute { return m + Minute(n) }

// MinuteRange is the half-open range [From, To).
type MinuteRange struct {
	From Minute
	To   Minute
}

// Contains reports whether m is inside the range.
func (r MinuteRange) Contains(m Minute) bool { return m >= r.From && m < r.To }

// Len returns the number of minutes in the range.
func (r MinuteRange) Len() int {
	if r.To <= r.From {
		return 0
	}
	return int(r.To - r.From)
}
