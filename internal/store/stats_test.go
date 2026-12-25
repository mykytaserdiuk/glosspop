package store

import (
	"context"
	"slices"
	"testing"

	"glosspop/internal/quiz"
)

func TestWordStats(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	importString(t, s, "tiere", "de,uk,en\nder Hund,собака,dog\ndie Katze,кішка,cat\n")
	importString(t, s, "verben", "de,uk\nrennen,бігти\n")
	importString(t, s, "nur-en", "de,en\nder Baum,tree\n") // no Ukrainian word: not part of de→uk

	pairDeEn := quiz.Pair{Target: "de", Source: "en"}
	cands, err := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	record := func(prompt string, pair quiz.Pair, mode quiz.Mode, r quiz.Result) {
		t.Helper()
		id := candidateByPrompt(t, cands, prompt).ID
		if err := s.RecordOutcome(ctx, quiz.Outcome{ConceptID: id, Pair: pair, Mode: mode,
			Result: r, ShownAt: testNow, ClosedAt: testNow, NewAnsweredSeq: 1}); err != nil {
			t.Fatal(err)
		}
	}
	record("der Hund", pairDeUk, quiz.ModeTranslate, quiz.ResultCorrect)
	record("der Hund", pairDeUk, quiz.ModeTranslate, quiz.ResultWrong)
	record("der Hund", pairDeUk, quiz.ModeImage, quiz.ResultCorrect) // card types are added up
	record("der Hund", pairDeUk, quiz.ModeTranslate, quiz.ResultDismissed)
	record("rennen", pairDeUk, quiz.ModeTranslate, quiz.ResultTimeout)
	record("die Katze", pairDeEn, quiz.ModeTranslate, quiz.ResultCorrect) // another pair

	got, err := s.WordStats(ctx, pairDeUk)
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if got[i].ID == 0 || got[i].DeckID == 0 {
			t.Fatalf("WordStats()[%d] = %+v, missing IDs", i, got[i])
		}
		got[i].ID, got[i].DeckID = 0, 0
	}
	want := []WordStat{
		{Deck: "tiere", Target: "der Hund", Source: "собака", Shown: 4, Correct: 2, Wrong: 1, Unanswered: 1},
		{Deck: "tiere", Target: "die Katze", Source: "кішка"},
		{Deck: "verben", Target: "rennen", Source: "бігти", Shown: 1, Unanswered: 1},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("WordStats(de→uk) =\n%+v\nwant\n%+v", got, want)
	}

	en, err := s.WordStats(ctx, pairDeEn)
	if err != nil {
		t.Fatal(err)
	}
	if len(en) != 3 || en[2].Target != "die Katze" || en[2].Shown != 1 || en[2].Correct != 1 {
		t.Fatalf("WordStats(de→en) = %+v, want der Baum, der Hund, die Katze (shown once)", en)
	}
}
