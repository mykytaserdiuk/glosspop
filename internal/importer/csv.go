// Package importer parses word lists (CSV/TSV) into decks. It does not
// touch the database; internal/store persists the result.
//
// Format: UTF-8, delimiter "," ";" or tab (detected from the header). The
// header holds ISO 639-1 language codes plus the optional columns image,
// pos, tags, category, cefr_level, note_<lang>, example_<lang> and
// example_level.
// Synonyms and multiple tags are separated by "|"; the first word is the
// primary one. Lines starting with "#" are comments.
//
//	de,uk,en,image,pos,tags,category,cefr_level
//	der Hund,собака|пес,dog,images/dog.png,noun,tiere,Tiere,A1
//
// Example sentences: the first example_<lang> column holds the sentences,
// further ones their translations, all separated by "|" in the same order;
// example_level gives each sentence a level (empty: the entry's cefr_level).
//
//	de,uk,cefr_level,example_de,example_uk
//	der Hund,собака,A1,Der Hund schläft.|Wo ist der Hund?,Собака спить.|Де собака?
//
// A note_<lang> column holds a short gloss of the main word in that language
// (`про розвиток, ресурси`), shown on the card to tell apart a translation
// that is unclear on its own.
package importer

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"glosspop/internal/settings"
)

// Special (non-language) columns.
const (
	ColImage    = "image"
	ColPOS      = "pos"
	ColTags     = "tags"
	ColCategory = "category"
	ColCEFR     = "cefr_level"
	// ColExamplePrefix starts an example sentence column: example_de, example_uk, …
	ColExamplePrefix = "example_"
	ColExampleLevel  = "example_level"
	// ColNotePrefix starts a gloss column: note_uk, note_en, …
	ColNotePrefix = "note_"
)

// MaxNoteRunes limits a gloss, shared with the settings window.
const MaxNoteRunes = 120

// Limits for example sentences, shared with the settings window.
const (
	// MaxExamples is how many sentences a concept may have per language.
	MaxExamples = 10
	// MaxExampleRunes limits one sentence or translation.
	MaxExampleRunes = 300
)

// ExampleSource marks sentences that came from an import; importing again
// replaces them and keeps the user's own.
const ExampleSource = "import"

// Deck is a parsed word list.
type Deck struct {
	Name        string
	Languages   []string // language columns in header order
	HasImage    bool     // the file has an image column
	HasPOS      bool     // the file has a pos column
	HasTags     bool     // the file has a tags column
	HasCategory bool     // the file has a category column
	HasCEFR     bool     // the file has a cefr_level column
	// ExampleLangs are the example_<lang> columns in header order: the
	// first is the sentence language, the others translations. Empty: the
	// file has no example sentences, and importing it keeps the stored ones.
	ExampleLangs    []string
	HasExampleLevel bool // the file has an example_level column
	// NoteLangs are the note_<lang> columns: importing sets (or, when
	// empty, removes) the gloss of the main word in those languages.
	NoteLangs []string
	Entries   []Entry
}

// Example is one example sentence of an entry.
type Example struct {
	Lang         string            // ExampleLangs[0]
	Text         string            // the sentence
	CEFRLevel    string            // A1…C2 or empty
	Translations map[string]string // lang → translation; only non-empty ones
}

// Entry is one row: one concept with its words.
type Entry struct {
	Line      int
	Key       string              // "<lang>:<primary word>" of the first language column
	Terms     map[string][]string // lang → words, primary first
	ImagePath string
	POS       string
	Tags      []string
	Category  string
	CEFRLevel string
	Examples  []Example
	Notes     map[string]string // lang → gloss of the main word; only NoteLangs, may be ""
}

