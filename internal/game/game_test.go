package game

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func items(n int) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i] = Item{Game: "multiplication", Fact: FactKey(3, 3+i), Kind: KindNumber, Prompt: "q", Answer: strconv.Itoa(3 * (3 + i)), Stage: 1, Clock: Clock{Limit: 8 * time.Second}}
	}
	return out
}

func testRNG() *rand.Rand { return rand.New(rand.NewPCG(1, 1)) }

// wrongAnswer is an answer that counts and is not right.
func wrongAnswer(it Item) string {
	if it.Kind == KindNumber {
		return "0"
	}
	if it.Options[0] == it.Answer {
		return it.Options[1]
	}
	return it.Options[0]
}

func TestRoundWinsWhenEveryQuestionIsCorrect(t *testing.T) {
	r := NewRound(items(RoundSize))
	for i := range RoundSize {
		it, ok := r.Current()
		if !ok {
			t.Fatalf("done after %d", i)
		}
		out, err := r.Answer(testRNG(), Reply{Seq: r.Seq, Text: it.Answer})
		if err != nil || !out.Correct || out.Won != (i == RoundSize-1) {
			t.Fatalf("answer %d: %+v %v", i, out, err)
		}
	}
	if !r.Done() || r.Correct() != RoundSize || r.Answered != RoundSize || r.Wrong != 0 {
		t.Fatalf("round = %+v", r)
	}
	if _, err := r.Answer(testRNG(), Reply{Seq: r.Seq, Text: "1"}); !errors.Is(err, ErrFinished) {
		t.Fatalf("answer after the win: %v", err)
	}
}

func TestWrongAnswersComeBackLater(t *testing.T) {
	r := NewRound(items(5))
	first, _ := r.Current()
	out, err := r.Answer(testRNG(), Reply{Seq: 1, Text: wrongAnswer(first)})
	if err != nil || out.Correct || out.Item.Answer != first.Answer || out.Won {
		t.Fatalf("wrong = %+v %v", out, err)
	}
	// Two other questions first, then the wrong one again.
	if !slices.Equal(r.Queue, []int{1, 2, 0, 3, 4}) {
		t.Fatalf("queue = %v", r.Queue)
	}
	for range 2 {
		it, _ := r.Current()
		_, _ = r.Answer(testRNG(), Reply{Seq: r.Seq, Text: it.Answer})
	}
	if it, _ := r.Current(); it.Fact != first.Fact {
		t.Fatalf("current = %+v, want the missed question", it)
	}
	// The round is not won until it is answered correctly.
	_, _ = r.Answer(testRNG(), Reply{Seq: r.Seq, Text: first.Answer})
	for !r.Done() {
		it, _ := r.Current()
		_, _ = r.Answer(testRNG(), Reply{Seq: r.Seq, Text: it.Answer})
	}
	if r.Wrong != 1 || r.Answered != 6 {
		t.Fatalf("round = %+v", r)
	}
}

func TestTheLastQuestionWrongIsAskedAgainAtOnce(t *testing.T) {
	r := NewRound(items(1))
	out, _ := r.Answer(testRNG(), Reply{Seq: 1, Text: "0"})
	if out.Correct || r.Done() || !slices.Equal(r.Queue, []int{0}) {
		t.Fatalf("round = %+v", r)
	}
	if out, _ := r.Answer(testRNG(), Reply{Seq: 2, Text: "9"}); !out.Won {
		t.Fatal("not won")
	}
}

func TestStaleAndReplayedAnswersAreRefused(t *testing.T) {
	r := NewRound(items(3))
	it, _ := r.Current()
	if _, err := r.Answer(testRNG(), Reply{Seq: 1, Text: it.Answer}); err != nil {
		t.Fatal(err)
	}
	// The same request again: refused, nothing changes.
	before := r.Seq
	if _, err := r.Answer(testRNG(), Reply{Seq: 1, Text: it.Answer}); !errors.Is(err, ErrStale) {
		t.Fatalf("replay: %v", err)
	}
	if _, err := r.Answer(testRNG(), Reply{Seq: r.Seq + 1, Text: it.Answer}); !errors.Is(err, ErrStale) {
		t.Fatalf("future: %v", err)
	}
	if r.Seq != before || r.Correct() != 1 {
		t.Fatalf("a refused answer changed the round: %+v", r)
	}
}

