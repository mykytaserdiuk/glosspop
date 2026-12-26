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

// prepositional marks c as a verb with a preposition.
func prepositional(c Candidate) Candidate {
	c.Tags = []string{"verb", TagPreposition}
	return c
}

func TestSelectNextPrepositionShare(t *testing.T) {
	mixed := func() []Candidate {
		cs := knownRange(1, 8)
		for i := 4; i < 8; i++ { // IDs 5–8
			cs[i] = prepositional(cs[i])
		}
		return cs
	}
	onlyPrep := func() []Candidate {
		cs := knownRange(1, 4)
		for i := range cs {
			cs[i] = prepositional(cs[i])
		}
		return cs
	}
	tests := []struct {
		name         string
		cands        []Candidate
		failed       []FailedEntry
		share        int
		wantPrepFrom int // inclusive range of preposition picks out of 400 draws
		wantPrepTo   int
	}{
		{name: "0 % never asks a preposition", cands: mixed(), share: 0, wantPrepFrom: 0, wantPrepTo: 0},
		{name: "100 % only asks prepositions", cands: mixed(), share: 100, wantPrepFrom: 400, wantPrepTo: 400},
		{name: "70 % mostly prepositions", cands: mixed(), share: 70, wantPrepFrom: 250, wantPrepTo: 310},
		{name: "only one kind ignores the share", cands: onlyPrep(), share: 0, wantPrepFrom: 400, wantPrepTo: 400},
		{
			name:  "a due failed preposition comes first even at 0 %",
			cands: mixed(), share: 0,
			failed:       []FailedEntry{{ConceptID: 6, DueSeq: 1, AddedAt: testNow}},
			wantPrepFrom: 400, wantPrepTo: 400,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testCfg()
			cfg.RecentBuffer = 0
			cfg.PrepositionSharePercent = tt.share
			in := selectInput{Candidates: tt.cands, Failed: tt.failed, AnsweredSeq: 5, Cfg: cfg, Now: testNow}
			rng := newRNG(7)
			prep := 0
			for range 400 {
				got, ok := selectNext(in, rng)
				if !ok {
					t.Fatal("selectNext() returned no selection")
				}
				if isPreposition(got.Candidate) {
					prep++
				}
			}
			if prep < tt.wantPrepFrom || prep > tt.wantPrepTo {
				t.Errorf("prepositions picked %d of 400 times, want %d–%d", prep, tt.wantPrepFrom, tt.wantPrepTo)
			}
		})
	}
}

func TestSelectNextPrepositionShareWithNewWords(t *testing.T) {
	// Prepositions are all new, other words all known: at 100 % the new
	// preposition in deck order is picked, not a known word.
	cs := append(knownRange(1, 3), prepositional(fresh(4)), prepositional(fresh(5)))
	cfg := testCfg()
	cfg.PrepositionSharePercent = 100
	in := selectInput{Candidates: cs, Cfg: cfg, Now: testNow}
	for seed := range uint64(20) {
		got, ok := selectNext(in, newRNG(seed))
		if !ok || got.Candidate.ID != 4 {
			t.Fatalf("seed %d: selectNext() = %d, want new preposition 4", seed, got.Candidate.ID)
		}
	}
}

