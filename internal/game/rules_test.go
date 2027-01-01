package game

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// one is a round of a single question in a stage of a game.
func one(t *testing.T, g Game, stage int) Round {
	t.Helper()
	return NewRound(g.NewItems(testRNG(), Draw{Stage: stage, N: 1}))
}

func TestPoints(t *testing.T) {
	const ms = time.Millisecond
	mult, flags, capitals := NewMultiplication(), NewFlags(), NewCapitals()
	for _, tc := range []struct {
		name  string
		g     Game
		stage int
		took  time.Duration
		speed int
		late  bool
	}{
		{"instant", mult, 1, 0, 50, false},
		{"instant", flags, 1, 0, 50, false},
		{"instant", capitals, 3, 0, 50, false},
		{"a clock that went backwards", flags, 1, -time.Second, 50, false},

		{"full speed", mult, 1, 5000 * ms, 50, false},
		{"full speed", mult, 2, 5000 * ms, 50, false},
		{"full speed", mult, 3, 5000 * ms, 50, false},
		{"just after full speed", mult, 1, 5001 * ms, 49, false},
		{"just after full speed", mult, 2, 5001 * ms, 49, false},
		{"just after full speed", mult, 3, 5001 * ms, 49, false},
		{"just after the start", flags, 1, 1 * ms, 49, false},

		{"halfway", mult, 1, 6500 * ms, 25, false},
		{"halfway", mult, 2, 7500 * ms, 25, false},
		{"halfway", mult, 3, 8500 * ms, 25, false},
		{"halfway", flags, 1, 3500 * ms, 25, false},
		{"halfway", flags, 2, 3500 * ms, 25, false},
		{"halfway", flags, 3, 3500 * ms, 25, false},
		{"halfway", capitals, 1, 4000 * ms, 25, false},
		{"halfway", capitals, 2, 4000 * ms, 25, false},
		{"halfway", capitals, 3, 4000 * ms, 25, false},

		{"at the limit", mult, 1, 8000 * ms, 0, false},
		{"at the limit", mult, 3, 12000 * ms, 0, false},
		{"at the limit", flags, 3, 7000 * ms, 0, false},
		{"inside the tolerance", mult, 2, 11000 * ms, 0, false},
		{"inside the tolerance", flags, 1, 8000 * ms, 0, false},
		{"after the tolerance", mult, 2, 11001 * ms, 0, true},
		{"after the tolerance", flags, 1, 8001 * ms, 0, true},
	} {
		r := one(t, tc.g, tc.stage)
		it, _ := r.Current()
		out, err := r.Answer(testRNG(), Reply{Seq: 1, Text: it.Answer, Took: tc.took})
		if err != nil {
			t.Fatal(err)
		}
		want := 50 + tc.speed
		if tc.late {
			want = 0
		}
		if out.Points != want || out.SpeedPoints != tc.speed || r.Score != want || out.TimedOut != tc.late || out.Correct == tc.late || out.Won == tc.late {
			t.Errorf("%s, %s stage %d: %+v, score %d, want %d points", tc.name, tc.g.Name(), tc.stage, out, r.Score, want)
		}
	}
}

// A miss gives nothing, whether wrong or timed out. The question comes back
// without a clock: no time makes it late, and being right gives no points.
func TestAMissedQuestionGivesNoPoints(t *testing.T) {
	for name, miss := range map[string]func(Item) Reply{
		"wrong":     func(it Item) Reply { return Reply{Seq: 1, Text: wrongAnswer(it)} },
		"timed out": func(Item) Reply { return Reply{Seq: 1, TimedOut: true, Took: 6 * time.Second} },
	} {
		r := one(t, NewFlags(), 1)
		it, _ := r.Current()
		out, err := r.Answer(testRNG(), miss(it))
		if err != nil || out.Correct || out.Points != 0 || out.SpeedPoints != 0 || out.TimedOut != (name == "timed out") || r.Retry() != 1 || r.Wrong != 1 {
			t.Fatalf("%s: %+v %v", name, out, err)
		}
		if _, ok := r.Clock(); ok {
			t.Fatalf("%s: the returning question has a clock", name)
		}
		if _, err := r.Answer(testRNG(), Reply{Seq: 2, TimedOut: true}); !errors.Is(err, ErrNoClock) || r.Seq != 2 {
			t.Fatalf("%s: time ran out without a clock: %v", name, err)
		}
		out, err = r.Answer(testRNG(), Reply{Seq: 2, Text: it.Answer, Took: time.Hour})
		if err != nil || !out.Correct || !out.Won || out.TimedOut || out.Points != 0 || r.Score != 0 {
			t.Fatalf("%s: returning question %+v %v, score %d", name, out, err, r.Score)
		}
	}
}

func TestStars(t *testing.T) {
	for _, tc := range []struct{ score, stars int }{
		{0, 0}, {719, 0}, {720, 1}, {899, 1}, {900, 2}, {1079, 2}, {1080, 3}, {1259, 3}, {1260, 4}, {1529, 4}, {1530, 5}, {1800, 5},
	} {
		if got := StarsFor(tc.score, 1800); got != tc.stars {
			t.Errorf("%d points = %d stars, want %d", tc.score, got, tc.stars)
		}
	}
	if StarsFor(0, 0) != 0 {
		t.Error("stars without questions")
	}
	if r := Play(NewFlags(), testRNG(), nil); len(r.Items) != 18 || r.MaxScore() != 1800 || MaxStars() != 5 {
		t.Errorf("max score %d, max stars %d", r.MaxScore(), MaxStars())
	}
	for reward, want := range map[int][6]int{5: {0, 1, 2, 3, 4, 5}, 3: {0, 1, 2, 2, 3, 3}, 1: {0, 1, 1, 1, 1, 1}, 30: {0, 6, 12, 18, 24, 30}} {
		for stars, minutes := range want {
			if got := Earned(stars, reward); got != minutes {
				t.Errorf("%d stars of %d minutes = %d, want %d", stars, reward, got, minutes)
			}
		}
	}
}

