package quiz

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"glosspop/internal/settings"
)

var testNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func newRNG(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, seed+1)) }

func known(id int64, correct, wrong int, lastShown time.Time) Candidate {
	return Candidate{
		Concept: Concept{ID: id, DeckID: 1, TargetTerms: []string{"t" + string(rune('a'+id))}, SourceTerms: []string{"s" + string(rune('a'+id))}},
		Stats:   Stats{Shown: correct + wrong + 1, Correct: correct, Wrong: wrong, FirstShownAt: lastShown, LastShownAt: lastShown},
	}
}

func fresh(id int64) Candidate {
	return Candidate{Concept: Concept{ID: id, DeckID: 1, TargetTerms: []string{"t"}, SourceTerms: []string{"s"}}}
}

func testCfg() Config {
	return Config{
		Pair:               Pair{Target: "de", Source: "uk"},
		Modes:              settings.ModesTranslate,
		OptionsCount:       4,
		RetryAfter:         3,
		RetryStreakToClear: 1,
		NewPerDay:          10,
		RecentBuffer:       2,
	}
}

func knownRange(from, to int64) []Candidate {
	var cs []Candidate
	for id := from; id <= to; id++ {
		cs = append(cs, known(id, 1, 0, testNow.Add(-time.Hour)))
	}
	return cs
}

func TestSelectNextDueFailedFirst(t *testing.T) {
	in := selectInput{
		Candidates: knownRange(1, 5),
		Failed: []FailedEntry{
			{ConceptID: 2, DueSeq: 10}, // not due yet
			{ConceptID: 4, DueSeq: 5, AddedAt: testNow},
			{ConceptID: 3, DueSeq: 4, AddedAt: testNow},
		},
		AnsweredSeq: 5,
		Cfg:         testCfg(),
		Now:         testNow,
	}
	got, ok := selectNext(in, newRNG(1))
	if !ok || got.Candidate.ID != 3 || !got.IsRepeat {
		t.Fatalf("selectNext() = %d (repeat %v, ok %v), want 3 as repeat (oldest due)", got.Candidate.ID, got.IsRepeat, ok)
	}
}

func TestSelectNextDueFailedNotTwiceInARow(t *testing.T) {
	in := selectInput{
		Candidates:  knownRange(1, 5),
		Failed:      []FailedEntry{{ConceptID: 3, DueSeq: 1}},
		AnsweredSeq: 5,
		Recent:      []int64{3},
		Cfg:         testCfg(),
		Now:         testNow,
	}
	for seed := range uint64(100) {
		got, ok := selectNext(in, newRNG(seed))
		if !ok || got.Candidate.ID == 3 || got.IsRepeat {
			t.Fatalf("seed %d: selectNext() = %d (repeat %v), want another concept", seed, got.Candidate.ID, got.IsRepeat)
		}
	}
}

func TestSelectNextSkipsNotDueFailedAndRecent(t *testing.T) {
	in := selectInput{
		Candidates:  knownRange(1, 8),
		Failed:      []FailedEntry{{ConceptID: 2, DueSeq: 100}},
		AnsweredSeq: 5,
		Recent:      []int64{8, 7, 6}, // buffer 2: 8 and 7 are avoided, 6 is allowed
		Cfg:         testCfg(),
		Now:         testNow,
	}
	seen := map[int64]bool{}
	for seed := range uint64(300) {
		got, ok := selectNext(in, newRNG(seed))
		if !ok {
			t.Fatalf("seed %d: no selection", seed)
		}
		seen[got.Candidate.ID] = true
	}
	for _, id := range []int64{2, 7, 8} {
		if seen[id] {
			t.Errorf("concept %d was selected, want it skipped", id)
		}
	}
	if !seen[6] {
		t.Errorf("concept 6 (outside the buffer) was never selected")
	}
}

func TestSelectNextNewInDeckOrder(t *testing.T) {
	in := selectInput{
		Candidates: []Candidate{fresh(3), fresh(5), fresh(7)},
		Cfg:        testCfg(),
		Now:        testNow,
	}
	got, ok := selectNext(in, newRNG(1))
	if !ok || got.Candidate.ID != 3 {
		t.Fatalf("selectNext() = %d, want 3 (lowest ID first)", got.Candidate.ID)
	}
}