// ParseFile parses a file; the deck name is the file name without extension.
func ParseFile(path string) (Deck, error) {
	f, err := os.Open(path)
	if err != nil {
		return Deck{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	d, err := Parse(f, name)
	if err != nil {
		return Deck{}, fmt.Errorf("%s: %w", path, err)
	}
	return d, nil
}

// checkUTF8 rejects text in another encoding (Excel often saves Windows-1252
// or MacRoman): read as UTF-8 its umlauts would become U+FFFD and end up in
// the words and import keys.
func checkUTF8(data []byte) error {
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size <= 1 {
			line := 1 + bytes.Count(data[:i], []byte("\n"))
			return fmt.Errorf("line %d: the file is not UTF-8 encoded; save it as \"CSV UTF-8\"", line)
		}
		i += size
	}
	return nil
}

// Parse reads a word list from r.
func Parse(r io.Reader, name string) (Deck, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Deck{}, errors.New("deck name is empty")
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return Deck{}, fmt.Errorf("read: %w", err)
	}
	data = bytes.TrimPrefix(data, []byte("\uFEFF")) // UTF-8 BOM written by Excel
	if err := checkUTF8(data); err != nil {
		return Deck{}, err
	}

	cr := csv.NewReader(bytes.NewReader(data))
	cr.Comma = detectDelimiter(data)
	cr.Comment = '#'
	cr.TrimLeadingSpace = true

	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return Deck{}, errors.New("file is empty")
	}
	if err != nil {
		return Deck{}, fmt.Errorf("header: %w", err)
	}
	d := Deck{Name: name}
	cols, err := parseHeader(header, &d)
	if err != nil {
		return Deck{}, err
	}

	firstLang := d.Languages[0]
	keys := map[string]int{} // key → line
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Deck{}, err // csv errors already carry the line number
		}
		line, _ := cr.FieldPos(0)
		e, ok, err := parseRow(rec, cols, line)
		if err != nil {
			return Deck{}, err
		}
		if !ok {
			continue // row without any word
		}
		primary := e.Terms[firstLang]
		if len(primary) == 0 {
			return Deck{}, fmt.Errorf("line %d: column %q is empty, but it identifies the entry", line, firstLang)
		}
		e.Key = firstLang + ":" + primary[0]
		if prev, dup := keys[e.Key]; dup {
			return Deck{}, fmt.Errorf("line %d: %q appears again (first on line %d); make the words distinct, e.g. \"die Bank (Sitz)\"", line, primary[0], prev)
		}
		keys[e.Key] = line
		d.Entries = append(d.Entries, e)
	}
	if len(d.Entries) == 0 {
		return Deck{}, errors.New("file contains no entries")
	}
	return d, nil
}

func detectDelimiter(data []byte) rune {
	first, _, _ := bytes.Cut(data, []byte("\n"))
	best, bestN := ',', bytes.Count(first, []byte(","))
	for _, c := range []rune{';', '\t'} {
		if n := bytes.Count(first, []byte(string(c))); n > bestN {
			best, bestN = c, n
		}
	}
	return best
}

// column describes what a CSV column holds: a language code, a special
// name or the sentences of a language (exampleLang).
type column struct {
	lang        string
	special     string
	exampleLang string
	noteLang    string
}

func parseHeader(header []string, d *Deck) ([]column, error) {
	cols := make([]column, len(header))
	seen := map[string]bool{}
	for i, h := range header {
		h = strings.ToLower(strings.TrimSpace(h))
		if seen[h] {
			return nil, fmt.Errorf("header: column %q appears twice", h)
		}
		seen[h] = true
		switch {
		case h == ColImage:
			d.HasImage = true
			cols[i] = column{special: h}
		case h == ColPOS:
			d.HasPOS = true
			cols[i] = column{special: h}
		case h == ColTags:
			d.HasTags = true
			cols[i] = column{special: h}
		case h == ColCategory:
			d.HasCategory = true
			cols[i] = column{special: h}
		case h == ColCEFR:
			d.HasCEFR = true
			cols[i] = column{special: h}
		case h == ColExampleLevel:
			d.HasExampleLevel = true
			cols[i] = column{special: h}
		case strings.HasPrefix(h, ColExamplePrefix) && settings.ValidLangCode(strings.TrimPrefix(h, ColExamplePrefix)):
			lang := strings.TrimPrefix(h, ColExamplePrefix)
			d.ExampleLangs = append(d.ExampleLangs, lang)
			cols[i] = column{exampleLang: lang}
		case strings.HasPrefix(h, ColNotePrefix) && settings.ValidLangCode(strings.TrimPrefix(h, ColNotePrefix)):
			lang := strings.TrimPrefix(h, ColNotePrefix)
			d.NoteLangs = append(d.NoteLangs, lang)
			cols[i] = column{noteLang: lang}
		case settings.ValidLangCode(h):
			d.Languages = append(d.Languages, h)
			cols[i] = column{lang: h}
		default:
			return nil, fmt.Errorf("header: unknown column %q (expected ISO 639-1 codes such as de, uk, en, or image, pos, tags, category, cefr_level, note_uk, example_de, example_level)", h)
		}
	}
	if len(d.Languages) == 0 {
		return nil, errors.New("header: at least one language column (e.g. de) is required")
	}
	if d.HasExampleLevel && len(d.ExampleLangs) == 0 {
		return nil, errors.New("header: example_level needs an example column such as example_de")
	}
	for _, l := range d.NoteLangs {
		if !slices.Contains(d.Languages, l) {
			return nil, fmt.Errorf("header: note_%s needs the language column %s", l, l)
		}
	}
	return cols, nil
}