// Missed questions come back before the next stage begins, however many
// there are.
func TestAMissedQuestionComesBackInItsOwnStage(t *testing.T) {
	for _, g := range All() {
		for seed := range uint64(20) {
			rng := rand.New(rand.NewPCG(seed, 7))
			r := Play(g, rng, nil)
			missed := map[string]bool{}
			last := 1
			for !r.Done() {
				it, _ := r.Current()
				stage, correct, total := r.Stage()
				if stage != it.Stage || stage < last || total != StageSize || correct != r.Correct()-(stage-1)*StageSize {
					t.Fatalf("%s: stage %d (after %d), %d of %d", g.Name(), stage, last, correct, total)
				}
				if stage > last && r.Retry() != 0 {
					t.Fatalf("%s: stage %d began with %d missed questions waiting", g.Name(), stage, r.Retry())
				}
				last = stage
				key := it.Game + it.Fact
				_, timed := r.Clock()
				if timed == missed[key] {
					t.Fatalf("%s: clock %v for a question missed before: %v", g.Name(), timed, missed[key])
				}
				text := it.Answer
				if !missed[key] && rng.IntN(2) == 0 {
					text, missed[key] = wrongAnswer(it), true
				}
				if _, err := r.Answer(rng, Reply{Seq: r.Seq, Text: text}); err != nil {
					t.Fatal(err)
				}
			}
			if want := (RoundSize - len(missed)) * 100; r.Score != want || r.Wrong != len(missed) || r.Answered != RoundSize+len(missed) {
				t.Fatalf("%s: score %d, want %d for %d misses", g.Name(), r.Score, want, len(missed))
			}
			if stage, correct, total := r.Stage(); stage != Stages || correct != total {
				t.Fatalf("finished in stage %d with %d of %d", stage, correct, total)
			}
		}
	}
}

func TestOnlyTheFirstStartReportCounts(t *testing.T) {
	at := time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)
	r := Play(NewFlags(), testRNG(), nil)
	if _, ok := r.Remaining(at); ok || r.Took(at.Add(-time.Second), at) != time.Second {
		t.Fatal("the clock ran before the first report")
	}
	if changed, err := r.Start(1, at); err != nil || !changed {
		t.Fatalf("first report: %v %v", changed, err)
	}
	if changed, err := r.Start(1, at.Add(2*time.Second)); err != nil || changed {
		t.Fatalf("second report: %v %v", changed, err)
	}
	for _, seq := range []int{0, 2} {
		if _, err := r.Start(seq, at.Add(2*time.Second)); !errors.Is(err, ErrStale) {
			t.Fatalf("report for question %d: %v", seq, err)
		}
	}
	later := at.Add(4 * time.Second)
	if left, ok := r.Remaining(later); !ok || left != 3*time.Second || r.Took(at.Add(-time.Hour), later) != 4*time.Second {
		t.Fatalf("remaining %v %v", left, ok)
	}
	if left, ok := r.Remaining(at.Add(time.Minute)); !ok || left != 0 {
		t.Fatalf("remaining after the limit: %v %v", left, ok)
	}
	it, _ := r.Current()
	if _, err := r.Answer(testRNG(), Reply{Seq: 1, Text: it.Answer}); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Remaining(later); ok {
		t.Fatal("the next question's clock runs already")
	}
}

// Tapping at random rarely pays: whole games, a tap every two seconds.
func TestRandomTappingRarelyEarns(t *testing.T) {
	for _, g := range []Game{NewFlags(), NewCapitals()} {
		t.Run(g.Name(), func(t *testing.T) {
			t.Parallel()
			const games = 4000
			rng := rand.New(rand.NewPCG(8, 8))
			template := Play(g, rng, nil)
			stars := 0
			for range games {
				r := NewRound(slices.Clone(template.Items))
				for !r.Done() {
					it, _ := r.Current()
					if _, err := r.Answer(rng, Reply{Seq: r.Seq, Text: it.Options[rng.IntN(OptionCount)], Took: 2 * time.Second}); err != nil {
						t.Fatal(err)
					}
				}
				if r.Stars() > 0 {
					stars++
				}
			}
			if stars*1000 > games*25 { // 2.5%
				t.Fatalf("%d of %d games reached a star", stars, games)
			}
		})
	}
}

// The exact chance that random taps, each after the given time, reach a
// star: 8 right of 18, in under 6% of games even for a script that taps at
// once, and for one star. The daily cap bounds it.
func TestTheChanceOfAStarByTappingAtRandom(t *testing.T) {
	chance := func(g Game, took time.Duration) float64 {
		r := Play(g, testRNG(), nil)
		scores := make([]float64, r.MaxScore()+1) // probability by score
		scores[0] = 1
		for _, it := range r.Items {
			next := make([]float64, len(scores))
			points := rightPoints + it.Clock.speed(took)
			for score, p := range scores {
				if p > 0 {
					next[score] += p * (OptionCount - 1) / OptionCount
					next[score+points] += p / OptionCount
				}
			}
			scores = next
		}
		var sum float64
		for score, p := range scores {
			if StarsFor(score, r.MaxScore()) > 0 {
				sum += p
			}
		}
		return sum
	}
	for _, g := range []Game{NewFlags(), NewCapitals()} {
		for _, took := range []time.Duration{0, time.Second} {
			if p := chance(g, took); p > 0.06 {
				t.Errorf("%s: %.2f%% at %s per tap", g.Name(), p*100, took)
			}
		}
	}
}
