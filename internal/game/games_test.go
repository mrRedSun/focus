package game

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/countries"
)

// Every game's rounds keep the promises of the API: ten different
// questions in each stage, none repeated in a later one, and four different options of which exactly one is right.
func TestGeneratedRoundsOfEveryGame(t *testing.T) {
	byCode := map[string]countries.Country{}
	codeOf := map[string]string{} // by name and by capital
	for _, c := range countries.All() {
		byCode[c.Code] = c
		codeOf["flags "+c.Name] = c.Code
		codeOf["capitals "+c.Capital] = c.Code
	}
	for _, g := range All() {
		t.Run(g.Name(), func(t *testing.T) {
			t.Parallel()
			for seed := range uint64(500) {
				items := Play(g, rand.New(rand.NewPCG(seed, 3)), nil).Items
				facts, perGame := map[string]bool{}, map[string]int{}
				for i, it := range items {
					if want := i/StageSize + 1; it.Stage != want {
						t.Fatalf("question %d is in stage %d, want %d", i+1, it.Stage, want)
					}
					if i%StageSize == 0 {
						clear(perGame)
					}
					facts[it.Game+" "+it.Fact] = true
					perGame[it.Game]++
					if i%StageSize == StageSize-1 {
						checkShares(t, g, perGame)
					}
					if it.Game == "multiplication" {
						if it.Kind != KindNumber || it.Options != nil {
							t.Fatalf("%+v", it)
						}
						continue
					}
					c := byCode[it.Fact]
					want := c.Name
					if it.Game == "capitals" {
						want = c.Capital
					}
					if it.Kind != KindChoice || it.Answer != want || want == "" {
						t.Fatalf("%+v is not about %+v", it, c)
					}
					checkOptions(t, it, c, codeOf, byCode)
				}
				if len(items) != RoundSize || len(facts) != RoundSize {
					t.Fatalf("%d questions about %d facts", len(items), len(facts))
				}
			}
		})
	}
}

// checkShares wants every source of a game in a stage: at least three
// questions of each in a mixed one.
func checkShares(t *testing.T, g Game, perGame map[string]int) {
	t.Helper()
	for _, src := range g.Sources() {
		if want := StageSize / len(g.Sources()); perGame[src] < want {
			t.Fatalf("%d questions of %s in a stage, want at least %d", perGame[src], src, want)
		}
	}
}

func checkOptions(t *testing.T, it Item, c countries.Country, codeOf map[string]string, byCode map[string]countries.Country) {
	t.Helper()
	distinct := map[string]bool{}
	var codes []string
	for _, o := range it.Options {
		distinct[o] = true
		code, known := codeOf[it.Game+" "+o]
		if !known {
			t.Fatalf("option %q of %+v is no answer of the game", o, it)
		}
		if it.Game == "flags" && it.Stage == Stages {
			if code != c.Code && !slices.Contains(countries.SimilarFlags(c.Code), code) {
				t.Fatalf("in the last stage the flag of %s is not similar to %s", o, c.Name)
			}
		} else if byCode[code].Region != c.Region {
			t.Fatalf("option %q for %s is not from %s", o, c.Name, c.Region)
		}
		codes = append(codes, code)
	}
	if len(it.Options) != OptionCount || len(distinct) != OptionCount || !distinct[it.Answer] {
		t.Fatalf("options %v, answer %q", it.Options, it.Answer)
	}
	if it.Game != "flags" {
		return
	}
	for i, a := range codes {
		for _, b := range codes[i+1:] {
			if countries.FlagsLookAlike(a, b) {
				t.Fatalf("%s and %s are offered together: %v", a, b, it.Options)
			}
		}
	}
}

// With a region too small for three wrong options the rest comes from the
// others.
func TestOptionsFallBackToOtherRegions(t *testing.T) {
	g := NewCapitals()
	g.countries = []countries.Country{
		{Code: "AA", Name: "A", Capital: "a", Region: countries.Oceania},
		{Code: "BB", Name: "B", Capital: "b", Region: countries.Oceania},
		{Code: "CC", Name: "C", Capital: "c", Region: countries.Europe},
		{Code: "DD", Name: "D", Capital: "d", Region: countries.Asia},
	}
	got := g.options(testRNG(), g.countries[0], 1)
	slices.Sort(got)
	if !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("options = %v", got)
	}
}