func TestSelectNextRespectsNewPerDay(t *testing.T) {
	cfg := testCfg()
	cfg.NewPerDay = 2

	in := selectInput{
		Candidates: []Candidate{known(1, 1, 0, testNow), fresh(2), fresh(3)},
		NewToday:   2,
		Cfg:        cfg,
		Now:        testNow,
	}
	for seed := range uint64(50) {
		got, ok := selectNext(in, newRNG(seed))
		if !ok || got.Candidate.ID != 1 {
			t.Fatalf("seed %d: selectNext() = %d, want 1 (limit for new words reached)", seed, got.Candidate.ID)
		}
	}

	in.Candidates = []Candidate{fresh(2), fresh(3)}
	if got, ok := selectNext(in, newRNG(1)); ok {
		t.Fatalf("selectNext() = %d, want no selection (only new words, limit reached)", got.Candidate.ID)
	}
}

func TestSelectNextFallback(t *testing.T) {
	in := selectInput{
		Candidates: knownRange(1, 3),
		Failed:     []FailedEntry{{ConceptID: 2, DueSeq: 50}, {ConceptID: 3, DueSeq: 50}},
		Recent:     []int64{1},
		Cfg:        testCfg(),
		Now:        testNow,
	}
	for seed := range uint64(50) {
		got, ok := selectNext(in, newRNG(seed))
		if !ok || got.Candidate.ID == 1 || got.IsRepeat {
			t.Fatalf("seed %d: selectNext() = %d (repeat %v), want 2 or 3 without repeat flag", seed, got.Candidate.ID, got.IsRepeat)
		}
	}
}

func TestSelectNextEmpty(t *testing.T) {
	if _, ok := selectNext(selectInput{Cfg: testCfg(), Now: testNow}, newRNG(1)); ok {
		t.Fatal("selectNext() on empty input returned a selection")
	}
}

func TestWeight(t *testing.T) {
	hourAgo := testNow.Add(-time.Hour)
	mostlyWrong := weight(known(1, 1, 3, hourAgo), testNow)
	mostlyRight := weight(known(2, 3, 1, hourAgo), testNow)
	if mostlyWrong <= mostlyRight {
		t.Errorf("weight(mostly wrong) = %v, want > weight(mostly right) = %v", mostlyWrong, mostlyRight)
	}
	old := weight(known(3, 1, 0, testNow.Add(-72*time.Hour)), testNow)
	recent := weight(known(4, 1, 0, hourAgo), testNow)
	if old <= recent {
		t.Errorf("weight(seen 3 days ago) = %v, want > weight(seen 1 hour ago) = %v", old, recent)
	}
	never := weight(fresh(5), testNow)
	capped := weight(known(6, 0, 0, testNow.Add(-30*24*time.Hour)), testNow)
	if never != capped {
		t.Errorf("weight(never shown) = %v, want the capped age weight %v", never, capped)
	}
}

func word(id, deck int64, pos, target string, source ...string) Candidate {
	return Candidate{Concept: Concept{ID: id, DeckID: deck, POS: pos, TargetTerms: []string{target}, SourceTerms: source}}
}

func TestPickDistractors(t *testing.T) {
	target := word(1, 1, "noun", "der Hund", "собака", "пес")
	pool := []Candidate{
		target,
		word(2, 1, "noun", "die Katze", "кішка"),
		word(3, 1, "noun", "der Köter", "пес"),    // synonym of the answer
		word(4, 1, "verb", "laufen", "бігти"),     // other part of speech
		word(5, 2, "noun", "das Pferd", "кінь"),   // same POS, other deck
		word(6, 1, "noun", "der Hund", "хот-дог"), // homonym of the asked word
		word(7, 1, "noun", "die Kuh", "Кішка "),   // same option text as 2
		word(8, 1, "noun", "die Maus", "миша"),
		{Concept: Concept{ID: 9, DeckID: 1, POS: "noun", TargetTerms: []string{"der Bär"}}}, // no translation
	}
	for seed := range uint64(30) {
		got := pickDistractors(target, slices.Clone(pool), ModeTranslate, 3, newRNG(seed))
		ids := map[int64]bool{}
		for _, c := range got {
			ids[c.ID] = true
		}
		if len(got) != 3 {
			t.Fatalf("seed %d: got %d distractors, want 3", seed, len(got))
		}
		for _, bad := range []int64{1, 3, 4, 6, 9} {
			if ids[bad] {
				t.Fatalf("seed %d: distractor %d must not be offered (got %v)", seed, bad, ids)
			}
		}
		if !ids[8] || !ids[5] || ids[2] == ids[7] {
			t.Fatalf("seed %d: got %v, want 8, 5 and exactly one of 2/7", seed, ids)
		}
	}
}

