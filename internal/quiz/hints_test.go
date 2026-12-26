package quiz

import (
	"context"
	"slices"
	"testing"

	"glosspop/internal/settings"
)

func TestHintsFor(t *testing.T) {
	plain := Candidate{}
	tests := []struct {
		name     string
		c        Candidate
		inFailed bool
		hints    string
		want     bool
	}{
		{"off never", Candidate{Concept: Concept{Tags: []string{TagHard}}}, true, settings.HintsOff, false},
		{"empty setting is off", Candidate{Concept: Concept{Tags: []string{TagHard}}}, false, "", false},
		{"always", plain, false, settings.HintsAlways, true},
		{"hard: plain word", plain, false, settings.HintsHard, false},
		{"hard: tag schwer", Candidate{Concept: Concept{Tags: []string{TagHard}}}, false, settings.HintsHard, true},
		{"hard: tag unklar", Candidate{Concept: Concept{Tags: []string{"x", TagUnclear}}}, false, settings.HintsHard, true},
		{"hard: in failed list", plain, true, settings.HintsHard, true},
		{"hard: 1 of 3 wrong", Candidate{Stats: Stats{Correct: 2, Wrong: 1}}, false, settings.HintsHard, false},
		{"hard: 2 of 5 wrong", Candidate{Stats: Stats{Correct: 3, Wrong: 2}}, false, settings.HintsHard, true},
		{"hard: 2 of 2 wrong, too few answers", Candidate{Stats: Stats{Wrong: 2}}, false, settings.HintsHard, false},
		{"hard: unanswered cards do not count", Candidate{Stats: Stats{Shown: 9, Correct: 2, Wrong: 1}}, false, settings.HintsHard, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HintsFor(tt.c, tt.inFailed, tt.hints); got != tt.want {
				t.Fatalf("HintsFor() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSplitContext(t *testing.T) {
	tests := []struct {
		sentence, prompt string
		want             Context
	}{
		{"Das Unternehmen setzt auf nachhaltige Verpackungen.", "nachhaltig",
			Context{"Das Unternehmen setzt auf ", "nachhaltige", " Verpackungen."}},
		{"Ihr Ansatz überzeugt.", "der Ansatz", Context{"Ihr ", "Ansatz", " überzeugt."}},
		{"Ich warte auf den Bus.", "warten auf (+Akk.)", Context{"Ich ", "warte", " auf den Bus."}},
		{"Wir freuen uns.", "sich freuen", Context{"Wir ", "freuen", " uns."}},
		{"Die Maßnahmen wirken.", "die Maßnahme", Context{"Die ", "Maßnahmen", " wirken."}},
		{"Er ging nach Hause.", "gehen", Context{Before: "Er ging nach Hause."}},
		{"Kein Wort.", "(+Akk.)", Context{Before: "Kein Wort."}},
	}
	for _, tt := range tests {
		if got := SplitContext(tt.sentence, tt.prompt); got != tt.want {
			t.Errorf("SplitContext(%q, %q) = %+v, want %+v", tt.sentence, tt.prompt, got, tt.want)
		}
	}
}

// hardWords are adjectives whose translations need hints; 1 is tagged hard.
var hardWords = []Concept{
	{ID: 1, DeckID: 1, POS: "adj", Tags: []string{TagHard}, TargetTerms: []string{"nachhaltig"}, SourceTerms: []string{"сталий", "екологічний"}},
	{ID: 2, DeckID: 1, POS: "adj", TargetTerms: []string{"streng"}, SourceTerms: []string{"суворий"}},
	{ID: 3, DeckID: 1, POS: "adj", TargetTerms: []string{"verständlich"}, SourceTerms: []string{"зрозумілий"}},
	{ID: 4, DeckID: 1, POS: "adj", TargetTerms: []string{"zielstrebig"}, SourceTerms: []string{"цілеспрямований"}},
}

func hardWordHints() map[int64]HintData {
	return map[int64]HintData{
		1: {Context: "Wir kaufen nachhaltige Produkte.", Bridge: "sustainable", Note: "про розвиток"},
		2: {Bridge: "strict"},
		3: {Bridge: "understandable"},
		4: {Bridge: "determined"},
	}
}

// nextCardFor draws cards, dismissing the others, until the prompt is the
// wanted one.
func nextCardFor(t *testing.T, svc *Service, prompt string) Card {
	t.Helper()
	for range 50 {
		card, err := svc.Next(context.Background())
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}
		if card.Prompt == prompt {
			return card
		}
		if err := svc.Dismiss(context.Background(), card.ID, false); err != nil {
			t.Fatalf("Dismiss() error = %v", err)
		}
	}
	t.Fatalf("no card for %q", prompt)
	return Card{}
}

func TestServiceHintsOnHardWord(t *testing.T) {
	ctx := context.Background()
	cfg := serviceCfg()
	cfg.Hints, cfg.HintLang, cfg.ExplainAnswers = settings.HintsHard, "en", true
	svc, repo, _ := newTestService(t, cfg, hardWords...)
	repo.hints = hardWordHints()

	card := nextCardFor(t, svc, "nachhaltig")
	want := Context{"Wir kaufen ", "nachhaltige", " Produkte."}
	if card.Context == nil || *card.Context != want || !card.Explain {
		t.Fatalf("card context = %+v, explain = %v, want %+v and explain", card.Context, card.Explain, want)
	}
	for _, o := range card.Options {
		if o.Hint != repo.hints[o.ID].Bridge {
			t.Fatalf("option %d hint = %q, want %q", o.ID, o.Hint, repo.hints[o.ID].Bridge)
		}
	}
	var wrong int64
	for _, o := range card.Options {
		if o.ID != 1 {
			wrong = o.ID
		}
	}
	res, err := svc.Answer(ctx, card.ID, wrong)
	if err != nil {
		t.Fatalf("Answer() error = %v", err)
	}
	if len(res.CorrectTerms) != 2 || res.CorrectNote != "про розвиток" || res.CorrectHint != "sustainable" ||
		res.ChosenMeaning != hardWords[wrong-1].TargetTerms[0] {
		t.Fatalf("Answer(wrong) explanation = %+v", res)
	}
}

func TestServiceHintsPlainWordOnlyExplains(t *testing.T) {
	ctx := context.Background()
	cfg := serviceCfg()
	cfg.Hints, cfg.HintLang, cfg.ExplainAnswers = settings.HintsHard, "en", true
	svc, repo, _ := newTestService(t, cfg, hardWords...)
	repo.hints = hardWordHints()
	repo.hints[2] = HintData{Context: "Der Lehrer ist streng.", Bridge: "strict"}

	card := nextCardFor(t, svc, "streng")
	if card.Context != nil || !card.Explain {
		t.Fatalf("plain word: context = %+v, explain = %v; want no context but explain", card.Context, card.Explain)
	}
	for _, o := range card.Options {
		if o.Hint != "" {
			t.Fatalf("plain word: option %d has hint %q", o.ID, o.Hint)
		}
	}
	res, err := svc.Answer(ctx, card.ID, 2)
	if err != nil {
		t.Fatalf("Answer() error = %v", err)
	}
	if !res.Correct || res.ChosenMeaning != "" || res.CorrectHint != "strict" {
		t.Fatalf("Answer(correct) = %+v, want correct without chosen meaning", res)
	}
}

func TestServiceBridgeOnlyWhenEveryOptionHasOne(t *testing.T) {
	cfg := serviceCfg()
	cfg.Hints, cfg.HintLang = settings.HintsAlways, "en"
	svc, repo, _ := newTestService(t, cfg, hardWords...)
	repo.hints = hardWordHints()
	delete(repo.hints, 3)

	card := nextCardFor(t, svc, "nachhaltig")
	for _, o := range card.Options {
		if o.Hint != "" {
			t.Fatalf("option %d has hint %q although one option has none", o.ID, o.Hint)
		}
	}
	if card.Context == nil {
		t.Fatal("context missing; it does not depend on the other options")
	}
}

func TestServiceHintLangOfPairIsSkipped(t *testing.T) {
	cfg := serviceCfg()
	cfg.Hints, cfg.HintLang = settings.HintsAlways, "uk" // the source language
	svc, repo, _ := newTestService(t, cfg, hardWords...)
	repo.hints = hardWordHints()
	card := nextCardFor(t, svc, "nachhaltig")
	if repo.hintLang != "" {
		t.Fatalf("HintData asked for %q, want no hint language", repo.hintLang)
	}
	for _, o := range card.Options {
		if o.Hint != "" {
			t.Fatalf("option %d has hint %q", o.ID, o.Hint)
		}
	}
}

func TestServiceHintsOff(t *testing.T) {
	ctx := context.Background()
	cfg := serviceCfg()
	cfg.Hints, cfg.HintLang = settings.HintsOff, "en"
	svc, repo, _ := newTestService(t, cfg, hardWords...)
	repo.hints = hardWordHints()
	card := nextCardFor(t, svc, "nachhaltig")
	if card.Context != nil || card.Explain || card.Options[0].Hint != "" {
		t.Fatalf("hints off: card = %+v", card)
	}
	res, err := svc.Answer(ctx, card.ID, 1)
	if err != nil {
		t.Fatalf("Answer() error = %v", err)
	}
	if res.CorrectTerms != nil || res.CorrectHint != "" {
		t.Fatalf("hints off: answer = %+v, want no explanation", res)
	}
}

// Without the explanation a hard word keeps its hints, the answer explains
// nothing, and a plain word does not even load hint data.
func TestServiceHintsWithoutExplanation(t *testing.T) {
	ctx := context.Background()
	cfg := serviceCfg()
	cfg.Hints, cfg.HintLang, cfg.ExplainAnswers = settings.HintsHard, "en", false
	svc, repo, _ := newTestService(t, cfg, hardWords...)
	repo.hints = hardWordHints()

	card := nextCardFor(t, svc, "nachhaltig")
	if card.Explain || card.Context == nil || card.Options[0].Hint == "" {
		t.Fatalf("hard word without explanation: card = %+v, want hints but no explain", card)
	}
	var wrong int64
	for _, o := range card.Options {
		if o.ID != 1 {
			wrong = o.ID
		}
	}
	res, err := svc.Answer(ctx, card.ID, wrong)
	if err != nil {
		t.Fatalf("Answer() error = %v", err)
	}
	if res.CorrectTerms != nil || res.CorrectHint != "" || res.ChosenMeaning != "" {
		t.Fatalf("answer without explanation = %+v", res)
	}

	// No hard word at all: no card needs hint data.
	plainWords := slices.Clone(hardWords)
	plainWords[0].Tags = nil
	svc, repo, _ = newTestService(t, cfg, plainWords...)
	repo.hints = hardWordHints()
	plain := nextCardFor(t, svc, "streng")
	if plain.Explain || plain.Context != nil || repo.hintCalls != 0 {
		t.Fatalf("plain word without explanation: card = %+v, HintData calls = %d", plain, repo.hintCalls)
	}
}
