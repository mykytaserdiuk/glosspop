// Package verben looks up German verbs on www.verben.de (Netzverb
// dictionary): the prepositions a verb takes (with their case), its CEFR
// level and its translations. It is an optional online helper for adding
// words; it is used only when the user turns on the verb_lookup setting and
// never in the card or learning path.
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
)

// Attribution is the source note the CC BY-SA licence asks for.
const Attribution = "Quelle: Netzverb Wörterbuch (www.verben.de), CC BY-SA 4.0"

// DefaultBaseURL is the dictionary's address.
const DefaultBaseURL = "https://www.verben.de"

// ErrNotFound means verben.de has no page for the verb.
var ErrNotFound = errors.New("verben: verb not found")

// ErrInvalidVerb means the input is not a single German verb.
var ErrInvalidVerb = errors.New("verben: invalid verb")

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

// Entry is what the dictionary knows about one verb.
type Entry struct {
	Verb         string              `json:"verb"`      // infinitive without "sich", e.g. "freuen"
	Reflexive    bool                `json:"reflexive"` // the verb is (also) used with "sich"
	CEFRLevel    string              `json:"cefrLevel"` // A1…C2, empty if unknown
	Prepositions []Preposition       `json:"prepositions"`
	Translations map[string][]string `json:"translations"` // ISO 639-1 code → words, most common first
	URL          string              `json:"url"`
}

var (
	cefrRe = regexp.MustCompile(`<span class="bZrt"[^>]*>\s*([ABC][12])\s*</span>`)
	// A preposition or reflexive pronoun with its case:
	// <span title="'auf' mit Akkusativ">auf<span class="bKas rInf">+A</span></span>
	prepRe = regexp.MustCompile(`<span title="([^"]*)">([^<]+)<span class="bKas[^"]*">\+([ADG])</span></span>`)
	// The first <dd lang="xx"> per language is the summary list for the whole verb.
	ddRe    = regexp.MustCompile(`(?s)<dd lang="([a-z]{2})">(.*?)</dd>`)
	labelRe = regexp.MustCompile(`(?s)<span class="wLng">.*?</span>`)
	tagRe   = regexp.MustCompile(`<[^>]+>`)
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

// PageURL returns the dictionary page of verb (already normalized).
func PageURL(baseURL, verb string) string {
	return strings.TrimRight(baseURL, "/") + "/verben/" + url.PathEscape(verb) + ".htm"
}

// Parse reads a verb page (www.verben.de/verben/<verb>.htm). verb is the
// normalized infinitive the page was requested for.
func Parse(r io.Reader, verb string) (Entry, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return Entry{}, fmt.Errorf("read page: %w", err)
	}
	page := string(raw)
	e := Entry{Verb: verb, Translations: map[string][]string{}, Prepositions: []Preposition{}}

	if m := cefrRe.FindStringSubmatch(page); m != nil {
		e.CEFRLevel = m[1]
	}

	// The verb's summary line "(Akk., auf+D, …)" is the first paragraph that
	// holds a case marker; later ones repeat parts of it per meaning.
	if i := strings.Index(page, `class="bKas`); i >= 0 {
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

	if e.CEFRLevel == "" && len(e.Prepositions) == 0 && len(e.Translations) == 0 {
		return Entry{}, fmt.Errorf("%w: %q", ErrNotFound, verb)
	}
	return e, nil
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

// Client fetches verb pages.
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
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	page := PageURL(base, verb)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
	if err != nil {
		return Entry{}, fmt.Errorf("lookup %q: %w", verb, err)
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
		return Entry{}, fmt.Errorf("lookup %q: %w", verb, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return Entry{}, fmt.Errorf("%w: %q", ErrNotFound, verb)
	case res.StatusCode != http.StatusOK:
		return Entry{}, fmt.Errorf("lookup %q: %s", verb, res.Status)
	}
	e, err := Parse(io.LimitReader(res.Body, maxPage), verb)
	if err != nil {
		return Entry{}, err
	}
	e.Reflexive = e.Reflexive || reflexive
	e.URL = page
	return e, nil
}