func TestPickDistractorsNotEnough(t *testing.T) {
	target := word(1, 1, "noun", "der Hund", "собака")
	pool := []Candidate{target, word(2, 1, "noun", "die Katze", "кішка")}
	got := pickDistractors(target, pool, ModeTranslate, 3, newRNG(1))
	if len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("pickDistractors() = %v, want only concept 2", got)
	}
}

func TestPickDistractorsImageMode(t *testing.T) {
	img := func(id int64, path string) Candidate {
		c := word(id, 1, "noun", "w"+path, "x"+path)
		c.ImagePath = path
		return c
	}
	target := img(1, "dog.png")
	pool := []Candidate{target, img(2, "cat.png"), img(3, "dog.png"), img(4, "cat.png"), word(5, 1, "noun", "ohne Bild", "без")}
	got := pickDistractors(target, pool, ModeImage, 3, newRNG(1))
	if len(got) != 1 || got[0].ImagePath != "cat.png" {
		t.Fatalf("pickDistractors(image) = %v, want a single cat.png option", got)
	}
}

func TestNextFailed(t *testing.T) {
	t0 := testNow.Add(-24 * time.Hour)
	cfg := testCfg() // RetryAfter 3
	tests := []struct {
		name       string
		cur        *FailedEntry
		correct    bool
		streakNeed int
		wantAction FailedAction
		want       FailedEntry
	}{
		{"wrong, new entry", nil, false, 1, FailedUpsert, FailedEntry{ConceptID: 7, DueSeq: 13, AddedAt: testNow}},
		{"wrong again keeps added time and resets streak", &FailedEntry{ConceptID: 7, CorrectStreak: 1, AddedAt: t0}, false, 2, FailedUpsert, FailedEntry{ConceptID: 7, DueSeq: 13, AddedAt: t0}},
		{"correct, not in list", nil, true, 1, FailedKeep, FailedEntry{}},
		{"correct clears", &FailedEntry{ConceptID: 7, AddedAt: t0}, true, 1, FailedDelete, FailedEntry{}},
		{"correct, needs a second one", &FailedEntry{ConceptID: 7, AddedAt: t0}, true, 2, FailedUpsert, FailedEntry{ConceptID: 7, DueSeq: 13, CorrectStreak: 1, AddedAt: t0}},
		{"second correct clears", &FailedEntry{ConceptID: 7, CorrectStreak: 1, AddedAt: t0}, true, 2, FailedDelete, FailedEntry{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := cfg
			c.RetryStreakToClear = tt.streakNeed
			action, got := nextFailed(tt.cur, 7, tt.correct, 10, testNow, c)
			if action != tt.wantAction || got != tt.want {
				t.Fatalf("nextFailed() = %v, %+v; want %v, %+v", action, got, tt.wantAction, tt.want)
			}
		})
	}
}

func TestModeOrder(t *testing.T) {
	cfg := testCfg()
	tests := []struct {
		modes settings.CardModes
		share int
		want  []Mode
	}{
		{settings.ModesTranslate, 0, []Mode{ModeTranslate}},
		{settings.ModesImage, 0, []Mode{ModeImage}},
		{settings.ModesMix, 0, []Mode{ModeTranslate, ModeImage}},
		{settings.ModesMix, 100, []Mode{ModeImage, ModeTranslate}},
	}
	for _, tt := range tests {
		cfg.Modes, cfg.ImageSharePercent = tt.modes, tt.share
		if got := modeOrder(cfg, newRNG(1)); !slices.Equal(got, tt.want) {
			t.Errorf("modeOrder(%s, %d%%) = %v, want %v", tt.modes, tt.share, got, tt.want)
		}
	}
}
