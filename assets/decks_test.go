package assets

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"glosspop/internal/importer"
)

func loadDecks(t *testing.T) map[string]importer.Deck {
	t.Helper()
	files, err := fs.Glob(Decks, "decks/*.csv")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]importer.Deck{}
	for _, file := range files {
		f, err := Decks.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		d, err := importer.Parse(f, strings.TrimSuffix(path.Base(file), ".csv"))
		f.Close()
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		out[d.Name] = d
	}
	return out
}

func TestStarterDecksParse(t *testing.T) {
	decks := loadDecks(t)
	for _, name := range []string{"basics", "prepositions", "advanced"} {
		d, ok := decks[name]
		if !ok {
			t.Fatalf("starter deck %q missing", name)
		}
		if !slices.Equal(d.Languages, []string{"de", "uk", "en"}) {
			t.Errorf("%s: languages %v, want [de uk en]", name, d.Languages)
		}
	}
}

// Two concepts of one deck with the same main translation would make a
// card with two right-looking answers.
func TestStarterDecksHaveDistinctTranslations(t *testing.T) {
	for name, d := range loadDecks(t) {
		for _, lang := range d.Languages {
			seen := map[string]int{}
			for _, e := range d.Entries {
				w := strings.ToLower(e.Terms[lang][0])
				if prev, dup := seen[w]; dup {
					t.Errorf("%s: %s %q on lines %d and %d", name, lang, w, prev, e.Line)
				}
				seen[w] = e.Line
			}
		}
	}
}

var verbWithCase = regexp.MustCompile(`^(sich )?\S+ \S+ \(\+(Akk|Dat|Gen)\.\)$`)

func TestPrepositionsDeck(t *testing.T) {
	d := loadDecks(t)["prepositions"]
	if len(d.Entries) < 80 {
		t.Errorf("prepositions has %d verbs, want at least 80", len(d.Entries))
	}
	for _, e := range d.Entries {
		de := e.Terms["de"][0]
		if !verbWithCase.MatchString(de) {
			t.Errorf("line %d: %q is not \"[sich] verb preposition (+Case.)\"", e.Line, de)
		}
		if !slices.Contains(e.Tags, "praeposition") || e.POS != "verb" || e.CEFRLevel == "" {
			t.Errorf("line %d: %q needs pos verb, tag praeposition and a level (got %q %v %q)",
				e.Line, de, e.POS, e.Tags, e.CEFRLevel)
		}
	}
}

func TestAdvancedDeck(t *testing.T) {
	d := loadDecks(t)["advanced"]
	if len(d.Entries) < 100 {
		t.Errorf("advanced has %d words, want at least 100", len(d.Entries))
	}
	for _, e := range d.Entries {
		if !slices.Contains([]string{"B2", "C1", "C2"}, e.CEFRLevel) {
			t.Errorf("line %d: %q has level %q, want B2 or above", e.Line, e.Terms["de"][0], e.CEFRLevel)
		}
	}
}

// A concept without a level passes every level filter, so a starter word
// without one would show up even when only C1 is chosen.
func TestStarterDecksHaveLevels(t *testing.T) {
	for name, d := range loadDecks(t) {
		if !d.HasCEFR {
			t.Errorf("%s: no cefr_level column", name)
			continue
		}
		for _, e := range d.Entries {
			if e.CEFRLevel == "" {
				t.Errorf("%s: line %d has no level", name, e.Line)
			}
		}
	}
}

// Starter decks use the short parts of speech of the settings window, so
// one kind of word does not show up as two categories ("adj", "adjective").
func TestStarterDecksUseShortPOS(t *testing.T) {
	allowed := []string{"", "noun", "verb", "adj", "adv", "phrase"}
	for name, d := range loadDecks(t) {
		for _, e := range d.Entries {
			if !slices.Contains(allowed, e.POS) {
				t.Errorf("%s: line %d has part of speech %q", name, e.Line, e.POS)
			}
		}
	}
}

// Every starter word has one example sentence of its own level with a
// Ukrainian and an English translation (idea.md §4 "Card back").
func TestStarterDecksHaveExamples(t *testing.T) {
	for name, d := range loadDecks(t) {
		if !slices.Equal(d.ExampleLangs, []string{"de", "uk", "en"}) {
			t.Errorf("%s: example columns %v, want [de uk en]", name, d.ExampleLangs)
			continue
		}
		for _, e := range d.Entries {
			if len(e.Examples) != 1 {
				t.Errorf("%s: line %d has %d sentences, want 1", name, e.Line, len(e.Examples))
				continue
			}
			ex := e.Examples[0]
			if ex.Translations["uk"] == "" || ex.Translations["en"] == "" || ex.CEFRLevel != e.CEFRLevel {
				t.Errorf("%s: line %d sentence %+v lacks a translation or the word's level", name, e.Line, ex)
			}
		}
	}
}

// A starter word tagged "schwer" explains itself with a gloss in Ukrainian
// (idea.md §4 "Hard words").
func TestHardStarterWordsExplain(t *testing.T) {
	n := 0
	for name, d := range loadDecks(t) {
		for _, e := range d.Entries {
			if !slices.Contains(e.Tags, "schwer") {
				continue
			}
			n++
			if e.Notes["uk"] == "" {
				t.Errorf("%s: line %d (%s) is tagged schwer but has no note_uk", name, e.Line, e.Terms["de"][0])
			}
		}
	}
	if n < 10 {
		t.Errorf("%d starter words tagged schwer, want at least 10", n)
	}
}