func parseRow(rec []string, cols []column, line int) (Entry, bool, error) {
	e := Entry{Line: line, Terms: map[string][]string{}}
	sentences := map[string][]string{} // example lang → cell parts
	var levels []string
	var exampleLangs []string
	for i, raw := range rec {
		val := strings.TrimSpace(raw)
		switch c := cols[i]; {
		case c.noteLang != "":
			if utf8.RuneCountInString(val) > MaxNoteRunes {
				return Entry{}, false, fmt.Errorf("line %d: note_%s is longer than %d characters", line, c.noteLang, MaxNoteRunes)
			}
			if e.Notes == nil {
				e.Notes = map[string]string{}
			}
			e.Notes[c.noteLang] = val
		case c.exampleLang != "":
			exampleLangs = append(exampleLangs, c.exampleLang)
			if val != "" {
				sentences[c.exampleLang] = splitSentences(val)
			}
		case c.special == ColExampleLevel:
			if val != "" {
				levels = splitSentences(val)
			}
		case c.lang != "":
			if words := splitList(val); len(words) > 0 {
				e.Terms[c.lang] = words
			}
		case c.special == ColImage:
			if val != "" && !filepath.IsLocal(val) {
				return Entry{}, false, fmt.Errorf("line %d: image path %q must be relative and stay inside the image folder", line, val)
			}
			e.ImagePath = filepath.ToSlash(val)
		case c.special == ColPOS:
			e.POS = settings.CanonicalPOS(val)
		case c.special == ColTags:
			e.Tags = splitList(val)
		case c.special == ColCategory:
			e.Category = val
		case c.special == ColCEFR:
			level := strings.ToUpper(val)
			if level != "" && !settings.ValidCEFRLevel(level) {
				return Entry{}, false, fmt.Errorf("line %d: cefr_level %q must be one of A1, A2, B1, B2, C1, C2", line, val)
			}
			e.CEFRLevel = level
		}
	}
	if len(exampleLangs) > 0 {
		exs, err := parseExamples(exampleLangs, sentences, levels, e.CEFRLevel)
		if err != nil {
			return Entry{}, false, fmt.Errorf("line %d: %w", line, err)
		}
		e.Examples = exs
	}
	return e, len(e.Terms) > 0, nil
}

// parseExamples pairs the sentences of langs[0] with their translations
// and levels, which are matched by position.
func parseExamples(langs []string, sentences map[string][]string, levels []string, wordLevel string) ([]Example, error) {
	main := sentences[langs[0]]
	if len(main) == 0 {
		for _, l := range langs[1:] {
			if len(sentences[l]) > 0 {
				return nil, fmt.Errorf("example_%s has translations, but example_%s has no sentence", l, langs[0])
			}
		}
		if len(levels) > 0 {
			return nil, fmt.Errorf("example_level is set, but example_%s has no sentence", langs[0])
		}
		return nil, nil
	}
	if len(main) > MaxExamples {
		return nil, fmt.Errorf("example_%s: %d sentences, at most %d", langs[0], len(main), MaxExamples)
	}
	if len(levels) > 0 && len(levels) != len(main) {
		return nil, fmt.Errorf("example_level has %d entries for %d sentences", len(levels), len(main))
	}
	for _, l := range langs[1:] {
		if n := len(sentences[l]); n > 0 && n != len(main) {
			return nil, fmt.Errorf("example_%s has %d translations for %d sentences (separate them with |)", l, n, len(main))
		}
	}
	out := make([]Example, len(main))
	for i, text := range main {
		if text == "" {
			return nil, fmt.Errorf("example_%s: sentence %d is empty", langs[0], i+1)
		}
		ex := Example{Lang: langs[0], Text: text, CEFRLevel: wordLevel, Translations: map[string]string{}}
		if len(levels) > 0 && levels[i] != "" {
			ex.CEFRLevel = strings.ToUpper(levels[i])
			if !settings.ValidCEFRLevel(ex.CEFRLevel) {
				return nil, fmt.Errorf("example_level %q must be one of A1, A2, B1, B2, C1, C2", levels[i])
			}
		}
		for _, l := range langs[1:] {
			if tr := sentences[l]; len(tr) > 0 && tr[i] != "" {
				ex.Translations[l] = tr[i]
			}
		}
		for _, t := range append([]string{ex.Text}, mapValues(ex.Translations)...) {
			if utf8.RuneCountInString(t) > MaxExampleRunes {
				return nil, fmt.Errorf("example %d: longer than %d characters", i+1, MaxExampleRunes)
			}
		}
		out[i] = ex
	}
	return out, nil
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// splitSentences splits "a | b" into ["a", "b"] with whitespace collapsed;
// unlike splitList it keeps empty parts and duplicates, since sentences,
// translations and levels are matched by position.
func splitSentences(v string) []string {
	parts := strings.Split(v, "|")
	for i, p := range parts {
		parts[i] = strings.Join(strings.Fields(p), " ")
	}
	return parts
}

// splitList splits "a|b|a" into ["a", "b"]: trimmed, without empties and duplicates.
func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, "|") {
		p = strings.TrimSpace(p)
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}
