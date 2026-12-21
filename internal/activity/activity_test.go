package activity

import (
	"testing"

	"github.com/mrRedSun/focus/internal/domain"
)

var youtube = domain.Detection{
	ActiveBytesPerMin:     300_000,
	AudioMaxBytesPerMin:   2_000_000,
	ExemptMarkerWindowMin: 10,
	ForegroundWindowMin:   3,
	GapBridgeMin:          2,
}

var reddit = domain.Detection{
	ActiveBytesPerMin:     300_000,
	ExemptMarkerWindowMin: 10,
	ForegroundWindowMin:   3,
	GapBridgeMin:          2,
}

const base = domain.Minute(29_000_000)

// s builds a sample at base+offset. flags: "S" shared lookup, "M" marker.
func s(offset int, bytes int64, flags string) Sample {
	smp := Sample{Minute: base.Add(offset), Bytes: bytes}
	for _, f := range flags {
		switch f {
		case 'S':
			smp.SharedLookup = true
		case 'M':
			smp.MarkerLookup = true
		}
	}
	return smp
}

func TestClassify(t *testing.T) {
	const video, audio, small = 5_000_000, 1_000_000, 100_000
	tests := []struct {
		name    string
		d       domain.Detection
		samples []Sample
		// want is one letter per sample: A active, E exempt, - neither.
		want string
	}{
		{"below the byte threshold is not active", reddit, []Sample{s(0, small, "")}, "-"},
		{"threshold is inclusive", reddit, []Sample{s(0, 300_000, "")}, "A"},
		{"reddit has no audio band", reddit, []Sample{s(0, audio, "")}, "A"},
		{
			"video with foreground lookups is active",
			youtube,
			[]Sample{s(0, video, "S"), s(1, video, ""), s(2, audio, "S")},
			"AAA",
		},
		{
			"audio-band bytes without recent shared lookups are background audio",
			youtube,
			[]Sample{s(0, 0, "S"), s(1, audio, ""), s(2, audio, ""), s(3, audio, ""), s(4, video, "")},
			// minutes 1 and 2 are within 3 min of the lookup at 0; minute 3 is not.
			"-AAEA",
		},
		{
			"music marker exempts the following minutes",
			youtube,
			[]Sample{s(0, video, "M"), s(5, video, ""), s(9, video, ""), s(10, video, "")},
			"EEEA",
		},
		{
			"a shared lookup in the same minute overrides the marker",
			youtube,
			[]Sample{s(0, 0, "M"), s(2, video, "S"), s(3, video, "")},
			"-AE",
		},
		{
			"lookup-only minutes are neither active nor exempt",
			youtube,
			[]Sample{s(0, 0, "S"), s(1, 0, "M")},
			"--",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := Classify(tt.samples, tt.d)
			got := ""
			for i, o := range out {
				if o.Minute != tt.samples[i].Minute {
					t.Fatalf("outcome %d is for minute %d", i, o.Minute)
				}
				switch {
				case o.Active && o.Exempt:
					t.Fatalf("minute %d both active and exempt", i)
				case o.Active:
					got += "A"
				case o.Exempt:
					got += "E"
				default:
					got += "-"
				}
			}
			if got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}
