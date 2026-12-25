// Package verben looks up German words on www.verben.de (Netzverb
// dictionary): verbs with the prepositions they take (with their case),
// nouns with their article, and adjectives, each with its CEFR level and its
// translations. It is an optional online helper for adding words; it is used
// only when the user turns on the verb_lookup setting and never in the card
// or learning path.
//
// The dictionary content is licensed CC BY-SA 4.0 and must be attributed as
// "Netzverb (www.verben.de)" (see Attribution).
package verben

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Attribution is the source note the CC BY-SA licence asks for.
const Attribution = "Quelle: Netzverb Wörterbuch (www.verben.de), CC BY-SA 4.0"

// DefaultBaseURL is the dictionary's address.
const DefaultBaseURL = "https://www.verben.de"

// ErrNotFound means verben.de has no page for the word.
var ErrNotFound = errors.New("verben: word not found")

// ErrInvalidVerb means the input is not a single German verb.
var ErrInvalidVerb = errors.New("verben: invalid verb")

// ErrInvalidWord means the input is not a single German word.
var ErrInvalidWord = errors.New("verben: invalid word")

// Kind is a part of speech the dictionary has pages for. Its value is the
// part-of-speech code of GlossPop's concepts.
type Kind string

const (
	KindVerb      Kind = "verb"
	KindNoun      Kind = "noun"
	KindAdjective Kind = "adj"
)

// dir is the kind's folder on the site.
func (k Kind) dir() string {
	switch k {
	case KindNoun:
		return "substantive"
	case KindAdjective:
		return "adjektive"
	default:
		return "verben"
	}
}

// Grammatical cases a preposition can govern.
const (
	CaseAccusative = "A"
	CaseDative     = "D"
	CaseGenitive   = "G"
)

// Preposition is one prepositional object of a verb, e.g. auf + accusative.
type Preposition struct {
	Word string `json:"word"` // "auf"
	Case string `json:"case"` // CaseAccusative, CaseDative or CaseGenitive
}

// String gives the dictionary notation, e.g. "auf+A".
func (p Preposition) String() string { return p.Word + "+" + p.Case }

// Entry is what the dictionary knows about one word.
type Entry struct {
	Word         string              `json:"word"`         // as the dictionary writes it: "Haus", "schnell", "freuen"
	POS          Kind                `json:"pos"`          // KindVerb, KindNoun or KindAdjective
	Article      string              `json:"article"`      // nouns: "der", "die" or "das"; empty if unknown
	Verb         string              `json:"verb"`         // verbs: infinitive without "sich", e.g. "freuen"
	Reflexive    bool                `json:"reflexive"`    // the verb is (also) used with "sich"
	CEFRLevel    string              `json:"cefrLevel"`    // A1…C2, empty if unknown
	Prepositions []Preposition       `json:"prepositions"` // verbs only
	Translations map[string][]string `json:"translations"` // ISO 639-1 code → words, most common first
	// Examples are the page's example sentences (from Tatoeba), roughly
	// simplest first, each with the translations the page gives (usually
	// only English). The dictionary gives them no level.
	Examples []Example `json:"examples"`
	URL      string    `json:"url"`
}

// Example is one example sentence of a dictionary page.
type Example struct {
	Text         string            `json:"text"`         // the German sentence
	Translations map[string]string `json:"translations"` // ISO 639-1 code → sentence
}

// Limits for example sentences read from a page.
const (
	maxExamples     = 20
	maxExampleRunes = 300
)

