// Package accounting turns a person's active device-minutes into charged
// minutes: the union over their devices plus short bridged gaps.
package accounting

import (
	"slices"

	"github.com/mrRedSun/focus/internal/domain"
)

// Charge returns the charged minutes inside r, sorted.
//
// devices holds each device's active minutes (any order). A minute is
// active for the person when any device is active (union, not sum). A run
// of at most gapBridge inactive minutes between two active minutes is
// charged too. Active minutes outside r still close gaps, so callers should
// pass gapBridge minutes of context on both sides of r.
func Charge(devices [][]domain.Minute, gapBridge int, r domain.MinuteRange) []domain.Minute {
	var all []domain.Minute
	for _, d := range devices {
		all = append(all, d...)
	}
	slices.Sort(all)
	all = slices.Compact(all)

	var out []domain.Minute
	add := func(m domain.Minute) {
		if r.Contains(m) {
			out = append(out, m)
		}
	}
	for i, m := range all {
		if i > 0 {
			prev := all[i-1]
			if gap := int(m - prev - 1); gap > 0 && gap <= gapBridge {
				for b := prev + 1; b < m; b++ {
					add(b)
				}
			}
		}
		add(m)
	}
	return out
}
