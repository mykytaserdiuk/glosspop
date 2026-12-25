package store

import (
	"context"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"glosspop/internal/importer"
	"glosspop/internal/quiz"
	"glosspop/internal/settings"
)

var (
	testNow  = time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	pairDeUk = quiz.Pair{Target: "de", Source: "uk"}
)

func testPath(t *testing.T) string {
	t.Helper()
	// The space mirrors "Application Support" in the real macOS path.
	return filepath.Join(t.TempDir(), "with space", "glosspop.db")
}

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), testPath(t))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOpenMigratesAndReopens(t *testing.T) {
	ctx := context.Background()
	path := testPath(t)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if v, err := s.SchemaVersion(ctx); err != nil || v != 7 {
		t.Fatalf("SchemaVersion() = %d, %v; want 7", v, err)
	}
	var fk int
	var journal string
	if err := s.db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, %v; want 1", fk, err)
	}
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journal); err != nil || journal != "wal" {
		t.Fatalf("journal_mode = %q, %v; want wal", journal, err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	s, err = Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen error = %v", err)
	}
	defer s.Close()
	if v, _ := s.SchemaVersion(ctx); v != 7 {
		t.Fatalf("SchemaVersion() after reopen = %d, want 7", v)
	}
}

func TestOpenRejectsNewerSchema(t *testing.T) {
	ctx := context.Background()
	path := testPath(t)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if _, err := s.db.ExecContext(ctx, "PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(ctx, path); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("Open() of a newer database = %v, want an error about a newer schema", err)
	}
}