// At 100 % a verb with a preposition is asked even when every one of them
// is recent or waiting in the failed list; another word only comes when no
// verb with a preposition can be asked at all.
func TestSelectNextPrepositionShareStrict(t *testing.T) {
	tests := []struct {
		name     string
		cands    []Candidate
		failed   []FailedEntry
		recent   []int64
		newToday int
		wantPrep bool
	}{
		{
			name:     "prepositions only in the recent buffer",
			cands:    append(knownRange(1, 4), prepositional(known(5, 1, 0, testNow)), prepositional(known(6, 1, 0, testNow))),
			recent:   []int64{5, 6},
			wantPrep: true,
		},
		{
			name:     "prepositions only in the failed list, not due",
			cands:    append(knownRange(1, 4), prepositional(known(5, 1, 0, testNow)), prepositional(known(6, 1, 0, testNow))),
			failed:   []FailedEntry{{ConceptID: 5, DueSeq: 99}, {ConceptID: 6, DueSeq: 99}},
			wantPrep: true,
		},
		{
			name:     "new prepositions within the daily limit",
			cands:    append(knownRange(1, 4), prepositional(fresh(5)), prepositional(fresh(6))),
			newToday: 9,
			wantPrep: true,
		},
		{
			name:     "new prepositions after the daily limit fall back to other words",
			cands:    append(knownRange(1, 4), prepositional(fresh(5)), prepositional(fresh(6))),
			newToday: 10,
			wantPrep: false,
		},
		{
			name:     "the only preposition was the last card",
			cands:    append(knownRange(1, 4), prepositional(known(5, 1, 0, testNow))),
			recent:   []int64{5},
			wantPrep: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testCfg()
			cfg.PrepositionSharePercent = 100
			in := selectInput{
				Candidates: tt.cands, Failed: tt.failed, AnsweredSeq: 5,
				NewToday: tt.newToday, Recent: tt.recent, Cfg: cfg, Now: testNow,
			}
			for seed := range uint64(50) {
				got, ok := selectNext(in, newRNG(seed))
				if !ok {
					t.Fatalf("seed %d: no selection", seed)
				}
				if isPreposition(got.Candidate) != tt.wantPrep {
					t.Fatalf("seed %d: selectNext() = %d (preposition %v), want preposition %v",
						seed, got.Candidate.ID, isPreposition(got.Candidate), tt.wantPrep)
				}
			}
		})
	}
}

// Below 100 % the recent buffer outranks the drawn kind: when every verb with
// a preposition was shown recently, another word that was not comes instead;
// only when both kinds are recent does a recent concept come back.
func TestSelectNextRecentBeforeKind(t *testing.T) {
	tests := []struct {
		name      string
		recent    []int64
		wantPrep  bool
		wantOther bool
	}{
		{name: "prepositions recent, other words not", recent: []int64{5, 6}, wantOther: true},
		{name: "other words recent, prepositions not", recent: []int64{1, 2, 3, 4}, wantPrep: true},
		{name: "everything recent", recent: []int64{6, 5, 4, 3, 2, 1}, wantPrep: true, wantOther: true},
	}
	cands := append(knownRange(1, 4), prepositional(known(5, 1, 0, testNow)), prepositional(known(6, 1, 0, testNow)))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testCfg()
			cfg.PrepositionSharePercent = 50
			cfg.RecentBuffer = 10
			in := selectInput{Candidates: cands, AnsweredSeq: 5, NewToday: cfg.NewPerDay, Recent: tt.recent, Cfg: cfg, Now: testNow}
			for seed := range uint64(50) {
				got, ok := selectNext(in, newRNG(seed))
				if !ok {
					t.Fatalf("seed %d: no selection", seed)
				}
				if got.Candidate.ID == tt.recent[0] {
					t.Fatalf("seed %d: selectNext() repeated the last concept %d", seed, got.Candidate.ID)
				}
				prep := isPreposition(got.Candidate)
				if (prep && !tt.wantPrep) || (!prep && !tt.wantOther) {
					t.Fatalf("seed %d: selectNext() = %d (preposition %v), want preposition %v / other %v",
						seed, got.Candidate.ID, prep, tt.wantPrep, tt.wantOther)
				}
			}
		})
	}
}

// A due failed card that was dismissed (Esc, timeout) stays due. It waits
// for RetryAfter other cards instead of coming back after a single one.
func TestSelectNextDismissedDueFailedWaits(t *testing.T) {
	tests := []struct {
		name       string
		recent     []int64
		wantRepeat bool
	}{
		{name: "shown two cards ago", recent: []int64{1, 3}, wantRepeat: false},
		{name: "shown three cards ago", recent: []int64{1, 2, 3}, wantRepeat: false},
		{name: "shown four cards ago", recent: []int64{1, 2, 4, 3}, wantRepeat: true},
		{name: "not shown since", recent: []int64{1, 2}, wantRepeat: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := selectInput{
				Candidates:  knownRange(1, 8),
				Failed:      []FailedEntry{{ConceptID: 3, DueSeq: 1}},
				AnsweredSeq: 5,
				NewToday:    10,
				Recent:      tt.recent,
				Cfg:         testCfg(), // RetryAfter 3
				Now:         testNow,
			}
			for seed := range uint64(50) {
				got, ok := selectNext(in, newRNG(seed))
				if !ok {
					t.Fatalf("seed %d: no selection", seed)
				}
				if tt.wantRepeat != (got.Candidate.ID == 3 && got.IsRepeat) {
					t.Fatalf("seed %d: selectNext() = %d (repeat %v), want the due card %v",
						seed, got.Candidate.ID, got.IsRepeat, tt.wantRepeat)
				}
			}
		})
	}
}

