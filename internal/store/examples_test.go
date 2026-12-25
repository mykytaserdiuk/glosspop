package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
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
