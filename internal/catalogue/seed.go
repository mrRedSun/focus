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
				// Reddit's own names that resolve straight to its Fastly
				// addresses without a CNAME: a lookup of one would otherwise be
				// a collision that makes those addresses ambiguous.
				// webview.devvit.net (Reddit's developer platform) is loaded
				// inside Reddit itself. Migration 0005 adds them to existing
				// databases.
				{Suffix: "devvit.net", Class: domain.ClassStrong},
				{Suffix: "redditblog.com", Class: domain.ClassStrong},
				{Suffix: "reddithelp.com", Class: domain.ClassStrong},
				{Suffix: "redditgifts.com", Class: domain.ClassStrong},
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
				// Google's download CDN (Chrome, Play) answers from the same
				// video cache servers as googlevideo.com: its lookups teach the
				// shared table YouTube's addresses instead of making them
				// ambiguous, without charging the device that downloads.
				// Migration 0006 adds it to existing databases.
				{Suffix: "gvt1.com", Class: domain.ClassCohosted},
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