// When no new word may come and every known word is recent, the fallback
// takes the older half of the recent words, so a few known words
// take turns instead of coming back after one or two cards.
func TestSelectNextFallbackPrefersOldest(t *testing.T) {
	cfg := testCfg()
	cfg.RecentBuffer = 10
	cfg.NewPerDay = 0 // no new word, not even beyond the limit
	in := selectInput{
		Candidates:  append(knownRange(1, 6), fresh(7)),
		AnsweredSeq: 5,
		NewToday:    cfg.NewPerDay,
		Recent:      []int64{1, 2, 3, 4, 5, 6}, // 1 is the last card, 6 the oldest
		Cfg:         cfg,
		Now:         testNow,
	}
	seen := map[int64]bool{}
	for seed := range uint64(200) {
		got, ok := selectNext(in, newRNG(seed))
		if !ok {
			t.Fatalf("seed %d: no selection", seed)
		}
		seen[got.Candidate.ID] = true
	}
	for id := range seen {
		if id < 4 || id > 6 {
			t.Errorf("concept %d was selected, want only the older half 4–6", id)
		}
	}
	if len(seen) < 2 {
		t.Errorf("selected only %v, want some variety within the older half", seen)
	}
}

// A concept outside the recent list (here a failed one that is not due yet)
// beats repeating a recent one in the fallback.
func TestSelectNextFallbackPrefersNotRecent(t *testing.T) {
	cfg := testCfg()
	cfg.RecentBuffer = 10
	in := selectInput{
		Candidates:  knownRange(1, 4),
		Failed:      []FailedEntry{{ConceptID: 4, DueSeq: 50}},
		AnsweredSeq: 5,
		NewToday:    cfg.NewPerDay,
		Recent:      []int64{1, 2, 3},
		Cfg:         cfg,
		Now:         testNow,
	}
	for seed := range uint64(50) {
		got, ok := selectNext(in, newRNG(seed))
		if !ok || got.Candidate.ID != 4 || got.IsRepeat {
			t.Fatalf("seed %d: selectNext() = %d (repeat %v), want 4 without repeat flag", seed, got.Candidate.ID, got.IsRepeat)
		}
	}
}

// Below 100 % the fallback ignores the drawn kind: the only known verb with
// a preposition does not come back every time its kind is drawn.
func TestSelectNextFallbackIgnoresKind(t *testing.T) {
	cfg := testCfg()
	cfg.RecentBuffer = 10
	cfg.PrepositionSharePercent = 50
	in := selectInput{
		Candidates:  append(knownRange(1, 4), prepositional(known(5, 1, 0, testNow))),
		AnsweredSeq: 5,
		NewToday:    cfg.NewPerDay,
		Recent:      []int64{2, 5, 1, 3, 4},
		Cfg:         cfg,
		Now:         testNow,
	}
	for seed := range uint64(100) {
		got, ok := selectNext(in, newRNG(seed))
		if !ok {
			t.Fatalf("seed %d: no selection", seed)
		}
		if got.Candidate.ID != 3 && got.Candidate.ID != 4 {
			t.Fatalf("seed %d: selectNext() = %d, want 3 or 4 (shown longest ago)", seed, got.Candidate.ID)
		}
	}
}

