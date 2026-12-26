package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"glosspop/internal/importer"
)

func TestConceptExamples(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	exs := []Example{
		{Text: "Ich warte vorne.", Source: "verben.de", Translations: map[string]string{"en": "I'm waiting out front.", "uk": "Я чекаю попереду."}},
		{Text: "Wir warten auf den Bus.", CEFRLevel: "A2", Translations: map[string]string{"de": "ignored: same language", "uk": ""}},
	}
	id, err := s.CreateConcept(ctx, "Meine Wörter", "de", ConceptInput{
		Terms:       map[string][]string{"de": {"warten"}, "uk": {"чекати"}},
		ExampleLang: "de", Examples: exs,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	want := []Example{
		{Lang: "de", Text: "Ich warte vorne.", Source: "verben.de", Translations: map[string]string{"en": "I'm waiting out front.", "uk": "Я чекаю попереду."}},
		{Lang: "de", Text: "Wir warten auf den Bus.", CEFRLevel: "A2", Translations: map[string]string{}},
	}
	c, err := s.Concept(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Examples, want) {
		t.Fatalf("Concept().Examples = %#v\nwant %#v", c.Examples, want)
	}
	if got, err := s.Examples(ctx, id, "de"); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Examples(de) = %#v, %v", got, err)
	}
	if got, err := s.Examples(ctx, id, "uk"); err != nil || len(got) != 0 {
		t.Fatalf("Examples(uk) = %#v, %v; want none", got, err)
	}

	// Sentences in another language are kept when one language is replaced.
	err = s.UpdateConcept(ctx, id, ConceptInput{
		Terms: map[string][]string{"uk": {"чекати"}}, ExampleLang: "uk",
		Examples: []Example{{Text: "Я чекаю.", Translations: map[string]string{"de": "Ich warte."}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// An update without ExampleLang keeps all sentences.
	if err := s.UpdateConcept(ctx, id, ConceptInput{Terms: map[string][]string{"uk": {"чекати", "очікувати"}}}); err != nil {
		t.Fatal(err)
	}
	if c, _ = s.Concept(ctx, id); len(c.Examples) != 3 || c.Examples[2].Lang != "uk" || c.Examples[2].Translations["de"] != "Ich warte." {
		t.Fatalf("after updates: %#v", c.Examples)
	}
	// An empty list removes the sentences of that language.
	if err := s.UpdateConcept(ctx, id, ConceptInput{Terms: map[string][]string{}, ExampleLang: "de"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Examples(ctx, id, "de"); len(got) != 0 {
		t.Fatalf("de examples after removing: %#v", got)
	}

	// Deleting the concept deletes its sentences and their translations.
	if err := s.DeleteConcept(ctx, id); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM examples) + (SELECT COUNT(*) FROM example_translations)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows left after delete: %d, %v", n, err)
	}
	if err := s.UpdateConcept(ctx, id, ConceptInput{ExampleLang: "de"}); !errors.Is(err, ErrConceptNotFound) {
		t.Fatalf("update of a deleted concept: %v", err)
	}
}

func TestExamplesOrderIsStored(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	texts := []string{"C.", "A.", "B."}
	var exs []Example
	for _, txt := range texts {
		exs = append(exs, Example{Text: txt})
	}
	id, err := s.CreateConcept(ctx, "d", "de", ConceptInput{
		Terms: map[string][]string{"de": {"x"}, "uk": {"y"}}, ExampleLang: "de", Examples: exs,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Examples(ctx, id, "de")
	if err != nil || len(got) != 3 {
		t.Fatalf("Examples = %v, %v", got, err)
	}
	for i, txt := range texts {
		if got[i].Text != txt {
			t.Errorf("example %d = %q, want %q", i, got[i].Text, txt)
		}
	}
}

func TestImportDeckExamples(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	examplesOf := func(key string) []Example {
		t.Helper()
		var id int64
		if err := s.db.QueryRowContext(ctx, `SELECT id FROM concepts WHERE import_key = ?`, key).Scan(&id); err != nil {
			t.Fatalf("find %s: %v", key, err)
		}
		exs, err := s.Examples(ctx, id, "de")
		if err != nil {
			t.Fatal(err)
		}
		return exs
	}
	imported := func(text, level string, tr map[string]string) Example {
		return Example{Lang: "de", Text: text, CEFRLevel: level, Source: "import", Translations: tr}
	}

	importString(t, s, "animals", "de,uk,cefr_level,example_de,example_uk\n"+
		"der Hund,собака,A1,Der Hund schläft.,Собака спить.\n"+
		"die Katze,кішка,A2,,\n")
	want := []Example{imported("Der Hund schläft.", "A1", map[string]string{"uk": "Собака спить."})}
	if got := examplesOf("de:der Hund"); !reflect.DeepEqual(got, want) {
		t.Fatalf("after first import: %#v\nwant %#v", got, want)
	}
	if got := examplesOf("de:die Katze"); len(got) != 0 {
		t.Fatalf("row without sentence: %#v", got)
	}

	// The user adds an own sentence (as the term sheet does: all sentences of
	// the language, the imported one included).
	var dog int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM concepts WHERE import_key = 'de:der Hund'`).Scan(&dog); err != nil {
		t.Fatal(err)
	}
	own := Example{Lang: "de", Text: "Mein Hund heißt Bello.", Translations: map[string]string{}}
	if err := s.UpdateConcept(ctx, dog, ConceptInput{Terms: map[string][]string{}, ExampleLang: "de",
		Examples: append(examplesOf("de:der Hund"), own)}); err != nil {
		t.Fatal(err)
	}

	// Importing again replaces the imported sentence and keeps the own one first.
	importString(t, s, "animals", "de,uk,cefr_level,example_de,example_en\n"+
		"der Hund,собака,A1,Der Hund bellt.,The dog barks.\n"+
		"die Katze,кішка,A2,Die Katze schläft.,The cat sleeps.\n")
	want = []Example{own, imported("Der Hund bellt.", "A1", map[string]string{"en": "The dog barks."})}
	if got := examplesOf("de:der Hund"); !reflect.DeepEqual(got, want) {
		t.Fatalf("after second import: %#v\nwant %#v", got, want)
	}
	if got := examplesOf("de:die Katze"); len(got) != 1 || got[0].Text != "Die Katze schläft." {
		t.Fatalf("new sentence for the cat: %#v", got)
	}

	// A file without example columns keeps every sentence.
	importString(t, s, "animals", "de,uk\nder Hund,собака\n")
	if got := examplesOf("de:der Hund"); !reflect.DeepEqual(got, want) {
		t.Fatalf("after import without example columns: %#v", got)
	}

	// An empty cell removes the imported sentence, never the own one.
	importString(t, s, "animals", "de,uk,example_de\nder Hund,собака,\n")
	if got := examplesOf("de:der Hund"); !reflect.DeepEqual(got, []Example{own}) {
		t.Fatalf("after import with an empty cell: %#v", got)
	}
}

func TestImportDeckExamplesLimit(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	importString(t, s, "x", "de,uk\nder Hund,собака\n")
	var id int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM concepts`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	var own []Example
	for range importer.MaxExamples - 1 {
		own = append(own, Example{Text: "Eigener Satz.", Translations: map[string]string{}})
	}
	if err := s.UpdateConcept(ctx, id, ConceptInput{Terms: map[string][]string{}, ExampleLang: "de", Examples: own}); err != nil {
		t.Fatal(err)
	}
	importString(t, s, "x", "de,example_de\nder Hund,Eins.|Zwei.\n")
	got, err := s.Examples(ctx, id, "de")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != importer.MaxExamples || got[len(got)-1].Text != "Eins." {
		t.Fatalf("got %d sentences, last %q; want %d ending with the first imported one", len(got), got[len(got)-1].Text, importer.MaxExamples)
	}
}