func TestCapitalsLeavesOutCountriesWithoutAnAgreedCapital(t *testing.T) {
	facts := NewCapitals().Facts()
	if len(facts) != 192 || len(NewFlags().Facts()) != 195 {
		t.Fatalf("%d capitals", len(facts))
	}
	for _, f := range facts {
		if f.Answer == "" || slices.Contains([]string{"IL", "PS", "NR"}, f.Key) {
			t.Errorf("fact %+v", f)
		}
	}
	if i := slices.IndexFunc(facts, func(f Fact) bool { return f.Key == "FR" }); facts[i] != (Fact{Key: "FR", Label: "France", Answer: "Paris", Region: "Europe", Limit: 8 * time.Second}) {
		t.Fatalf("France = %+v", facts[i])
	}
}

// Each stage draws from its own difficulty, whatever was learned before.
func TestEveryStageHasItsDifficulty(t *testing.T) {
	t.Parallel()
	tier := map[string]int{}
	learned := Stats{"flags": {}, "capitals": {}}
	for _, c := range countries.All() {
		tier[c.Code] = int(c.Tier)
		if c.Tier == countries.WidelyKnown {
			s := Stat{Fact: c.Code}
			for range 4 {
				s = s.Record(true, time.Second, time.Now())
			}
			learned["flags"][c.Code], learned["capitals"][c.Code] = s, s
		}
	}
	factors := [Stages][2]span{{{3, 12}, {3, 12}}, {{3, 9}, {13, 19}}, {{13, 19}, {13, 19}}}
	in := func(n int, s span) bool { return n >= s.from && n <= s.to }
	clocks := map[string][Stages]Clock{
		"multiplication": {{8 * time.Second, 5 * time.Second}, {12 * time.Second, 5 * time.Second}, {25 * time.Second, 5 * time.Second}},
		"flags":          {{Limit: 6 * time.Second}, {Limit: 6 * time.Second}, {Limit: 5 * time.Second}},
		"capitals":       {{Limit: 8 * time.Second}, {Limit: 7 * time.Second}, {Limit: 6 * time.Second}},
	}
	for _, g := range All() {
		for seed := range uint64(60) {
			stats := Stats(nil)
			if seed%2 == 1 {
				stats = learned
			}
			var ownTier, countryQuestions [Stages]int
			for _, it := range Play(g, rand.New(rand.NewPCG(seed, 4)), stats).Items {
				if it.Clock != clocks[it.Game][it.Stage-1] {
					t.Fatalf("clock of %+v", it)
				}
				if it.Game == "multiplication" {
					var a, b int
					_, _ = fmtSscan(it.Prompt, &a, &b)
					if f := factors[it.Stage-1]; !in(min(a, b), f[0]) || !in(max(a, b), f[1]) {
						t.Fatalf("%s in stage %d", it.Prompt, it.Stage)
					}
					continue
				}
				countryQuestions[it.Stage-1]++
				if tier[it.Fact] == it.Stage {
					ownTier[it.Stage-1]++
				}
			}
			for i := range Stages {
				n := countryQuestions[i]
				if ownTier[i]*10 < n*6 || n > 0 && ownTier[i] == n {
					t.Fatalf("%s, stage %d: %d of %d countries of its tier", g.Name(), i+1, ownTier[i], n)
				}
			}
		}
	}
}

// Mixed favours what is weak in each game, by that game's own statistics.
func TestMixedReadsTheStatisticsOfTheQuestionsGame(t *testing.T) {
	t.Parallel()
	stats := Stats{}
	for _, g := range []Game{NewFlags(), NewCapitals()} {
		stats[g.Name()] = map[string]Stat{}
		for _, f := range g.Facts() {
			s := Stat{Fact: f.Key}
			for range 4 {
				s = s.Record(true, time.Second, time.Now())
			}
			stats[g.Name()][f.Key] = s
		}
	}
	weak := Stat{Fact: "TV"}
	for range 3 {
		weak = weak.Record(false, 8*time.Second, time.Now())
	}
	stats["capitals"]["TV"] = weak
	mixed := All()[3]
	hits := map[string]int{}
	const rounds = 300
	for seed := range uint64(rounds) {
		for _, it := range mixed.NewItems(rand.New(rand.NewPCG(seed, 5)), Draw{Stage: 3, N: StageSize, Stats: stats}) {
			if it.Fact == "TV" {
				hits[it.Game]++
			}
		}
	}
	if hits["capitals"] < 5*hits["flags"] || hits["capitals"] < rounds/8 {
		t.Fatalf("Tuvalu was asked %v times in %d rounds", hits, rounds)
	}
}

