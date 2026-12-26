package quiz

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"glosspop/internal/settings"
)

// Hard-word thresholds (idea.md §4 "Hard words"): a concept with at least
// hardMinAnswers answers of which hardErrorPercent or more were wrong gets
// hints.
const (
	hardMinAnswers   = 3
	hardErrorPercent = 40
)

// HintsFor reports whether a card for c shows hints (context sentence and
// bridge language) under the hints setting. With settings.HintsHard only
// hard concepts get them: tagged TagHard or TagUnclear, waiting in the
// failed list, or answered wrongly often.
func HintsFor(c Candidate, inFailedList bool, hints string) bool {
	switch hints {
	case settings.HintsAlways:
		return true
	case settings.HintsHard:
	default:
		return false
	}
	if slices.Contains(c.Tags, TagHard) || slices.Contains(c.Tags, TagUnclear) || inFailedList {
		return true
	}
	answered := c.Stats.Correct + c.Stats.Wrong
	return answered >= hardMinAnswers && c.Stats.Wrong*100 >= hardErrorPercent*answered
}

// bridgeLang returns the hint language if it can be shown for the pair: set
// and not one of the pair's languages.
func bridgeLang(cfg Config) string {
	if cfg.HintLang == "" || cfg.HintLang == cfg.Pair.Target || cfg.HintLang == cfg.Pair.Source {
		return ""
	}
	return cfg.HintLang
}

// addBridge sets every option's Hint from data, but only when every option
// has a bridge word: a hint on some options only would single them out.
func addBridge(opts []Option, data map[int64]HintData) {
	for _, o := range opts {
		if data[o.ID].Bridge == "" {
			return
		}
	}
	for i := range opts {
		opts[i].Hint = data[opts[i].ID].Bridge
	}
}

// promptSkip are words of a prompt that are not the word itself: articles
// and the reflexive pronoun (German), articles and "to" (English).
var promptSkip = map[string]bool{
	"der": true, "die": true, "das": true, "sich": true,
	"the": true, "a": true, "an": true, "to": true,
}

// promptStem returns the lower-case beginning of the prompt's main word that
// an inflected form in a sentence starts with: "nachhaltig" → "nachhalt",
// "der Ansatz" → "ansat", "warten auf (+Akk.)" → "warte". Empty when the
// prompt has no word.
func promptStem(prompt string) string {
	for _, w := range strings.FieldsFunc(prompt, func(r rune) bool { return !unicode.IsLetter(r) }) {
		w = strings.ToLower(w)
		if promptSkip[w] {
			continue
		}
		n := utf8.RuneCountInString(w)
		switch {
		case n > 6:
			return string([]rune(w)[:n-2]) // inflection changes the ending
		case n > 3:
			return string([]rune(w)[:n-1])
		default:
			return w
		}
	}
	return ""
}

// SplitContext splits sentence around the first word that starts with the
// prompt's stem, so the card can highlight the asked word in it. If none
// matches, the whole sentence is Before.
func SplitContext(sentence, prompt string) Context {
	stem := promptStem(prompt)
	if stem == "" {
		return Context{Before: sentence}
	}
	runes := []rune(sentence)
	lower := []rune(strings.ToLower(sentence))
	if len(lower) != len(runes) { // a letter changed its length in lower case
		return Context{Before: sentence}
	}
	for i := 0; i < len(runes); {
		if !unicode.IsLetter(runes[i]) {
			i++
			continue
		}
		j := i
		for j < len(runes) && unicode.IsLetter(runes[j]) {
			j++
		}
		if strings.HasPrefix(string(lower[i:j]), stem) {
			return Context{Before: string(runes[:i]), Word: string(runes[i:j]), After: string(runes[j:])}
		}
		i = j
	}
	return Context{Before: sentence}
}
