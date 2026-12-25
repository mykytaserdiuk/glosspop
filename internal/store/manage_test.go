package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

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

func TestConceptCreateUpdateDelete(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	imported := importString(t, s, "Tiere", "de,uk,en\nder Hnud,собака,dog\ndie Katze,кішка,cat\n")

	id, err := s.CreateConcept(ctx, "Meine Wörter", "de", ConceptInput{
		Terms: map[string][]string{"de": {"die Maus"}, "uk": {"миша", "мишка"}},
		POS:   "noun", Category: "Tiere", CEFRLevel: "A1",
	}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Concept(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if c.Deck != "Meine Wörter" || !slices.Equal(c.Terms["uk"], []string{"миша", "мишка"}) || c.POS != "noun" || c.Category != "Tiere" || c.CEFRLevel != "A1" {
		t.Fatalf("Concept() = %+v", c)
	}
	if _, err := s.CreateConcept(ctx, "Meine Wörter", "de", ConceptInput{Terms: map[string][]string{"de": {"die Maus"}, "uk": {"x"}}}, testNow); !errors.Is(err, ErrConceptExists) {
		t.Fatalf("CreateConcept(duplicate) error = %v, want ErrConceptExists", err)
	}
	// The same word added while learning the other way round (key language uk).
	if _, err := s.CreateConcept(ctx, "Meine Wörter", "uk", ConceptInput{Terms: map[string][]string{"uk": {"миша"}, "de": {"die Maus"}}}, testNow); !errors.Is(err, ErrConceptExists) {
		t.Fatalf("CreateConcept(duplicate, other key language) error = %v, want ErrConceptExists", err)
	}

	// Fix the typo; en words and progress stay.
	cands, _ := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	dog := candidateByPrompt(t, cands, "der Hnud")
	recordWrong(t, s, pairDeUk, "der Hnud", 1)
	if err := s.UpdateConcept(ctx, dog.ID, ConceptInput{Terms: map[string][]string{"de": {"der Hund"}, "uk": {"пес"}}, POS: "noun"}); err != nil {
		t.Fatal(err)
	}
	c, _ = s.Concept(ctx, dog.ID)
	if !slices.Equal(c.Terms["de"], []string{"der Hund"}) || !slices.Equal(c.Terms["uk"], []string{"пес"}) || !slices.Equal(c.Terms["en"], []string{"dog"}) || c.POS != "noun" {
		t.Fatalf("after update = %+v", c)
	}
	if words, _ := s.FailedWords(ctx, pairDeUk); len(words) != 1 || words[0].Target != "der Hund" {
		t.Fatalf("failed list after update = %+v, want the renamed word", words)
	}
	// The import key followed the main word: the corrected file updates, not duplicates.
	if st := importString(t, s, "Tiere", "de,uk\nder Hund,собака\n"); st.Created != 0 || st.Updated != 1 || st.DeckID != imported.DeckID {
		t.Fatalf("re-import after rename = %+v, want 1 updated", st)
	}
	if err := s.UpdateConcept(ctx, dog.ID, ConceptInput{Terms: map[string][]string{"de": {"die Katze"}}}); !errors.Is(err, ErrConceptExists) {
		t.Fatalf("UpdateConcept(to an existing word) error = %v, want ErrConceptExists", err)
	}

	if err := s.DeleteConcept(ctx, dog.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Concept(ctx, dog.ID); !errors.Is(err, ErrConceptNotFound) {
		t.Fatalf("Concept(deleted) error = %v", err)
	}
	if err := s.DeleteConcept(ctx, dog.ID); !errors.Is(err, ErrConceptNotFound) {
		t.Fatalf("DeleteConcept(again) error = %v", err)
	}
	if err := s.UpdateConcept(ctx, dog.ID, ConceptInput{Terms: map[string][]string{"de": {"x"}}}); !errors.Is(err, ErrConceptNotFound) {
		t.Fatalf("UpdateConcept(deleted) error = %v", err)
	}
}

func TestPairCounts(t *testing.T) {
	s := openTest(t)
	importString(t, s, "mini", "de,uk,en\nder Hund,собака|пес,dog\ndie Katze,кішка,\ndas Pferd,,horse\n")
	got, err := s.PairCounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"de:uk": 2, "uk:de": 2, "de:en": 2, "en:de": 2, "uk:en": 1, "en:uk": 1}
	if len(got) != len(want) {
		t.Fatalf("PairCounts() = %v, want %v", got, want)
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("PairCounts()[%s] = %d, want %d", k, got[k], n)
		}
	}
}

func TestAnswers(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	importString(t, s, "mini", "de,uk\nder Hund,собака\ndie Katze,кішка\n")
	cands, _ := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	record := func(id int64, r quiz.Result, at time.Time) {
		t.Helper()
		if err := s.RecordOutcome(ctx, quiz.Outcome{ConceptID: id, Pair: pairDeUk, Mode: quiz.ModeTranslate,
			Result: r, ShownAt: at, ClosedAt: at, NewAnsweredSeq: 1}); err != nil {
			t.Fatal(err)
		}
	}
	record(cands[0].ID, quiz.ResultCorrect, testNow.Add(-48*time.Hour))
	record(cands[1].ID, quiz.ResultWrong, testNow)
	record(cands[0].ID, quiz.ResultDismissed, testNow)
	record(cands[1].ID, quiz.ResultTimeout, testNow)

	all, err := s.Answers(ctx, time.Time{})
	if err != nil || len(all) != 2 || !all[0].Correct || all[1].Correct || all[1].Pair != pairDeUk || !all[1].At.Equal(testNow) {
		t.Fatalf("Answers(all) = %+v, %v", all, err)
	}
	if recent, _ := s.Answers(ctx, testNow.Add(-time.Hour)); len(recent) != 1 {
		t.Fatalf("Answers(last hour) = %+v, want 1", recent)
	}

	skipped, err := s.Unanswered(ctx, time.Time{})
	if err != nil || len(skipped) != 2 {
		t.Fatalf("Unanswered(all) = %+v, %v; want 2", skipped, err)
	}
	for i, want := range []quiz.Result{quiz.ResultDismissed, quiz.ResultTimeout} {
		if u := skipped[i]; u.Result != want || u.Pair != pairDeUk || !u.At.Equal(testNow) {
			t.Errorf("Unanswered()[%d] = %+v, want %s at %v", i, u, want, testNow)
		}
	}
	if recent, _ := s.Unanswered(ctx, testNow.Add(time.Hour)); len(recent) != 0 {
		t.Fatalf("Unanswered(after now) = %+v, want none", recent)
	}
}

// Answers survive removing their deck: the streak must not shrink.
func TestAnswersKeptAfterDeleteDeck(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	st := importString(t, s, "mini", "de,uk\nder Hund,собака\n")
	recordWrong(t, s, pairDeUk, "der Hund", 1)
	cands, _ := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err := s.RecordOutcome(ctx, quiz.Outcome{ConceptID: cands[0].ID, Pair: pairDeUk, Mode: quiz.ModeTranslate,
		Result: quiz.ResultTimeout, ShownAt: testNow, ClosedAt: testNow}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteDeck(ctx, st.DeckID); err != nil {
		t.Fatal(err)
	}
	if all, err := s.Answers(ctx, time.Time{}); err != nil || len(all) != 1 || all[0].Correct || all[0].Pair != pairDeUk {
		t.Fatalf("Answers after DeleteDeck = %+v, %v; want the one wrong answer", all, err)
	}
	if skipped, err := s.Unanswered(ctx, time.Time{}); err != nil || len(skipped) != 1 || skipped[0].Result != quiz.ResultTimeout {
		t.Fatalf("Unanswered after DeleteDeck = %+v, %v; want the one timeout", skipped, err)
	}
}

// Migration 0006 copies the answers that answer_log already holds.
func TestAnswerHistoryBackfill(t *testing.T) {
	ctx := context.Background()
	path := testPath(t)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	importString(t, s, "mini", "de,uk\nder Hund,собака\ndie Katze,кішка\n")
	cands, _ := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	for i, r := range []quiz.Result{quiz.ResultCorrect, quiz.ResultDismissed, quiz.ResultWrong, quiz.ResultTimeout} {
		at := testNow.Add(time.Duration(i-4) * 24 * time.Hour)
		if err := s.RecordOutcome(ctx, quiz.Outcome{ConceptID: cands[i%2].ID, Pair: pairDeUk, Mode: quiz.ModeTranslate,
			Result: r, ShownAt: at, ClosedAt: at, NewAnsweredSeq: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	// Back to a database of schema 5, written before the history existed
	// (and before migrations 0007 and 0008).
	for _, q := range []string{
		"DROP TABLE answer_history", "DROP TABLE unanswered_history",
		"DROP TABLE schedule_blocks", "DROP TABLE calendar_ignores", "DROP INDEX idx_calendar_events_uid",
		"ALTER TABLE calendar_events DROP COLUMN uid", "ALTER TABLE calendar_events DROP COLUMN title",
		"DROP TABLE example_translations", "DROP TABLE examples", // 0009
		"PRAGMA user_version = 5",
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	s, err = Open(ctx, path)
	if err != nil {
		t.Fatalf("migrate from schema 5: %v", err)
	}
	defer s.Close()
	all, err := s.Answers(ctx, time.Time{})
	if err != nil || len(all) != 2 || !all[0].Correct || all[1].Correct || !all[0].At.Equal(testNow.Add(-4*24*time.Hour)) {
		t.Fatalf("Answers after backfill = %+v, %v; want correct (4 days ago) and wrong", all, err)
	}
	skipped, err := s.Unanswered(ctx, time.Time{})
	if err != nil || len(skipped) != 2 || skipped[0].Result != quiz.ResultDismissed || skipped[1].Result != quiz.ResultTimeout ||
		!skipped[0].At.Equal(testNow.Add(-3*24*time.Hour)) {
		t.Fatalf("Unanswered after backfill = %+v, %v; want dismissed (3 days ago) and timeout", skipped, err)
	}
}

// Migration 0008 copies the cards closed without an answer from answer_log
// and leaves answer_history (streak, answered counts) alone.
func TestUnansweredHistoryBackfill(t *testing.T) {
	ctx := context.Background()
	path := testPath(t)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	importString(t, s, "mini", "de,uk\nder Hund,собака\n")
	cands, _ := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	results := []quiz.Result{quiz.ResultTimeout, quiz.ResultCorrect, quiz.ResultDismissed, quiz.ResultDismissed, quiz.ResultWrong}
	for i, r := range results {
		at := testNow.Add(time.Duration(i-len(results)) * time.Hour)
		if err := s.RecordOutcome(ctx, quiz.Outcome{ConceptID: cands[0].ID, Pair: pairDeUk, Mode: quiz.ModeTranslate,
			Result: r, ShownAt: at, ClosedAt: at, NewAnsweredSeq: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	// Back to schema 7, written before unanswered cards were kept.
	for _, q := range []string{"DROP TABLE unanswered_history", "DROP TABLE example_translations", "DROP TABLE examples", "PRAGMA user_version = 7"} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	s, err = Open(ctx, path)
	if err != nil {
		t.Fatalf("migrate from schema 7: %v", err)
	}
	defer s.Close()
	skipped, err := s.Unanswered(ctx, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	want := []quiz.Result{quiz.ResultTimeout, quiz.ResultDismissed, quiz.ResultDismissed}
	if len(skipped) != len(want) {
		t.Fatalf("Unanswered after backfill = %+v, want %v", skipped, want)
	}
	for i, r := range want {
		if skipped[i].Result != r || skipped[i].Pair != pairDeUk {
			t.Errorf("Unanswered()[%d] = %+v, want %s", i, skipped[i], r)
		}
	}
	if !skipped[0].At.Equal(testNow.Add(-5 * time.Hour)) {
		t.Errorf("first unanswered at %v, want %v", skipped[0].At, testNow.Add(-5*time.Hour))
	}
	if all, err := s.Answers(ctx, time.Time{}); err != nil || len(all) != 2 {
		t.Fatalf("Answers after backfill = %+v, %v; want the 2 answers only", all, err)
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