var (
	cefrRe = regexp.MustCompile(`<span class="bZrt"[^>]*>\s*([ABC][12])\s*</span>`)
	// A preposition or reflexive pronoun with its case:
	// <span title="'auf' mit Akkusativ">auf<span class="bKas rInf">+A</span></span>
	prepRe = regexp.MustCompile(`<span title="([^"]*)">([^<]+)<span class="bKas[^"]*">\+([ADG])</span></span>`)
	// The first <dd lang="xx"> per language is the summary list for the whole verb.
	ddRe    = regexp.MustCompile(`(?s)<dd lang="([a-z]{2})">(.*?)</dd>`)
	labelRe = regexp.MustCompile(`(?s)<span class="wLng">.*?</span>`)
	tagRe   = regexp.MustCompile(`<[^>]+>`)
	// A noun's article in the page head: <span title="Genus neutral">das</span>
	articleRe = regexp.MustCompile(`<span title="Genus [^"]*">\s*(der|die|das)\s*</span>`)
	// The example sentences: a list below the heading "Beispielsätze", one
	// <li> per sentence, the translations as a flag image plus text.
	exampleHeadRe = regexp.MustCompile(`<h2[^>]*>\s*Beispielsätze\s*</h2>`)
	liRe          = regexp.MustCompile(`(?s)<li[^>]*>(.*?)</li>`)
	exampleTrRe   = regexp.MustCompile(`(?s)<img[^>]*src="/bedeutungenweb/([a-z]{2})\.svg"[^>]*>(.*?)</span>`)
)

// NormalizeVerb trims and lower-cases the input and splits off a leading
// "sich". It returns ErrInvalidVerb for anything but one word of letters.
func NormalizeVerb(s string) (verb string, reflexive bool, err error) {
	fields := strings.Fields(strings.ToLower(s))
	if len(fields) == 2 && fields[0] == "sich" {
		fields, reflexive = fields[1:], true
	}
	notLetter := func(r rune) bool { return !unicode.IsLetter(r) }
	if len(fields) != 1 || fields[0] == "sich" || len(fields[0]) > 64 || strings.IndexFunc(fields[0], notLetter) >= 0 {
		return "", false, fmt.Errorf("%w: %q", ErrInvalidVerb, s)
	}
	return fields[0], reflexive, nil
}

// Candidate is one dictionary page a typed word may have.
type Candidate struct {
	Kind Kind
	Word string // as it goes into the page URL
}

// articles are the definite articles a typed noun may start with.
var articles = []string{"der", "die", "das"}

// NormalizeWord turns typed input into the pages to try, most likely first.
// It accepts one word, optionally after an article ("das Haus", a noun) or
// "sich" ("sich freuen", a verb). A capitalized word is tried as a noun
// first; a lower-case one as a verb, an adjective and then as a noun, which
// German writes capitalized. It returns ErrInvalidWord for anything else.
func NormalizeWord(s string) ([]Candidate, error) {
	fields := strings.Fields(s)
	var noun, verb bool
	if len(fields) == 2 {
		first := strings.ToLower(fields[0])
		noun = slices.Contains(articles, first)
		verb = first == "sich"
		if noun || verb {
			fields = fields[1:]
		}
	}
	valid := func(w string) bool {
		if len(w) > 64 || strings.HasPrefix(w, "-") || strings.HasSuffix(w, "-") {
			return false
		}
		return strings.IndexFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && r != '-' }) < 0
	}
	if len(fields) != 1 || !valid(fields[0]) || strings.EqualFold(fields[0], "sich") {
		return nil, fmt.Errorf("%w: %q", ErrInvalidWord, s)
	}
	lower := strings.ToLower(fields[0])
	nounC := Candidate{KindNoun, nounSpelling(fields[0])}
	switch {
	case noun:
		return []Candidate{nounC}, nil
	case verb:
		return []Candidate{{KindVerb, lower}}, nil
	case fields[0] != lower:
		return []Candidate{nounC, {KindVerb, lower}, {KindAdjective, lower}}, nil
	default:
		return []Candidate{{KindVerb, lower}, {KindAdjective, lower}, nounC}, nil
	}
}

// nounSpelling returns the noun form of a typed word: the first letter upper
// case and, when the word mixes cases, the rest as typed, so "E-Mail" and
// "U-Bahn" keep their inner capitals; a word in one case ("haus", "HAUS")
// becomes "Haus".
func nounSpelling(w string) string {
	lower := strings.ToLower(w)
	if w == lower || w == strings.ToUpper(w) {
		return capitalize(lower)
	}
	return capitalize(w)
}