func TestLoadMigrations(t *testing.T) {
	if ms, err := loadMigrations(migrationFS); err != nil || len(ms) == 0 {
		t.Fatalf("embedded migrations: %d, %v", len(ms), err)
	}
	tests := []struct {
		name string
		fsys fstest.MapFS
		want string
	}{
		{"gap", fstest.MapFS{
			"migrations/0001_a.sql": {Data: []byte("SELECT 1;")},
			"migrations/0003_c.sql": {Data: []byte("SELECT 1;")},
		}, "contiguous"},
		{"bad name", fstest.MapFS{
			"migrations/init.sql": {Data: []byte("SELECT 1;")},
		}, "name must look like"},
	}
	for _, tt := range tests {
		if _, err := loadMigrations(tt.fsys); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: loadMigrations() = %v, want error containing %q", tt.name, err, tt.want)
		}
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	ctx := context.Background()
	path := testPath(t)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadSettings(ctx)
	if err != nil {
		t.Fatalf("LoadSettings() on a new database: %v", err)
	}
	if got.TargetLang != settings.Default().TargetLang || got.RetryAfter != settings.Default().RetryAfter {
		t.Fatalf("LoadSettings() = %+v, want defaults", got)
	}

	if err := got.Set("target_lang", "en"); err != nil {
		t.Fatal(err)
	}
	if err := got.Set("active_weekdays", "[1,2,3,4,5]"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSettings(ctx, got); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	s.Close()

	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	again, err := s.LoadSettings(ctx)
	if err != nil {
		t.Fatalf("LoadSettings() after reopen: %v", err)
	}
	if again.TargetLang != "en" || !slices.Equal(again.ActiveWeekdays, []int{1, 2, 3, 4, 5}) {
		t.Fatalf("LoadSettings() = %+v, want saved values", again)
	}
}

func TestSettingsInvalid(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	bad := settings.Default()
	bad.OptionsCount = 9
	if err := s.SaveSettings(ctx, bad); err == nil {
		t.Fatal("SaveSettings() accepted invalid settings")
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('options_count', '9')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadSettings(ctx); err == nil || !strings.Contains(err.Error(), "options_count") {
		t.Fatalf("LoadSettings() with an invalid stored value = %v, want an options_count error", err)
	}
}

func importString(t *testing.T, s *Store, name, csv string) ImportStats {
	t.Helper()
	d, err := importer.Parse(strings.NewReader(csv), name)
	if err != nil {
		t.Fatalf("importer.Parse() error = %v", err)
	}
	st, err := s.ImportDeck(context.Background(), d, testNow)
	if err != nil {
		t.Fatalf("ImportDeck() error = %v", err)
	}
	return st
}

func candidateByPrompt(t *testing.T, cs []quiz.Candidate, prompt string) quiz.Candidate {
	t.Helper()
	for _, c := range cs {
		if len(c.TargetTerms) > 0 && c.TargetTerms[0] == prompt {
			return c
		}
	}
	t.Fatalf("no candidate %q in %v", prompt, cs)
	return quiz.Candidate{}
}

func TestImportDeckCreatesAndUpdates(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	first := importString(t, s, "animals",
		"de,uk,image,pos\nder Hund,собака|пес,dog.png,noun\ndie Katze,кішка,cat.png,noun\n")
	if first.Created != 2 || first.Updated != 0 {
		t.Fatalf("first import = %+v, want 2 created", first)
	}
	cands, err := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	dog := candidateByPrompt(t, cands, "der Hund")
	if !slices.Equal(dog.SourceTerms, []string{"собака", "пес"}) || dog.ImagePath != "dog.png" || dog.POS != "noun" {
		t.Fatalf("dog after first import = %+v", dog)
	}

	// Second file: changed translation, a new word, an extra language, no image/pos columns.
	second := importString(t, s, "animals", "de,uk,en\nder Hund,пес,dog\ndas Pferd,кінь,horse\n")
	if second.Created != 1 || second.Updated != 1 || second.DeckID != first.DeckID {
		t.Fatalf("second import = %+v, want 1 created, 1 updated, same deck", second)
	}
	cands, err = s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 3 {
		t.Fatalf("got %d concepts, want 3 (nothing duplicated, nothing deleted)", len(cands))
	}
	dog2 := candidateByPrompt(t, cands, "der Hund")
	if dog2.ID != dog.ID {
		t.Fatalf("dog got a new ID %d (was %d); progress would be lost", dog2.ID, dog.ID)
	}
	if !slices.Equal(dog2.SourceTerms, []string{"пес"}) || dog2.ImagePath != "dog.png" || dog2.POS != "noun" {
		t.Fatalf("dog after update = %+v, want uk replaced, image and pos kept", dog2)
	}

	en, err := s.Candidates(ctx, quiz.Pair{Target: "de", Source: "en"}, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	if got := candidateByPrompt(t, en, "der Hund").SourceTerms; !slices.Equal(got, []string{"dog"}) {
		t.Fatalf("de→en terms for dog = %v, want [dog]", got)
	}
	if got := candidateByPrompt(t, en, "die Katze").SourceTerms; got != nil {
		t.Fatalf("de→en terms for cat = %v, want none", got)
	}
}

type manualClock struct{ t time.Time }

func (c *manualClock) Now() time.Time { return c.t }

// TestQuizWithStore plays the starter deck through the real quiz service
// against SQLite.
func TestQuizWithStore(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	deck, err := importer.ParseFile(filepath.Join("..", "..", "assets", "decks", "basics.csv"))
	if err != nil {
		t.Fatalf("starter deck does not parse: %v", err)
	}
	if st, err := s.ImportDeck(ctx, deck, testNow); err != nil || st.Created != len(deck.Entries) {
		t.Fatalf("ImportDeck(starter) = %+v, %v", st, err)
	}
	answer := map[string]string{} // German prompt → Ukrainian answer
	for _, e := range deck.Entries {
		answer[e.Terms["de"][0]] = e.Terms["uk"][0]
	}
	option := func(c quiz.Card, correct bool) quiz.Option {
		for _, o := range c.Options {
			if (o.Text == answer[c.Prompt]) == correct {
				return o
			}
		}
		t.Fatalf("card %+v has no option with correct=%v", c, correct)
		return quiz.Option{}
	}

	cfg := quiz.ConfigFromSettings(settings.Default())
	cfg.RetryAfter = 3
	cfg.NewPerDay = 1000
	clock := &manualClock{t: testNow}
	svc := quiz.NewService(s, clock, rand.New(rand.NewPCG(7, 8)), cfg)
	next := func() quiz.Card {
		t.Helper()
		clock.t = clock.t.Add(time.Minute)
		c, err := svc.Next(ctx)
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}
		return c
	}

	// Wrong answer → failed list.
	card := next()
	failedPrompt := card.Prompt
	res, err := svc.Answer(ctx, card.ID, option(card, false).ID)
	if err != nil || res.Correct || res.CorrectText != answer[failedPrompt] {
		t.Fatalf("Answer(wrong) = %+v, %v", res, err)
	}
	words, err := s.FailedWords(ctx, pairDeUk)
	if err != nil || len(words) != 1 || words[0].Target != failedPrompt || words[0].DueIn != 3 {
		t.Fatalf("FailedWords() = %+v, %v; want %q due in 3", words, err, failedPrompt)
	}

	// Three correct answers, then the failed word returns.
	for range 3 {
		c := next()
		if c.Prompt == failedPrompt {
			t.Fatalf("failed word %q came back too early", failedPrompt)
		}
		if res, err := svc.Answer(ctx, c.ID, option(c, true).ID); err != nil || !res.Correct {
			t.Fatalf("Answer(correct) = %+v, %v", res, err)
		}
	}
	card = next()
	if card.Prompt != failedPrompt || !card.IsRepeat {
		t.Fatalf("got %q (repeat %v), want %q as repeat", card.Prompt, card.IsRepeat, failedPrompt)
	}
	if _, err := svc.Answer(ctx, card.ID, option(card, true).ID); err != nil {
		t.Fatal(err)
	}
	if words, _ := s.FailedWords(ctx, pairDeUk); len(words) != 0 {
		t.Fatalf("FailedWords() = %+v, want empty after correct repeat", words)
	}

	// Esc does not count.
	card = next()
	if err := svc.Dismiss(ctx, card.ID, false); err != nil {
		t.Fatal(err)
	}

	sum, err := s.Summary(ctx, pairDeUk)
	if err != nil {
		t.Fatal(err)
	}
	want := Summary{Decks: 1, Concepts: len(deck.Entries), Ready: len(deck.Entries), Answered: 5, Correct: 4, Wrong: 1}
	if sum != want {
		t.Fatalf("Summary() = %+v, want %+v", sum, want)
	}

	var distinct int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT concept_id) FROM answer_log`).Scan(&distinct); err != nil {
		t.Fatal(err)
	}
	if n, err := s.NewIntroducedSince(ctx, pairDeUk, quiz.ModeTranslate, testNow.Add(-24*time.Hour)); err != nil || n != distinct {
		t.Fatalf("NewIntroducedSince() = %d, %v; want %d distinct concepts", n, err, distinct)
	}

	// Smoke test: many cards in a row keep their invariants.
	for i := range 200 {
		c := next()
		texts := map[string]bool{}
		for _, o := range c.Options {
			texts[o.Text] = true
		}
		if len(c.Options) != 4 || len(texts) != 4 || !texts[answer[c.Prompt]] {
			t.Fatalf("card %d: bad options %+v for %q", i, c.Options, c.Prompt)
		}
		if _, err := svc.Answer(ctx, c.ID, option(c, i%4 != 0).ID); err != nil {
			t.Fatalf("card %d: %v", i, err)
		}
	}
}

func TestWords(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	importString(t, s, "mini", "de,uk,en,pos\nder Hund,собака,dog,noun\ndie Katze,кішка,cat,noun\nrennen,бігти,,verb\n")

	got, err := s.Words(ctx, quiz.Pair{Target: "de", Source: "en"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if got[i].ID == 0 {
			t.Fatalf("Words()[%d] has no ID", i)
		}
		got[i].ID = 0
	}
	want := []Word{{Target: "der Hund", Source: "dog", POS: "noun"}, {Target: "die Katze", Source: "cat", POS: "noun"}}
	if !slices.Equal(got, want) {
		t.Fatalf("Words(de→en) = %+v, want %+v", got, want)
	}
	if got, _ := s.Words(ctx, quiz.Pair{Target: "de", Source: "uk"}); len(got) != 3 {
		t.Fatalf("Words(de→uk) = %d words, want 3", len(got))
	}
}

func TestPrepositionCategories(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	if got, err := s.PrepositionCategories(ctx); err != nil || len(got) != 0 {
		t.Fatalf("PrepositionCategories() on empty db = %v, %v, want none", got, err)
	}
	importString(t, s, "mini", "de,uk,pos,tags,category\n"+
		"warten auf (+Akk.),чекати на,verb,praeposition,\n"+
		"denken an (+Akk.),думати про,verb,x|praeposition,Denken\n"+
		"rennen,бігти,verb,,\n"+
		"der Hund,собака,noun,praepositionen,\n"+
		"hoffen auf (+Akk.),сподіватися на,verb,Praeposition,Hoffen\n") // the quiz matches tags case-sensitively
	got, err := s.PrepositionCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Denken", "verb"}; !slices.Equal(got, want) {
		t.Fatalf("PrepositionCategories() = %v, want %v", got, want)
	}
}

func TestCategoryImportAndListing(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	importString(t, s, "mini",
		"de,uk,pos,category\nder Hund,собака,noun,Tiere\nrennen,бігти,verb,\nliegen,лежати,verb,\n")

	cats, err := s.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cats, []string{"Tiere", "verb"}) {
		t.Fatalf("Categories() = %v, want [Tiere verb] (with pos fallback)", cats)
	}
	cands, err := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	if got := candidateByPrompt(t, cands, "der Hund").Category; got != "Tiere" {
		t.Fatalf("dog category = %q, want Tiere", got)
	}
	if got := candidateByPrompt(t, cands, "rennen").Category; got != "verb" {
		t.Fatalf("rennen category = %q, want pos fallback verb", got)
	}

	// An import with a category column updates it; without one it stays.
	importString(t, s, "mini", "de,uk,category\nder Hund,собака,Haustiere\n")
	importString(t, s, "mini", "de,uk\nder Hund,собака\n")
	cands, err = s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	if got := candidateByPrompt(t, cands, "der Hund").Category; got != "Haustiere" {
		t.Fatalf("dog category after reimport = %q, want Haustiere", got)
	}
}

func TestCandidatesCarryTags(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	importString(t, s, "mini", "de,uk,tags\nwarten auf (+Akk.),чекати на,praeposition|alltag\nder Hund,собака,\n")
	cands, err := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	if got := candidateByPrompt(t, cands, "warten auf (+Akk.)").Tags; !slices.Equal(got, []string{quiz.TagPreposition, "alltag"}) {
		t.Errorf("verb tags = %q, want [praeposition alltag]", got)
	}
	if got := candidateByPrompt(t, cands, "der Hund").Tags; got != nil {
		t.Errorf("dog tags = %q, want none", got)
	}
}

func TestCEFRLevelImport(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	importString(t, s, "mini", "de,uk,cefr_level\nder Hund,собака,A1\nrennen,бігти,\n")
	cands, err := s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	if got := candidateByPrompt(t, cands, "der Hund").CEFRLevel; got != "A1" {
		t.Fatalf("dog cefr = %q, want A1", got)
	}
	if got := candidateByPrompt(t, cands, "rennen").CEFRLevel; got != "" {
		t.Fatalf("rennen cefr = %q, want empty", got)
	}

	// An import with a cefr_level column updates it; without one it stays.
	importString(t, s, "mini", "de,uk,cefr_level\nder Hund,собака,B2\n")
	importString(t, s, "mini", "de,uk\nder Hund,собака\n")
	cands, err = s.Candidates(ctx, pairDeUk, quiz.ModeTranslate)
	if err != nil {
		t.Fatal(err)
	}
	if got := candidateByPrompt(t, cands, "der Hund").CEFRLevel; got != "B2" {
		t.Fatalf("dog cefr after reimport = %q, want B2", got)
	}
}

func TestCalendarEventsReplaceAndLoad(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	events := []CalendarEvent{
		{Start: testNow, End: testNow.Add(time.Hour)},
		{Start: testNow.Add(2 * time.Hour), End: testNow.Add(3 * time.Hour)},
	}
	if err := s.ReplaceCalendarEvents(ctx, events); err != nil {
		t.Fatal(err)
	}
	got, err := s.CalendarEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got[0].Start.Equal(events[0].Start) || !got[1].End.Equal(events[1].End) {
		t.Fatalf("CalendarEvents() = %+v, want %+v", got, events)
	}

	if err := s.ReplaceCalendarEvents(ctx, []CalendarEvent{{Start: testNow, End: testNow}}); err == nil {
		t.Fatal("zero-length calendar event accepted")
	}
	if got, _ := s.CalendarEvents(ctx); len(got) != 2 {
		t.Fatalf("invalid replace changed events to %+v", got)
	}
	if err := s.ReplaceCalendarEvents(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.CalendarEvents(ctx); len(got) != 0 {
		t.Fatalf("events after clear = %+v, want none", got)
	}
}
