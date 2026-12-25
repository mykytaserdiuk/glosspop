package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"glosspop/internal/importer"
	"glosspop/internal/quiz"
	"glosspop/internal/store"
)

var seedNow = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

func openSeedStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func deckFS(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys["decks/"+name+".csv"] = &fstest.MapFile{Data: []byte(body)}
	}
	return fsys
}

func seed(t *testing.T, st *store.Store, fsys fstest.MapFS) int {
	t.Helper()
	n, err := SeedStarterDecks(context.Background(), st, fsys, seedNow)
	if err != nil {
		t.Fatalf("SeedStarterDecks() error = %v", err)
	}
	return n
}

// deckSizes maps deck names to their number of concepts.
func deckSizes(t *testing.T, st *store.Store) map[string]int {
	t.Helper()
	ds, err := st.Decks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, d := range ds {
		out[d.Name] = d.Concepts
	}
	return out
}

func importRaw(t *testing.T, st *store.Store, name, csv string) {
	t.Helper()
	d, err := importer.Parse(strings.NewReader(csv), name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ImportDeck(context.Background(), d, seedNow); err != nil {
		t.Fatal(err)
	}
}

const (
	basicsV1 = "de,uk\nder Hund,собака\ndie Katze,кішка\n"
	basicsV2 = "de,uk\nder Hund,собака|пес\ndie Katze,кішка\ndas Pferd,кінь\n"
	advanced = "de,uk,cefr_level\ndie Auswirkung,вплив,B2\n"
)

func TestSeedStarterDecksFreshAndUnchanged(t *testing.T) {
	st := openSeedStore(t)
	fsys := deckFS(map[string]string{"basics": basicsV1, "advanced": advanced})
	if n := seed(t, st, fsys); n != 3 {
		t.Fatalf("first seed = %d, want 3", n)
	}
	if n := seed(t, st, fsys); n != 0 {
		t.Fatalf("second seed = %d, want 0 (nothing changed)", n)
	}
}

func TestSeedStarterDecksUpdatesChangedAndAddsNew(t *testing.T) {
	st := openSeedStore(t)
	seed(t, st, deckFS(map[string]string{"basics": basicsV1}))
	if n := seed(t, st, deckFS(map[string]string{"basics": basicsV2, "advanced": advanced})); n != 2 {
		t.Fatalf("seed after update = %d, want 2 (das Pferd, die Auswirkung)", n)
	}
	if got := deckSizes(t, st); got["basics"] != 3 || got["advanced"] != 1 {
		t.Fatalf("decks = %v, want basics 3, advanced 1", got)
	}
}

func TestSeedStarterDecksKeepsRemovedDecksRemoved(t *testing.T) {
	st := openSeedStore(t)
	ctx := context.Background()
	seed(t, st, deckFS(map[string]string{"basics": basicsV1, "advanced": advanced}))
	ds, err := st.Decks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.Name == "basics" {
			if _, err := st.DeleteDeck(ctx, d.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := seed(t, st, deckFS(map[string]string{"basics": basicsV2, "advanced": advanced})); n != 0 {
		t.Fatalf("seed after removing basics = %d, want 0", n)
	}
	if got := deckSizes(t, st); len(got) != 1 || got["advanced"] != 1 {
		t.Fatalf("decks = %v, want only advanced", got)
	}
}

func TestSeedStarterDecksOwnWordsFirst(t *testing.T) {
	st := openSeedStore(t)
	importRaw(t, st, "mine", "de,uk\ndas Haus,будинок\n")
	if n := seed(t, st, deckFS(map[string]string{"basics": basicsV1})); n != 0 {
		t.Fatalf("seed with own words = %d, want 0", n)
	}
	// A starter deck added later still arrives.
	if n := seed(t, st, deckFS(map[string]string{"basics": basicsV1, "advanced": advanced})); n != 1 {
		t.Fatalf("seed of a new deck = %d, want 1", n)
	}
	if got := deckSizes(t, st); got["basics"] != 0 || got["advanced"] != 1 {
		t.Fatalf("decks = %v, want advanced only (besides mine)", got)
	}
}

// A database seeded before versions were recorded: the legacy decks are
// updated, a removed legacy deck stays removed, and verbs that gained a
// case notation keep their concept (and so their progress).
func TestSeedStarterDecksLegacyDatabase(t *testing.T) {
	st := openSeedStore(t)
	ctx := context.Background()
	importRaw(t, st, "prepositions", "de,uk,tags\nwarten auf,чекати на,praeposition\ndenken an,думати про,praeposition\n")
	if err := st.SetMetaFlag(ctx, store.MetaStarterSeeded); err != nil {
		t.Fatal(err)
	}
	before := conceptIDs(t, st, "warten auf")

	fsys := deckFS(map[string]string{
		"basics":       basicsV1, // legacy, missing: removed by the user
		"prepositions": "de,uk,tags\nwarten auf (+Akk.),чекати на,praeposition\ndenken an (+Akk.),думати про,praeposition\nhoffen auf (+Akk.),сподіватися на,praeposition\n",
		"advanced":     advanced,
	})
	if n := seed(t, st, fsys); n != 2 {
		t.Fatalf("legacy seed = %d, want 2 (hoffen auf, die Auswirkung)", n)
	}
	if got := deckSizes(t, st); got["prepositions"] != 3 || got["basics"] != 0 || got["advanced"] != 1 {
		t.Fatalf("decks = %v, want prepositions 3, advanced 1, no basics", got)
	}
	after := conceptIDs(t, st, "warten auf (+Akk.)")
	if len(before) != 1 || len(after) != 1 || before[0] != after[0] {
		t.Fatalf("warten auf: concept %v before, %v after; want the same concept", before, after)
	}
}

// A database seeded before the prepositions deck existed never got it, even
// though legacy seeding lists it: it arrives once, and stays removed after
// the user removes it.
func TestSeedStarterDecksLegacyDatabaseBeforePrepositions(t *testing.T) {
	ctx := context.Background()
	prepositions := "de,uk,tags\nwarten auf (+Akk.),чекати на,praeposition\n"
	fsys := deckFS(map[string]string{"basics": basicsV1, "prepositions": prepositions})
	tests := []struct {
		name string
		meta string // recorded starter deck versions, "" for none
	}{
		{"versions not recorded yet", ""},
		{"versions recorded with an unknown prepositions version", `{"basics":"","prepositions":""}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := openSeedStore(t)
			d, err := importer.Parse(strings.NewReader(basicsV1), "basics")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.ImportDeck(ctx, d, time.Date(2026, 12, 20, 0, 2, 19, 0, time.UTC)); err != nil {
				t.Fatal(err)
			}
			if err := st.SetMetaFlag(ctx, store.MetaStarterSeeded); err != nil {
				t.Fatal(err)
			}
			if tt.meta != "" {
				if err := st.SetMetaValue(ctx, metaStarterDecks, tt.meta); err != nil {
					t.Fatal(err)
				}
			}
			if n := seed(t, st, fsys); n != 1 {
				t.Fatalf("seed = %d, want 1 (warten auf)", n)
			}
			if n := seed(t, st, fsys); n != 0 {
				t.Fatalf("second seed = %d, want 0", n)
			}
			ds, err := st.Decks(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range ds {
				if d.Name == "prepositions" {
					if _, err := st.DeleteDeck(ctx, d.ID); err != nil {
						t.Fatal(err)
					}
				}
			}
			if n := seed(t, st, fsys); n != 0 {
				t.Fatalf("seed after removing prepositions = %d, want 0", n)
			}
			if got := deckSizes(t, st); len(got) != 1 || got["basics"] != 2 {
				t.Fatalf("decks = %v, want only basics", got)
			}
		})
	}
}

func TestMissedLegacyDeck(t *testing.T) {
	before := time.Date(2026, 12, 20, 0, 2, 19, 0, time.UTC)
	after := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		deck      string
		seededAt  time.Time
		haveDecks bool
		want      bool
	}{
		{"prepositions, seeded before it existed", "prepositions", before, true, true},
		{"prepositions, seeded after it existed", "prepositions", after, true, false},
		{"basics was always seeded", "basics", before, true, false},
		{"no deck left: seeding time unknown", "prepositions", time.Time{}, false, false},
		{"not a legacy deck", "advanced", before, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := missedLegacyDeck(tt.deck, tt.seededAt, tt.haveDecks); got != tt.want {
				t.Errorf("missedLegacyDeck(%q, %v, %v) = %v, want %v", tt.deck, tt.seededAt, tt.haveDecks, got, tt.want)
			}
		})
	}
}

func conceptIDs(t *testing.T, st *store.Store, de string) []int64 {
	t.Helper()
	ws, err := st.Words(context.Background(), quiz.Pair{Target: "de", Source: "uk"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, w := range ws {
		if w.Target == de {
			ids = append(ids, w.ID)
		}
	}
	return ids
}

func TestAnnotationRenames(t *testing.T) {
	d, err := importer.Parse(strings.NewReader(
		"de,uk\nwarten auf (+Akk.),чекати на\nwarten auf (+Dat.),чекати на щось\nhoffen auf (+Akk.),сподіватися на\nder Hund,собака\n"), "x")
	if err != nil {
		t.Fatal(err)
	}
	got := annotationRenames(d)
	want := map[string]string{"de:hoffen auf": "de:hoffen auf (+Akk.)"}
	if len(got) != len(want) || got["de:hoffen auf"] != want["de:hoffen auf"] {
		t.Fatalf("annotationRenames() = %v, want %v (ambiguous warten auf left out)", got, want)
	}
}

// A starter deck that gains example sentences brings them to a database
// seeded before; the user's own sentences stay.
func TestSeedStarterDecksAddsExamples(t *testing.T) {
	ctx := context.Background()
	st := openSeedStore(t)
	seed(t, st, deckFS(map[string]string{"basics": basicsV1}))
	words, err := st.Words(ctx, quiz.Pair{Target: "de", Source: "uk"})
	if err != nil {
		t.Fatal(err)
	}
	var dog int64
	for _, w := range words {
		if w.Target == "der Hund" {
			dog = w.ID
		}
	}
	own := store.Example{Lang: "de", Text: "Unser Hund ist alt.", Translations: map[string]string{}}
	if err := st.UpdateConcept(ctx, dog, store.ConceptInput{Terms: map[string][]string{}, ExampleLang: "de",
		Examples: []store.Example{own}}); err != nil {
		t.Fatal(err)
	}

	seed(t, st, deckFS(map[string]string{"basics": "de,uk,example_de,example_uk\n" +
		"der Hund,собака,Der Hund schläft.,Собака спить.\ndie Katze,кішка,Die Katze spielt.,Кішка грається.\n"}))
	got, err := st.Examples(ctx, dog, "de")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Text != own.Text || got[1].Text != "Der Hund schläft." ||
		got[1].Source != importer.ExampleSource || got[1].Translations["uk"] != "Собака спить." {
		t.Fatalf("examples after the deck update = %+v", got)
	}
}
