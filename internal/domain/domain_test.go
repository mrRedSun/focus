package domain

import (
	"errors"
	"testing"
	"time"
)

func TestMinuteOf(t *testing.T) {
	tm := time.Date(2026, 12, 21, 8, 26, 59, 999, time.UTC)
	m := MinuteOf(tm)
	if !m.Time().Equal(time.Date(2026, 12, 21, 8, 26, 0, 0, time.UTC)) {
		t.Fatalf("minute start = %v", m.Time())
	}
	if MinuteOf(time.Unix(-1, 0)) != -1 || MinuteOf(time.Unix(-60, 0)) != -1 || MinuteOf(time.Unix(-61, 0)) != -2 {
		t.Fatal("negative times must round down")
	}
	r := MinuteRange{From: m, To: m.Add(2)}
	if !r.Contains(m) || !r.Contains(m+1) || r.Contains(m+2) || r.Len() != 2 || (MinuteRange{From: m, To: m}).Len() != 0 {
		t.Fatal("range")
	}
}

func TestParseClockTime(t *testing.T) {
	for in, want := range map[string]ClockTime{"00:00": 0, "04:00": 240, "23:59": 1439} {
		got, err := ParseClockTime(in)
		if err != nil || got != want || got.String() != in {
			t.Errorf("ParseClockTime(%q) = %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "4:00", "24:00", "12:60", "ab:cd", "12-00", "12:000", "-1:00"} {
		if _, err := ParseClockTime(in); err == nil {
			t.Errorf("ParseClockTime(%q) accepted", in)
		}
	}
}

func validGroup() Group {
	return Group{
		Name:    " Reddit ",
		Domains: []DomainRule{{Suffix: "Reddit.COM.", Class: ClassStrong}},
		Detection: Detection{
			ActiveBytesPerMin: 300_000, AudioMaxBytesPerMin: 0,
			ExemptMarkerWindowMin: 10, ForegroundWindowMin: 3, GapBridgeMin: 2,
		},
		Quota: Quota{Model: QuotaDaily, LimitMin: 30, ResetAt: 240},
	}
}

func TestGroupNormalize(t *testing.T) {
	g, err := validGroup().Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "Reddit" || g.Domains[0].Suffix != "reddit.com" {
		t.Fatalf("normalized = %+v", g)
	}
	for _, c := range []Class{ClassStrong, ClassShared, ClassExemptMarker, ClassCohosted} {
		v := validGroup()
		v.Domains[0].Class = c
		if _, err := v.Normalize(); err != nil {
			t.Errorf("class %s: %v", c, err)
		}
	}
	if !ClassStrong.Sighting() || !ClassCohosted.Sighting() || ClassShared.Sighting() || ClassExemptMarker.Sighting() {
		t.Error("Sighting")
	}

	tests := map[string]struct {
		mutate func(*Group)
		field  string
	}{
		"empty name":         {func(g *Group) { g.Name = "  " }, "name"},
		"bad suffix":         {func(g *Group) { g.Domains[0].Suffix = "bad domain" }, "domains[0].suffix"},
		"leading hyphen":     {func(g *Group) { g.Domains[0].Suffix = "-a.com" }, "domains[0].suffix"},
		"empty label":        {func(g *Group) { g.Domains[0].Suffix = "a..com" }, "domains[0].suffix"},
		"bad class":          {func(g *Group) { g.Domains[0].Class = "weak" }, "domains[0].class"},
		"duplicate suffix":   {func(g *Group) { g.Domains = append(g.Domains, DomainRule{"reddit.com", ClassShared}) }, "domains[1].suffix"},
		"zero bytes":         {func(g *Group) { g.Detection.ActiveBytesPerMin = 0 }, "detection.active_bytes_per_min"},
		"audio below active": {func(g *Group) { g.Detection.AudioMaxBytesPerMin = 1 }, "detection.audio_max_bytes_per_min"},
		"marker window":      {func(g *Group) { g.Detection.ExemptMarkerWindowMin = 0 }, "detection.exempt_marker_window_min"},
		"foreground window":  {func(g *Group) { g.Detection.ForegroundWindowMin = 61 }, "detection.foreground_window_min"},
		"gap bridge":         {func(g *Group) { g.Detection.GapBridgeMin = -1 }, "detection.gap_bridge_min"},
		"limit":              {func(g *Group) { g.Quota.LimitMin = 0 }, "quota.limit_min"},
		"model":              {func(g *Group) { g.Quota.Model = "weekly" }, "quota.model"},
		"reset":              {func(g *Group) { g.Quota.ResetAt = 1440 }, "quota.reset_at"},
		"rolling window": {func(g *Group) {
			g.Quota = Quota{Model: QuotaRolling, LimitMin: 30, WindowMin: 0, BlockMin: 10}
		}, "quota.window_min"},
		"rolling limit over window": {func(g *Group) {
			g.Quota = Quota{Model: QuotaRolling, LimitMin: 30, WindowMin: 20, BlockMin: 10}
		}, "quota.limit_min"},
		"rolling block": {func(g *Group) {
			g.Quota = Quota{Model: QuotaRolling, LimitMin: 30, WindowMin: 60, BlockMin: 0}
		}, "quota.block_min"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			g := validGroup()
			tt.mutate(&g)
			_, err := g.Normalize()
			var ve *ValidationError
			if !errors.As(err, &ve) || !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want a validation error", err)
			}
			if _, ok := ve.Fields[tt.field]; !ok {
				t.Fatalf("fields = %v, want %s", ve.Fields, tt.field)
			}
		})
	}
}

func TestValidateNames(t *testing.T) {
	if n, err := ValidatePersonName("  Alex "); err != nil || n != "Alex" {
		t.Fatalf("got %q %v", n, err)
	}
	if _, err := ValidatePersonName(""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty name accepted: %v", err)
	}
	if l, err := ValidateDeviceLabel(""); err != nil || l != "" {
		t.Fatalf("empty label rejected: %v", err)
	}
	if _, err := ValidateDeviceLabel(string(make([]byte, 65))); !errors.Is(err, ErrInvalid) {
		t.Fatalf("long label accepted: %v", err)
	}
}
