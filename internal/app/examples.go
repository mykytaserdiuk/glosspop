package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"glosspop/internal/importer"
	"glosspop/internal/settings"
	"glosspop/internal/store"
	"glosspop/internal/verben"
)

// Limits for example sentences (idea.md §7 "Card back").
const (
	// MaxExamples is how many sentences a concept may have per language.
	MaxExamples = importer.MaxExamples
	// CardExampleCount is how many sentences the back of a card shows.
	CardExampleCount = 3
	// LookupExampleCount is how many of a dictionary page's sentences a lookup suggests.
	LookupExampleCount = 3
	// maxExampleRunes limits one sentence or translation.
	maxExampleRunes = importer.MaxExampleRunes
)

// ExampleSourceVerben marks sentences taken from www.verben.de (licence note
// on the card back).
const ExampleSourceVerben = "verben.de"

// exampleRequest is one example sentence sent by the settings window.
type exampleRequest struct {
	Text         string            `json:"text"`
	CEFRLevel    string            `json:"cefrLevel"`
	Source       string            `json:"source"`
	Translations map[string]string `json:"translations"`
}

// exampleInputs validates the sentences of a concept in lang.
func exampleInputs(lang string, reqs []exampleRequest) ([]store.Example, error) {
	if len(reqs) > MaxExamples {
		return nil, fmt.Errorf("examples: %d sentences, at most %d", len(reqs), MaxExamples)
	}
	out := make([]store.Example, 0, len(reqs))
	for i, r := range reqs {
		e := store.Example{
			Lang:         lang,
			Text:         strings.Join(strings.Fields(r.Text), " "),
			CEFRLevel:    strings.ToUpper(strings.TrimSpace(r.CEFRLevel)),
			Source:       strings.TrimSpace(r.Source),
			Translations: map[string]string{},
		}
		if e.Text == "" {
			return nil, fmt.Errorf("example %d: the sentence is empty", i+1)
		}
		if utf8.RuneCountInString(e.Text) > maxExampleRunes {
			return nil, fmt.Errorf("example %d: longer than %d characters", i+1, maxExampleRunes)
		}
		if e.CEFRLevel != "" && !settings.ValidCEFRLevel(e.CEFRLevel) {
			return nil, fmt.Errorf("example %d: cefrLevel %q must be one of %s or empty", i+1, r.CEFRLevel, strings.Join(settings.CEFRLevels, ", "))
		}
		if utf8.RuneCountInString(e.Source) > 50 {
			return nil, fmt.Errorf("example %d: source may have 50 characters at most", i+1)
		}
		for l, text := range r.Translations {
			if !settings.ValidLangCode(l) {
				return nil, fmt.Errorf("example %d: %q is not a language code", i+1, l)
			}
			text = strings.Join(strings.Fields(text), " ")
			if utf8.RuneCountInString(text) > maxExampleRunes {
				return nil, fmt.Errorf("example %d: %s translation is longer than %d characters", i+1, l, maxExampleRunes)
			}
			if text != "" && l != lang {
				e.Translations[l] = text
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// CardExample is an example sentence on the back of a card.
type CardExample struct {
	Text      string `json:"text"`
	CEFRLevel string `json:"cefrLevel,omitempty"`
	// Translation is in the pair's source language, or else in English
	// (TranslationLang says which); empty when there is neither.
	Translation     string `json:"translation,omitempty"`
	TranslationLang string `json:"translationLang,omitempty"`
}

// CardExamples picks what the back of a card shows from a concept's
// sentences in the target language: at most CardExampleCount, ordered by
// level (A1 first, sentences without a level after them, otherwise in
// stored order). sourced reports whether a shown sentence came from verben.de.
func CardExamples(exs []store.Example, source string) (out []CardExample, sourced bool) {
	sorted := slices.Clone(exs)
	slices.SortStableFunc(sorted, func(a, b store.Example) int {
		return cmp.Compare(levelRank(a.CEFRLevel), levelRank(b.CEFRLevel))
	})
	out = []CardExample{}
	for _, e := range sorted[:min(len(sorted), CardExampleCount)] {
		c := CardExample{Text: e.Text, CEFRLevel: e.CEFRLevel}
		for _, l := range []string{source, "en"} {
			if t := e.Translations[l]; t != "" && l != e.Lang {
				c.Translation, c.TranslationLang = t, l
				break
			}
		}
		out = append(out, c)
		sourced = sourced || e.Source == ExampleSourceVerben
	}
	return out, sourced
}

// levelRank orders CEFR levels; an unknown level comes last.
func levelRank(level string) int {
	if i := slices.Index(settings.CEFRLevels, level); i >= 0 {
		return i
	}
	return len(settings.CEFRLevels)
}

// PickExamples chooses up to n of a dictionary page's sentences to suggest:
// the shortest, the longest and ones evenly in between, so the suggestions
// go from simple to harder (the dictionary gives no level). They come back
// from short to long.
func PickExamples(exs []verben.Example, n int) []verben.Example {
	if n <= 0 {
		return []verben.Example{}
	}
	sorted := slices.Clone(exs)
	slices.SortStableFunc(sorted, func(a, b verben.Example) int {
		return cmp.Compare(utf8.RuneCountInString(a.Text), utf8.RuneCountInString(b.Text))
	})
	if len(sorted) <= n {
		return append([]verben.Example{}, sorted...)
	}
	if n == 1 {
		return sorted[:1]
	}
	out := make([]verben.Example, 0, n)
	for i := range n {
		out = append(out, sorted[i*(len(sorted)-1)/(n-1)])
	}
	return out
}
