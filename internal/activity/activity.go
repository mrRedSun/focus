// Package activity decides which device-minutes are active for a group and
// which are in an exempt mode (YouTube Music, background audio).
package activity

import (
	"github.com/mrRedSun/focus/internal/domain"
)

// Sample is one device-minute of raw data for one group.
type Sample struct {
	Minute domain.Minute
	// Bytes is the strong-class download counted in the minute.
	Bytes int64
	// SharedLookup is true when a shared-class name of the group was looked
	// up in the minute (a foreground presence signal).
	SharedLookup bool
	// MarkerLookup is true when an exempt-marker name was looked up.
	MarkerLookup bool
}

// Outcome classifies one device-minute.
type Outcome struct {
	Minute domain.Minute
	// Active minutes count towards the quota.
	Active bool
	// Exempt minutes had enough bytes to be active but matched an exempt
	// rule.
	Exempt bool
}

// Classify returns one outcome per sample. Samples must be sorted by
// minute without duplicates; to evaluate the look-back windows correctly
// they should start at least the longest window before the first minute of
// interest.
//
// A minute is active when its bytes reach ActiveBytesPerMin and it is not
// exempt. Bitrate decides: only minutes inside the audio band (at most
// AudioMaxBytesPerMin, band on) can be exempt, and they are when either
//   - an exempt-marker name was looked up within ExemptMarkerWindowMin
//     (YouTube Music; shared lookups are ignored here, because the music app
//     itself looks up youtubei.googleapis.com and ytimg.com), or
//   - no shared name was looked up within ForegroundWindowMin (background
//     audio).
//
// Video above the audio band always counts, marker or not.
func Classify(samples []Sample, d domain.Detection) []Outcome {
	out := make([]Outcome, len(samples))
	var lastMarker, lastShared domain.Minute
	haveMarker, haveShared := false, false
	for i, s := range samples {
		if s.MarkerLookup {
			lastMarker, haveMarker = s.Minute, true
		}
		if s.SharedLookup {
			lastShared, haveShared = s.Minute, true
		}
		out[i].Minute = s.Minute
		if s.Bytes < d.ActiveBytesPerMin {
			continue
		}
		audioBand := d.AudioMaxBytesPerMin > 0 && s.Bytes <= d.AudioMaxBytesPerMin
		music := haveMarker && within(s.Minute, lastMarker, d.ExemptMarkerWindowMin)
		foreground := haveShared && within(s.Minute, lastShared, d.ForegroundWindowMin)
		out[i].Exempt = audioBand && (music || !foreground)
		out[i].Active = !out[i].Exempt
	}
	return out
}

// within reports whether then is in the window of n minutes ending at now
// (inclusive of now).
func within(now, then domain.Minute, n int) bool {
	return then <= now && now-then < domain.Minute(n)
}