// capitalize upper-cases the first letter: "haus" → "Haus", "e-mail" → "E-mail".
func capitalize(s string) string {
	for i, r := range s {
		return string(unicode.ToUpper(r)) + s[i+len(string(r)):]
	}
	return s
}

// PageURL returns the dictionary page of verb (already normalized).
func PageURL(baseURL, verb string) string {
	return WordURL(baseURL, KindVerb, verb)
}

// WordURL returns the dictionary page of a word of the given kind.
func WordURL(baseURL string, kind Kind, word string) string {
	return strings.TrimRight(baseURL, "/") + "/" + kind.dir() + "/" + url.PathEscape(word) + ".htm"
}

// Parse reads a verb page (www.verben.de/verben/<verb>.htm). verb is the
// normalized infinitive the page was requested for.
func Parse(r io.Reader, verb string) (Entry, error) {
	return ParseWord(r, KindVerb, verb)
}

// ParseWord reads the dictionary page of a word of the given kind. word is
// the word the page was requested for. Prepositions are read for verbs only,
// the article for nouns only.
func ParseWord(r io.Reader, kind Kind, word string) (Entry, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return Entry{}, fmt.Errorf("read page: %w", err)
	}
	page := string(raw)
	e := Entry{Word: word, POS: kind, Translations: map[string][]string{}, Prepositions: []Preposition{}}
	if kind == KindVerb {
		e.Verb = word
	}

	if m := cefrRe.FindStringSubmatch(page); m != nil {
		e.CEFRLevel = m[1]
	}
	if kind == KindNoun {
		if m := articleRe.FindStringSubmatch(page); m != nil {
			e.Article = m[1]
		}
	}

	// The verb's summary line "(Akk., auf+D, …)" is the first paragraph that
	// holds a case marker; later ones repeat parts of it per meaning.
	if i := strings.Index(page, `class="bKas`); kind == KindVerb && i >= 0 {
		start := strings.LastIndex(page[:i], "<p")
		end := strings.Index(page[i:], "</p>")
		if start >= 0 && end >= 0 {
			for _, m := range prepRe.FindAllStringSubmatch(page[start:i+end], -1) {
				word := strings.TrimSpace(html.UnescapeString(m[2]))
				if word == "sich" || strings.Contains(m[1], "Reflexivpronomen") {
					e.Reflexive = true
					continue
				}
				p := Preposition{Word: word, Case: m[3]}
				if word != "" && !slices.Contains(e.Prepositions, p) {
					e.Prepositions = append(e.Prepositions, p)
				}
			}
		}
	}

	for _, m := range ddRe.FindAllStringSubmatch(page, -1) {
		lang := m[1]
		if _, seen := e.Translations[lang]; seen {
			continue
		}
		if words := splitTranslations(m[2]); len(words) > 0 {
			e.Translations[lang] = words
		}
	}

	e.Examples = parseExamples(page)

	if e.CEFRLevel == "" && len(e.Prepositions) == 0 && len(e.Translations) == 0 {
		return Entry{}, fmt.Errorf("%w: %q", ErrNotFound, word)
	}
	return e, nil
}

