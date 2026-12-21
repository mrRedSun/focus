package catalogue

import "github.com/mrRedSun/focus/internal/domain"

// Seed returns the groups created on first start (see docs/DESIGN.md,
// "Domain catalogue"). Limits are placeholders to be tuned in shadow mode.
func Seed() []domain.Group {
	resetAt := domain.ClockTime(4 * 60)
	return []domain.Group{
		{
			Name: "Reddit",
			Domains: []domain.DomainRule{
				{Suffix: "reddit.com", Class: domain.ClassStrong},
				{Suffix: "redd.it", Class: domain.ClassStrong},
				{Suffix: "redditmedia.com", Class: domain.ClassStrong},
				{Suffix: "redditstatic.com", Class: domain.ClassStrong},
				{Suffix: "reddit.map.fastly.net", Class: domain.ClassStrong},
			},
			Detection: domain.Detection{
				ActiveBytesPerMin:     300_000,
				AudioMaxBytesPerMin:   0,
				ExemptMarkerWindowMin: 10,
				ForegroundWindowMin:   3,
				GapBridgeMin:          2,
			},
			Quota: domain.Quota{Model: domain.QuotaDaily, LimitMin: 30, ResetAt: resetAt},
		},
		{
			Name: "YouTube",
			Domains: []domain.DomainRule{
				{Suffix: "googlevideo.com", Class: domain.ClassStrong},
				{Suffix: "youtube.com", Class: domain.ClassShared},
				{Suffix: "youtu.be", Class: domain.ClassShared},
				{Suffix: "ytimg.com", Class: domain.ClassShared},
				{Suffix: "youtubei.googleapis.com", Class: domain.ClassShared},
				{Suffix: "youtube-nocookie.com", Class: domain.ClassShared},
				{Suffix: "music.youtube.com", Class: domain.ClassExemptMarker},
			},
			Detection: domain.Detection{
				ActiveBytesPerMin:     300_000,
				AudioMaxBytesPerMin:   2_000_000,
				ExemptMarkerWindowMin: 10,
				ForegroundWindowMin:   3,
				GapBridgeMin:          2,
			},
			Quota: domain.Quota{Model: domain.QuotaDaily, LimitMin: 60, ResetAt: resetAt},
		},
	}
}
