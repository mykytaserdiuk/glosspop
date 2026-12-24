package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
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

func TestDecksAndDeleteDeck(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	animals := importString(t, s, "Tiere", "de,uk\nder Hund,собака\ndie Katze,кішка\n")
	importString(t, s, "body", "de,uk\ndas Auge,око\n")
	recordWrong(t, s, pairDeUk, "der Hund", 1)

	decks, err := s.Decks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []Deck{{Name: "body", Concepts: 1}, {ID: animals.DeckID, Name: "Tiere", Concepts: 2}}
	want[0].ID = decks[0].ID
	if !slices.Equal(decks, want) {
		t.Fatalf("Decks() = %+v, want %+v", decks, want)
	}

	got, err := s.DeleteDeck(ctx, animals.DeckID)
	if err != nil || got.Name != "Tiere" || got.Concepts != 2 {
		t.Fatalf("DeleteDeck() = %+v, %v", got, err)
	}
	sum, err := s.Summary(ctx, pairDeUk)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Decks != 1 || sum.Concepts != 1 || sum.Failed != 0 || sum.Wrong != 0 {
		t.Fatalf("Summary after delete = %+v; want words, progress and failed list of the deck gone", sum)
	}
	var logRows int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM answer_log`).Scan(&logRows); err != nil || logRows != 0 {
		t.Fatalf("answer_log rows = %d, %v; want 0", logRows, err)
	}
	if _, err := s.DeleteDeck(ctx, animals.DeckID); !errors.Is(err, ErrDeckNotFound) {
		t.Fatalf("DeleteDeck(again) error = %v, want ErrDeckNotFound", err)
	}
}

func TestBackup(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	importString(t, s, "mini", "de,uk\nder Hund,собака\ndie Katze,кішка\n")
	recordWrong(t, s, pairDeUk, "der Hund", 1)

	dest := filepath.Join(t.TempDir(), "backup with space.db")
	if err := os.WriteFile(dest, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Backup(ctx, dest); err != nil {
		t.Fatalf("Backup() error = %v", err)
	}
	copied, err := Open(ctx, dest)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer copied.Close()
	want, _ := s.Summary(ctx, pairDeUk)
	got, err := copied.Summary(ctx, pairDeUk)
	if err != nil || got != want {
		t.Fatalf("backup summary = %+v, %v; want %+v", got, err, want)
	}
	link := filepath.Join(t.TempDir(), "link.db")
	if err := os.Symlink(s.Path(), link); err != nil {
		t.Fatal(err)
	}
	for _, own := range []string{s.Path(), s.Path() + "-wal", link, filepath.Dir(s.Path()) + "/./" + filepath.Base(s.Path())} {
		if err := s.Backup(ctx, own); err == nil {
			t.Fatalf("Backup(%s) succeeded, want an error (the database's own file)", own)
		}
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(dest), ".glosspop-backup-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temporary files left: %v", leftovers)
	}
}

func TestMetaFlag(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	if on, err := s.MetaFlag(ctx, MetaStarterSeeded); err != nil || on {
		t.Fatalf("MetaFlag() before = %v, %v", on, err)
	}
	for range 2 {
		if err := s.SetMetaFlag(ctx, MetaStarterSeeded); err != nil {
			t.Fatal(err)
		}
	}
	if on, err := s.MetaFlag(ctx, MetaStarterSeeded); err != nil || !on {
		t.Fatalf("MetaFlag() after = %v, %v", on, err)
	}
}