// parseExamples reads the list of example sentences, if the page has one.
func parseExamples(page string) []Example {
	exs := []Example{}
	loc := exampleHeadRe.FindStringIndex(page)
	if loc == nil {
		return exs
	}
	rest := page[loc[1]:]
	// Only the heading's own section: a list further down belongs to
	// another part of the page.
	if i := strings.Index(rest, "<h2"); i >= 0 {
		rest = rest[:i]
	}
	start := strings.Index(rest, "<ul")
	end := strings.Index(rest, "</ul>")
	if start < 0 || end < start {
		return exs
	}
	for _, m := range liRe.FindAllStringSubmatch(rest[start:end], -1) {
		item := m[1]
		// The German sentence comes first, up to the link or the line break.
		german := item
		if i := strings.Index(german, "<a "); i >= 0 {
			german = german[:i]
		} else if i := strings.Index(german, "<br"); i >= 0 {
			german = german[:i]
		}
		ex := Example{Text: cleanText(german), Translations: map[string]string{}}
		if ex.Text == "" || utf8.RuneCountInString(ex.Text) > maxExampleRunes {
			continue
		}
		for _, t := range exampleTrRe.FindAllStringSubmatch(item, -1) {
			if text := cleanText(t[2]); text != "" && utf8.RuneCountInString(text) <= maxExampleRunes {
				ex.Translations[t[1]] = text
			}
		}
		if !slices.ContainsFunc(exs, func(o Example) bool { return o.Text == ex.Text }) {
			exs = append(exs, ex)
		}
		if len(exs) == maxExamples {
			break
		}
	}
	return exs
}

// cleanText turns an HTML fragment into plain text with single spaces.
func cleanText(fragment string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagRe.ReplaceAllString(fragment, ""))), " ")
}

// splitTranslations turns the inner HTML of a <dd> into a word list.
func splitTranslations(inner string) []string {
	text := labelRe.ReplaceAllString(inner, "")
	text = html.UnescapeString(tagRe.ReplaceAllString(text, ""))
	var out []string
	for _, w := range strings.Split(text, ",") {
		w = strings.Join(strings.Fields(w), " ")
		if w == "" || strings.Trim(w, ".…") == "" || slices.Contains(out, w) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// Client fetches dictionary pages.
type Client struct {
	HTTP      *http.Client // nil: a client with a 10 s timeout
	BaseURL   string       // empty: DefaultBaseURL
	UserAgent string
}

// maxPage limits how much of a page is read (pages are ~100 KB).
const maxPage = 2 << 20

// Lookup fetches and parses the page of a verb. A leading "sich" is accepted.
func (c *Client) Lookup(ctx context.Context, input string) (Entry, error) {
	verb, reflexive, err := NormalizeVerb(input)
	if err != nil {
		return Entry{}, err
	}
	e, err := c.fetch(ctx, Candidate{KindVerb, verb})
	if err != nil {
		return Entry{}, err
	}
	e.Reflexive = e.Reflexive || reflexive
	return e, nil
}

// LookupWord finds a typed word of any kind the dictionary has pages for
// (see NormalizeWord): it asks for the candidate pages in turn, at most
// three, and returns the first one found. "sich" before a verb makes it
// reflexive.
func (c *Client) LookupWord(ctx context.Context, input string) (Entry, error) {
	cands, err := NormalizeWord(input)
	if err != nil {
		return Entry{}, err
	}
	reflexive := strings.EqualFold(strings.Fields(input)[0], "sich")
	for _, cand := range cands {
		e, err := c.fetch(ctx, cand)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return Entry{}, err
		}
		e.Reflexive = e.Reflexive || reflexive
		return e, nil
	}
	return Entry{}, fmt.Errorf("%w: %q", ErrNotFound, cands[0].Word)
}

// fetch gets and parses one page.
func (c *Client) fetch(ctx context.Context, cand Candidate) (Entry, error) {
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	page := WordURL(base, cand.Kind, cand.Word)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
	if err != nil {
		return Entry{}, fmt.Errorf("lookup %q: %w", cand.Word, err)
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return Entry{}, fmt.Errorf("lookup %q: %w", cand.Word, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return Entry{}, fmt.Errorf("%w: %q", ErrNotFound, cand.Word)
	case res.StatusCode != http.StatusOK:
		return Entry{}, fmt.Errorf("lookup %q: %s", cand.Word, res.Status)
	}
	e, err := ParseWord(io.LimitReader(res.Body, maxPage), cand.Kind, cand.Word)
	if err != nil {
		return Entry{}, err
	}
	e.URL = page
	return e, nil
}
