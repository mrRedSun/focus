package accounting

import (
	"slices"
	"testing"

	"github.com/mrRedSun/focus/internal/domain"
)

const base = domain.Minute(29_000_000)

func ms(offsets ...int) []domain.Minute {
	out := make([]domain.Minute, len(offsets))
	for i, o := range offsets {
		out[i] = base.Add(o)
	}
	return out
}

func TestCharge(t *testing.T) {
	all := domain.MinuteRange{From: base.Add(-100), To: base.Add(100)}
	tests := []struct {
		name    string
		devices [][]domain.Minute
		gap     int
		r       domain.MinuteRange
		want    []domain.Minute
	}{
		{"nothing", nil, 2, all, nil},
		{"one device, no gaps", [][]domain.Minute{ms(0, 1, 2)}, 2, all, ms(0, 1, 2)},
		{
			"union counts overlapping minutes once",
			[][]domain.Minute{ms(0, 1, 2), ms(1, 2, 3)},
			0, all, ms(0, 1, 2, 3),
		},
		{
			"phone then laptop: the union is continuous",
			[][]domain.Minute{ms(0, 1), ms(2, 3)},
			0, all, ms(0, 1, 2, 3),
		},
		{"gap of 2 is bridged", [][]domain.Minute{ms(0, 3)}, 2, all, ms(0, 1, 2, 3)},
		{"gap of 3 ends the session", [][]domain.Minute{ms(0, 4)}, 2, all, ms(0, 4)},
		{"gap bridging off", [][]domain.Minute{ms(0, 2)}, 0, all, ms(0, 2)},
		{
			"bridging across devices",
			[][]domain.Minute{ms(0), ms(2)},
			2, all, ms(0, 1, 2),
		},
		{
			"a trailing gap is not charged until activity resumes",
			[][]domain.Minute{ms(0, 1)},
			2, all, ms(0, 1),
		},
		{
			"context outside the range closes gaps inside it",
			[][]domain.Minute{ms(-2, 1)},
			2, domain.MinuteRange{From: base, To: base.Add(10)}, ms(0, 1),
		},
		{
			"range end is exclusive",
			[][]domain.Minute{ms(0, 1, 2, 3)},
			2, domain.MinuteRange{From: base.Add(1), To: base.Add(3)}, ms(1, 2),
		},
		{
			"duplicates within one device are ignored",
			[][]domain.Minute{ms(5, 5, 0, 0)},
			0, all, ms(0, 5),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Charge(tt.devices, tt.gap, tt.r)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", offsets(got), offsets(tt.want))
			}
		})
	}
}

func offsets(m []domain.Minute) []int {
	out := make([]int, len(m))
	for i, v := range m {
		out[i] = int(v - base)
	}
	return out
}
