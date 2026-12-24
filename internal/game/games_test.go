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
// questions, and four different options of which exactly one is right.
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
				items := g.NewItems(rand.New(rand.NewPCG(seed, 3)), nil, RoundSize)
				facts, perGame := map[string]bool{}, map[string]int{}
				for _, it := range items {
					facts[it.Game+" "+it.Fact] = true
					perGame[it.Game]++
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
				for _, src := range g.Sources() {
					if want := RoundSize / len(g.Sources()); perGame[src] < want {
						t.Fatalf("%d questions of %s, want at least %d", perGame[src], src, want)
					}
				}
			}
		})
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
		if byCode[code].Region != c.Region {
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
	got := g.options(testRNG(), g.countries[0])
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
	if i := slices.IndexFunc(facts, func(f Fact) bool { return f.Key == "FR" }); facts[i] != (Fact{Key: "FR", Label: "France", Answer: "Paris", Region: "Europe"}) {
		t.Fatalf("France = %+v", facts[i])
	}
}

// A first round is mostly widely known countries; the others still turn up,
// and more often once the known ones are learned.
func TestUnseenCountriesComeInByFamiliarity(t *testing.T) {
	t.Parallel()
	tier := map[string]countries.Tier{}
	mastered := map[string]Stat{}
	for _, c := range countries.All() {
		tier[c.Code] = c.Tier
		if c.Tier == countries.WidelyKnown {
			s := Stat{Fact: c.Code}
			for range 4 {
				s = s.Record(true, time.Second, time.Now())
			}
			mastered[c.Code] = s
		}
	}
	const rounds = 300
	count := func(stats Stats) map[countries.Tier]int {
		n := map[countries.Tier]int{}
		for seed := range uint64(rounds) {
			for _, it := range NewFlags().NewItems(rand.New(rand.NewPCG(seed, 4)), stats, RoundSize) {
				n[tier[it.Fact]]++
			}
		}
		return n
	}
	first := count(nil)
	if first[countries.WidelyKnown] < rounds*RoundSize*6/10 || first[countries.LittleKnown] == 0 {
		t.Fatalf("first rounds by tier: %v", first)
	}
	later := count(Stats{"flags": mastered})
	if later[countries.Known] < 2*first[countries.Known] || later[countries.LittleKnown] < 2*first[countries.LittleKnown] {
		t.Fatalf("by tier: first %v, later %v", first, later)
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
		for _, it := range mixed.NewItems(rand.New(rand.NewPCG(seed, 5)), stats, RoundSize) {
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
		r := NewRound(NewFlags().NewItems(rng, nil, 4))
		first, _ := r.Current()
		before := slices.Clone(first.Options)
		if out, err := r.Answer(rng, 1, wrongAnswer(first)); err != nil || out.Correct || out.Item.Answer != first.Answer {
			t.Fatalf("miss = %+v %v", out, err)
		}
		for range 2 {
			it, _ := r.Current()
			if it.Fact == first.Fact {
				t.Fatal("the missed question came back at once")
			}
			_, _ = r.Answer(rng, r.Seq, it.Answer)
		}
		again, _ := r.Current()
		if again.Fact != first.Fact || r.Retry() != 1 {
			t.Fatalf("current = %+v, want the missed question", again)
		}
		reordered = reordered || !slices.Equal(before, again.Options)
		if _, err := r.Answer(rng, r.Seq, again.Answer); err != nil || r.Retry() != 0 || r.Correct() != 3 {
			t.Fatalf("one right answer did not finish the missed question: %+v %v", r, err)
		}
	}
	if !reordered {
		t.Fatal("the options never changed order")
	}
}

func TestAnAnswerThatIsNoOptionIsNotCounted(t *testing.T) {
	r := NewRound(NewCapitals().NewItems(testRNG(), nil, 2))
	for _, text := range []string{"", "Atlantis", "7"} {
		if _, err := r.Answer(testRNG(), 1, text); !errors.Is(err, ErrNotAnOption) {
			t.Errorf("%q: %v", text, err)
		}
	}
	if r.Seq != 1 || r.Answered != 0 || r.Wrong != 0 {
		t.Fatalf("round = %+v", r)
	}
}

func TestItemsAreStoredAndReadBack(t *testing.T) {
	for _, g := range All() {
		want := NewRound(g.NewItems(testRNG(), nil, RoundSize))
		b, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		var got Round
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		for i := range want.Items {
			a, b := want.Items[i], got.Items[i]
			if !slices.Equal(a.Options, b.Options) || a.Answer != b.Answer || a.Game != b.Game || a.Kind != b.Kind || a.Fact != b.Fact {
				t.Fatalf("%s: %+v became %+v", g.Name(), a, b)
			}
		}
	}
}

func TestReadsRoundsOfTheFirstVersion(t *testing.T) {
	var r Round
	if err := json.Unmarshal([]byte(`{"items":[{"fact":"7x8","prompt":"8 × 7","answer":56},{"fact":"3x4","prompt":"3 × 4","answer":12}],
		"queue":[1,0],"seq":2,"answered":1,"wrong":1,"missed":[0]}`), &r); err != nil {
		t.Fatal(err)
	}
	it, _ := r.Current()
	if it.Game != "multiplication" || it.Kind != KindNumber || it.Answer != "12" || r.Retry() != 1 {
		t.Fatalf("round = %+v", r)
	}
	if out, err := r.Answer(testRNG(), 2, " 012 "); err != nil || !out.Correct {
		t.Fatalf("answer = %+v %v", out, err)
	}
	if out, err := r.Answer(testRNG(), 3, "56"); err != nil || !out.Won {
		t.Fatalf("answer = %+v %v", out, err)
	}
	if err := json.Unmarshal([]byte(`{"items":[{"fact":"7x8","answer":"x"}]}`), &r); err == nil {
		t.Fatal("a broken state was read")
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