// A miss needs one right answer in every game, and the options are shuffled
// again when the question comes back.
func TestAMissedChoiceComesBackWithNewlyOrderedOptions(t *testing.T) {
	reordered := false
	for seed := range uint64(20) {
		rng := rand.New(rand.NewPCG(seed, 6))
		r := NewRound(NewFlags().NewItems(rng, Draw{Stage: 1, N: 4}))
		first, _ := r.Current()
		before := slices.Clone(first.Options)
		if out, err := r.Answer(rng, Reply{Seq: 1, Text: wrongAnswer(first)}); err != nil || out.Correct || out.Item.Answer != first.Answer {
			t.Fatalf("miss = %+v %v", out, err)
		}
		for range 2 {
			it, _ := r.Current()
			if it.Fact == first.Fact {
				t.Fatal("the missed question came back at once")
			}
			_, _ = r.Answer(rng, Reply{Seq: r.Seq, Text: it.Answer})
		}
		again, _ := r.Current()
		if again.Fact != first.Fact || r.Retry() != 1 {
			t.Fatalf("current = %+v, want the missed question", again)
		}
		reordered = reordered || !slices.Equal(before, again.Options)
		if _, err := r.Answer(rng, Reply{Seq: r.Seq, Text: again.Answer}); err != nil || r.Retry() != 0 || r.Correct() != 3 {
			t.Fatalf("one right answer did not finish the missed question: %+v %v", r, err)
		}
	}
	if !reordered {
		t.Fatal("the options never changed order")
	}
}

func TestAnAnswerThatIsNoOptionIsNotCounted(t *testing.T) {
	r := NewRound(NewCapitals().NewItems(testRNG(), Draw{Stage: 1, N: 2}))
	for _, text := range []string{"", "Atlantis", "7"} {
		if _, err := r.Answer(testRNG(), Reply{Seq: 1, Text: text}); !errors.Is(err, ErrNotAnOption) {
			t.Errorf("%q: %v", text, err)
		}
	}
	if r.Seq != 1 || r.Answered != 0 || r.Wrong != 0 {
		t.Fatalf("round = %+v", r)
	}
}

func TestRoundsAreStoredAndReadBack(t *testing.T) {
	for _, g := range All() {
		want := Play(g, testRNG(), nil)
		if _, err := want.Start(1, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		want.Score = 70
		b, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ReadRound(b)
		if err != nil {
			t.Fatal(err)
		}
		if again, _ := json.Marshal(got); string(again) != string(b) || !got.Started.Equal(want.Started) || got.Score != 70 {
			t.Fatalf("%s: %s\nbecame %s", g.Name(), b, again)
		}
	}
}

func TestRoundsOfEarlierVersionsAreOutdated(t *testing.T) {
	for _, state := range []string{
		`{"items":[{"fact":"7x8","prompt":"8 × 7","answer":56}],"queue":[0],"seq":2,"answered":1,"wrong":1,"missed":[0]}`,
		`{"items":[{"game":"flags","fact":"FR","kind":"choice","prompt":"?","answer":"France","options":["France","Italy","Spain","Malta"]}],"queue":[0],"seq":1,"answered":0,"wrong":0}`,
	} {
		if _, err := ReadRound([]byte(state)); !errors.Is(err, ErrOutdated) {
			t.Errorf("%s: %v", state, err)
		}
	}
	if _, err := ReadRound([]byte(`{`)); err == nil || errors.Is(err, ErrOutdated) {
		t.Errorf("broken state: %v", err)
	}
}

func TestOnlyFlagsHavePictures(t *testing.T) {
	t.Parallel()
	for _, g := range All() {
		p, ok := g.(Pictured)
		if ok != (g.Name() == "flags") {
			t.Fatalf("%s pictured: %v", g.Name(), ok)
		}
		if ok {
			for _, f := range p.Facts() {
				if img, err := p.Picture(f.Key); err != nil || len(img) == 0 {
					t.Fatalf("%s: %v", f.Label, err)
				}
			}
		}
	}
}