// Once every known word is recent, a new word comes even though the daily
// limit is reached, drawn kind first. The limit holds while a known word is
// outside the buffer (also a failed one that is not due yet), with a limit of
// 0 and without any known word.
func TestSelectNextBeyondDailyLimit(t *testing.T) {
	tests := []struct {
		name      string
		cands     []Candidate
		failed    []FailedEntry
		recent    []int64
		newPerDay int
		share     int
		want      []int64 // allowed results; nil = no selection
	}{
		{
			name:      "all known recent",
			cands:     append(knownRange(1, 3), fresh(7), fresh(5)),
			recent:    []int64{1, 2, 3},
			newPerDay: 10,
			want:      []int64{5},
		},
		{
			name:      "a known word outside the buffer",
			cands:     append(knownRange(1, 4), fresh(5)),
			recent:    []int64{1, 2, 3},
			newPerDay: 10,
			want:      []int64{4},
		},
		{
			name:      "a failed word outside the buffer, not due",
			cands:     append(knownRange(1, 4), fresh(5)),
			failed:    []FailedEntry{{ConceptID: 4, DueSeq: 50}},
			recent:    []int64{1, 2, 3},
			newPerDay: 10,
			want:      []int64{4},
		},
		{
			name:      "limit 0 asks for no new words",
			cands:     append(knownRange(1, 3), fresh(5)),
			recent:    []int64{1, 2, 3},
			newPerDay: 0,
			want:      []int64{2, 3},
		},
		{
			name:      "no known word",
			cands:     []Candidate{fresh(5), fresh(6)},
			newPerDay: 10,
		},
		{
			name:      "drawn kind first, strict share",
			cands:     append(knownRange(1, 3), fresh(5), prepositional(fresh(6)), prepositional(known(8, 1, 0, testNow))),
			recent:    []int64{8, 1, 2, 3},
			newPerDay: 10,
			share:     100,
			want:      []int64{6},
		},
		{
			name:      "the other kind's known words count, share 50",
			cands:     append(knownRange(1, 3), prepositional(fresh(6)), prepositional(known(8, 1, 0, testNow))),
			recent:    []int64{8, 1, 2},
			newPerDay: 10,
			share:     50,
			want:      []int64{3},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testCfg()
			cfg.RecentBuffer = 10
			cfg.NewPerDay = tt.newPerDay
			cfg.PrepositionSharePercent = tt.share
			in := selectInput{
				Candidates: tt.cands, Failed: tt.failed, AnsweredSeq: 5,
				NewToday: tt.newPerDay, Recent: tt.recent, Cfg: cfg, Now: testNow,
			}
			for seed := range uint64(50) {
				got, ok := selectNext(in, newRNG(seed))
				if tt.want == nil {
					if ok {
						t.Fatalf("seed %d: selectNext() = %d, want no selection", seed, got.Candidate.ID)
					}
					continue
				}
				if !ok || !slices.Contains(tt.want, got.Candidate.ID) {
					t.Fatalf("seed %d: selectNext() = %d (ok %v), want one of %v", seed, got.Candidate.ID, ok, tt.want)
				}
			}
		})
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

func TestPickDistractorsSameKind(t *testing.T) {
	prep := func(c Candidate) Candidate {
		c.Tags = []string{TagPreposition}
		return c
	}
	plain := word(1, 1, "verb", "bewältigen", "долати")
	waiting := prep(word(2, 2, "verb", "warten auf (+Akk.)", "чекати на"))
	pool := []Candidate{
		plain,
		waiting,
		prep(word(3, 2, "verb", "denken an (+Akk.)", "думати про")),
		prep(word(4, 1, "verb", "sich kümmern um (+Akk.)", "піклуватися про")), // same deck as plain
		word(5, 1, "verb", "begründen", "обґрунтовувати"),
		word(6, 3, "verb", "beurteilen", "оцінювати"),
		word(7, 3, "noun", "die Auswirkung", "вплив"),
	}
	tests := []struct {
		name   string
		target Candidate
		n      int
		want   []int64 // the distractors in any order
	}{
		{"plain verb gets no verb with a preposition", plain, 3, []int64{5, 6, 7}},
		{"verb with a preposition gets its kind first", waiting, 2, []int64{3, 4}},
		{"the other kind fills up when too few are left", waiting, 5, []int64{1, 3, 4, 5, 6}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for seed := range uint64(20) {
				got := pickDistractors(tt.target, slices.Clone(pool), ModeTranslate, tt.n, newRNG(seed))
				ids := make([]int64, 0, len(got))
				for _, c := range got {
					ids = append(ids, c.ID)
				}
				slices.Sort(ids)
				if !slices.Equal(ids, tt.want) {
					t.Fatalf("seed %d: distractors %v, want %v", seed, ids, tt.want)
				}
			}
		})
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
		{"correct before due keeps the entry", &FailedEntry{ConceptID: 7, DueSeq: 12, AddedAt: t0}, true, 1, FailedKeep, FailedEntry{}},
		{"correct when just due clears", &FailedEntry{ConceptID: 7, DueSeq: 9, AddedAt: t0}, true, 1, FailedDelete, FailedEntry{}},
		{"wrong before due sets due anew", &FailedEntry{ConceptID: 7, DueSeq: 12, CorrectStreak: 1, AddedAt: t0}, false, 2, FailedUpsert, FailedEntry{ConceptID: 7, DueSeq: 13, AddedAt: t0}},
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