func TestParseAnswer(t *testing.T) {
	for in, want := range map[string]int{"56": 56, " 144 ": 144, "0": 0, "007": 7} {
		if got, err := ParseAnswer(in); err != nil || got != want {
			t.Errorf("%q = %d %v", in, got, err)
		}
	}
	for _, bad := range []string{"", " ", "-5", "5.0", "1e2", "12345", "56a", "+5", "٥"} {
		if _, err := ParseAnswer(bad); !errors.Is(err, ErrBadAnswer) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestStatRecordAndMastery(t *testing.T) {
	at := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	const limit = 8 * time.Second
	var s Stat
	if MasteryOf(s, limit) != LevelNew {
		t.Fatal("new")
	}
	s = s.Record(false, 5*time.Second, at)
	if s.Attempts != 1 || s.Wrong != 1 || s.Streak != 0 || MasteryOf(s, limit) != LevelLearning {
		t.Fatalf("after wrong = %+v %s", s, MasteryOf(s, limit))
	}
	s = s.Record(true, 2*time.Second, at)
	if MasteryOf(s, limit) != LevelLearning { // 1 of 2 correct
		t.Fatalf("50%% = %s", MasteryOf(s, limit))
	}
	s = s.Record(true, 2*time.Second, at).Record(true, 2*time.Second, at)
	if MasteryOf(s, limit) != LevelMastered || s.Streak != 3 {
		t.Fatalf("three in a row = %+v %s", s, MasteryOf(s, limit))
	}
	slow := Stat{}.Record(true, 9*time.Second, at).Record(true, 9*time.Second, at).Record(true, 9*time.Second, at)
	if MasteryOf(slow, limit) != LevelGood {
		t.Fatalf("slow but right = %s", MasteryOf(slow, limit))
	}
	// The same time is fast for a question with a long limit.
	if MasteryOf(slow, 18*time.Second) != LevelMastered || MasteryOf(slow, 17*time.Second) != LevelGood {
		t.Fatal("mastered needs half the time limit or less")
	}
	// An answer left open for an hour counts as the cap.
	long := Stat{}.Record(true, time.Hour, at)
	if long.TotalMS != MaxAnswerTime.Milliseconds() {
		t.Fatalf("capped = %d", long.TotalMS)
	}
}

func TestMultiplicationFacts(t *testing.T) {
	m := NewMultiplication()
	facts := m.Facts()
	// 28 up to 9 × 9, 21 with a factor of 10 to 12, 28 with one of 13 to 19.
	if len(facts) != 28+21+28 || facts[0] != (Fact{Key: "3x3", Label: "3 × 3", Answer: "9", Limit: 8 * time.Second}) || facts[len(facts)-1].Key != "6x19" {
		t.Fatalf("facts = %d %v", len(facts), facts)
	}
	seen := map[string]bool{}
	for _, f := range facts {
		if seen[f.Key] {
			t.Errorf("%s is listed twice", f.Key)
		}
		seen[f.Key] = true
	}
	if FactKey(7, 3) != "3x7" || FactKey(3, 7) != "3x7" {
		t.Fatal("commuted pairs must share a fact")
	}
}

func TestMultiplicationItemsAreValid(t *testing.T) {
	m := NewMultiplication()
	for seed := range uint64(50) {
		for _, it := range Play(m, rand.New(rand.NewPCG(seed, 1)), nil).Items {
			var a, b int
			if _, err := fmtSscan(it.Prompt, &a, &b); err != nil {
				t.Fatalf("prompt %q: %v", it.Prompt, err)
			}
			if min(a, b) > 9 {
				t.Fatalf("%s: both factors are above 9", it.Prompt)
			}
			if it.Answer != strconv.Itoa(a*b) || it.Kind != KindNumber || it.Game != "multiplication" || it.Fact != FactKey(a, b) {
				t.Fatalf("item %+v", it)
			}
		}
	}
}

func TestNewItemsFavourWeakFacts(t *testing.T) {
	m := NewMultiplication()
	at := time.Now()
	stats := map[string]Stat{}
	// Every fact mastered except 7x8, often wrong and slow.
	for _, f := range m.Facts() {
		s := Stat{Fact: f.Key}
		for range 4 {
			s = s.Record(true, time.Second, at)
		}
		stats[f.Key] = s
	}
	weak := Stat{Fact: "7x8"}
	for range 3 {
		weak = weak.Record(false, 8*time.Second, at)
	}
	stats["7x8"] = weak
	hits := 0
	const rounds = 200
	for seed := range uint64(rounds) {
		for _, it := range m.NewItems(rand.New(rand.NewPCG(seed, 2)), Draw{Stage: 1, N: StageSize, Stats: Stats{"multiplication": stats}}) {
			if it.Fact == "7x8" {
				hits++
			}
		}
	}
	// Uniformly it would be in 6/28 ≈ 21% of rounds.
	if hits < rounds*8/10 {
		t.Fatalf("weak fact in %d of %d rounds", hits, rounds)
	}
	w := func(s Stat) float64 { return Weight(s, 8*time.Second) }
	if w(weak) <= w(Stat{}) || w(Stat{}) <= w(stats["3x3"]) {
		t.Fatalf("weights: weak %v new %v mastered %v", w(weak), w(Stat{}), w(stats["3x3"]))
	}
}

// fmtSscan reads "a × b".
func fmtSscan(prompt string, a, b *int) (int, error) {
	parts := strings.Split(prompt, " × ")
	if len(parts) != 2 {
		return 0, errors.New("not a × b")
	}
	var err error
	if *a, err = ParseAnswer(parts[0]); err != nil {
		return 0, err
	}
	*b, err = ParseAnswer(parts[1])
	return 2, err
}

func TestRetryCountsMissedQuestionsStillWaiting(t *testing.T) {
	r := NewRound(items(4))
	first, _ := r.Current()
	_, _ = r.Answer(testRNG(), Reply{Seq: 1, Text: wrongAnswer(first)})
	if r.Retry() != 1 {
		t.Fatalf("retry = %d", r.Retry())
	}
	for r.Retry() > 0 {
		it, _ := r.Current()
		_, _ = r.Answer(testRNG(), Reply{Seq: r.Seq, Text: it.Answer})
	}
	if r.Wrong != 1 || r.Correct() != 3 {
		t.Fatalf("round = %+v: the missed one was answered right before the others", r)
	}
}
