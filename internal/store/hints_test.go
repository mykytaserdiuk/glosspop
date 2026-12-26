package store

import (
	"context"
	"strings"
	"testing"
	"time"

	"glosspop/internal/importer"
	"glosspop/internal/quiz"
)

func TestHintData(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	d, err := importer.Parse(strings.NewReader(
		"de,uk,en,note_uk,example_de,example_uk\n"+
			"nachhaltig,сталий|екологічний,sustainable,про розвиток,Wir kaufen nachhaltige Produkte aus der Region.|Das ist nachhaltig.,Ми купуємо.|Це стало.\n"+
			"streng,суворий,,,,\n"), "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportDeck(ctx, d, now); err != nil {
		t.Fatal(err)
	}
	ids := conceptIDs(t, s)
	pair := quiz.Pair{Target: "de", Source: "uk"}

	got, err := s.HintData(ctx, ids, pair, "en")
	if err != nil {
		t.Fatal(err)
	}
	want := quiz.HintData{Context: "Das ist nachhaltig.", Bridge: "sustainable", Note: "про розвиток"}
	if got[ids[0]] != want {
		t.Fatalf("HintData(nachhaltig) = %+v, want %+v (shortest sentence)", got[ids[0]], want)
	}
	if _, ok := got[ids[1]]; ok {
		t.Fatalf("HintData(streng) = %+v, want left out", got[ids[1]])
	}
	if got, err := s.HintData(ctx, ids[:1], pair, ""); err != nil || got[ids[0]].Bridge != "" {
		t.Fatalf("HintData without hint language = %+v, %v", got, err)
	}
	if got, err := s.HintData(ctx, nil, pair, "en"); err != nil || len(got) != 0 {
		t.Fatalf("HintData(no ids) = %+v, %v", got, err)
	}
}

func TestNotesSurviveEdits(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	id, err := s.CreateConcept(ctx, "Meine Wörter", "de", ConceptInput{
		Terms: map[string][]string{"de": {"nachhaltig"}, "uk": {"сталий"}},
		Notes: map[string]string{"uk": " про розвиток "},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Concept(ctx, id); c.Notes["uk"] != "про розвиток" {
		t.Fatalf("Notes after create = %v", c.Notes)
	}
	// Editing the words without notes keeps the gloss on the (new) main word.
	if err := s.UpdateConcept(ctx, id, ConceptInput{Terms: map[string][]string{"uk": {"екологічний", "сталий"}}}); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Concept(ctx, id); c.Notes["uk"] != "про розвиток" || c.Terms["uk"][0] != "екологічний" {
		t.Fatalf("after word edit: terms %v notes %v", c.Terms, c.Notes)
	}
	// An empty note removes it.
	if err := s.UpdateConcept(ctx, id, ConceptInput{Terms: map[string][]string{"uk": {"сталий"}}, Notes: map[string]string{"uk": ""}}); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Concept(ctx, id); len(c.Notes) != 0 {
		t.Fatalf("after removing: notes %v", c.Notes)
	}
}

func TestImportNotes(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	imp := func(csv string) {
		t.Helper()
		d, err := importer.Parse(strings.NewReader(csv), "x")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.ImportDeck(ctx, d, now); err != nil {
			t.Fatal(err)
		}
	}
	imp("de,uk,note_uk\nnachhaltig,сталий,про розвиток\n")
	id := conceptIDs(t, s)[0]
	// A file without note columns keeps the gloss.
	imp("de,uk\nnachhaltig,сталий|екологічний\n")
	if c, _ := s.Concept(ctx, id); c.Notes["uk"] != "про розвиток" {
		t.Fatalf("import without notes: %v", c.Notes)
	}
	// An empty note cell removes it.
	imp("de,uk,note_uk\nnachhaltig,сталий,\n")
	if c, _ := s.Concept(ctx, id); len(c.Notes) != 0 {
		t.Fatalf("import with empty note: %v", c.Notes)
	}
}

func TestUnclearMark(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	parse := func(csv string) importer.Deck {
		d, err := importer.Parse(strings.NewReader(csv), "x")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if _, err := s.ImportDeck(ctx, parse("de,uk,tags\nnachhaltig,сталий,schwer\n"), now); err != nil {
		t.Fatal(err)
	}
	id := conceptIDs(t, s)[0]
	if err := s.SetUnclear(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	pair := quiz.Pair{Target: "de", Source: "uk"}
	cands, err := s.Candidates(ctx, pair, quiz.ModeTranslate)
	if err != nil || len(cands) != 1 || strings.Join(cands[0].Tags, "|") != "schwer|unklar" {
		t.Fatalf("tags after marking = %v, %v", cands, err)
	}
	if c, _ := s.Concept(ctx, id); !c.Unclear {
		t.Fatal("Concept().Unclear = false after marking")
	}
	if ws, _ := s.Words(ctx, pair); len(ws) != 1 || !ws[0].Unclear {
		t.Fatalf("Words() = %+v, want unclear", ws)
	}

	// A new import of the tags column keeps the user's mark.
	if _, err := s.ImportDeck(ctx, parse("de,uk,tags\nnachhaltig,сталий,\n"), now); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Concept(ctx, id); !c.Unclear {
		t.Fatal("import removed the unclear mark")
	}

	if err := s.SetUnclear(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.Concept(ctx, id); c.Unclear {
		t.Fatal("Concept().Unclear = true after removing the mark")
	}
	if err := s.SetUnclear(ctx, 999, true); err == nil {
		t.Fatal("SetUnclear(unknown) succeeded")
	}
}

func conceptIDs(t *testing.T, s *Store) []int64 {
	t.Helper()
	rows, err := s.db.Query(`SELECT id FROM concepts ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}
