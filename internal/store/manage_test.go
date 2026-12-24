package store

import (
	"context"
	"testing"

	"glosspop/internal/quiz"
)

// recordWrong stores a wrong answer for the concept with the given prompt,
// which puts it into the failed list of the pair.
func recordWrong(t *testing.T, s *Store, pair quiz.Pair, prompt string, seq int64) {
	t.Helper()
	ctx := context.Background()
	cands, err := s.Candidates(ctx, pair, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	c := candidateByPrompt(t, cands, prompt)
	err = s.RecordOutcome(ctx, quiz.Outcome{
		ConceptID: c.ID, Pair: pair, Mode: quiz.ModeTranslate, Result: quiz.ResultWrong,
		ShownAt: testNow, ClosedAt: testNow, NewAnsweredSeq: seq,
		FailedAction: quiz.FailedUpsert,
		Failed:       quiz.FailedEntry{ConceptID: c.ID, DueSeq: seq + 5, AddedAt: testNow},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestClearFailed(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	importString(t, s, "mini", "de,uk,en\nder Hund,собака,dog\ndie Katze,кішка,cat\n")
	pairDeEn := quiz.Pair{Target: "de", Source: "en"}
	recordWrong(t, s, pairDeUk, "der Hund", 1)
	recordWrong(t, s, pairDeUk, "die Katze", 2)
	recordWrong(t, s, pairDeEn, "der Hund", 3)
	// The same word failed as a picture card too: it still counts as one word.
	cands, err := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	dog := candidateByPrompt(t, cands, "der Hund")
	if err := s.RecordOutcome(ctx, quiz.Outcome{
		ConceptID: dog.ID, Pair: pairDeUk, Mode: quiz.ModeImage, Result: quiz.ResultWrong,
		ShownAt: testNow, ClosedAt: testNow, NewAnsweredSeq: 4,
		FailedAction: quiz.FailedUpsert,
		Failed:       quiz.FailedEntry{ConceptID: dog.ID, DueSeq: 9, AddedAt: testNow},
	}); err != nil {
		t.Fatal(err)
	}

	n, err := s.ClearFailed(ctx, pairDeUk)
	if err != nil || n != 2 {
		t.Fatalf("ClearFailed(de→uk) = %d, %v; want 2 words", n, err)
	}
	if words, _ := s.FailedWords(ctx, pairDeUk); len(words) != 0 {
		t.Errorf("de→uk failed list = %+v, want empty", words)
	}
	if words, _ := s.FailedWords(ctx, pairDeEn); len(words) != 1 {
		t.Errorf("de→en failed list = %+v, want 1 entry (other pair untouched)", words)
	}
	if sum, _ := s.Summary(ctx, pairDeUk); sum.Wrong != 3 {
		t.Errorf("de→uk wrong answers = %d, want 3 (progress kept)", sum.Wrong)
	}
	if n, err := s.ClearFailed(ctx, pairDeUk); err != nil || n != 0 {
		t.Errorf("second ClearFailed = %d, %v; want 0", n, err)
	}
}
