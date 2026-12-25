package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"glosspop/internal/importer"
	"glosspop/internal/quiz"
	"glosspop/internal/settings"
	"glosspop/internal/verben"
)

// VerbLookup finds words online (verben.Client): a verb's prepositions, a
// noun's article, and the level and translations of either. It is optional;
// nil disables the lookup.
type VerbLookup interface {
	Lookup(ctx context.Context, verb string) (verben.Entry, error)
	LookupWord(ctx context.Context, word string) (verben.Entry, error)
}

// VerbDeckName is the deck that verbs added in the settings window go to.
const VerbDeckName = "Meine Verben"

// ErrVerbLookupOff means the user has not turned on the online lookup.
var ErrVerbLookupOff = errors.New("app: verb lookup is turned off (setting verb_lookup)")

// caseLabels are the short German case names shown after a preposition.
var caseLabels = map[string]string{
	verben.CaseAccusative: "Akk.",
	verben.CaseDative:     "Dat.",
	verben.CaseGenitive:   "Gen.",
}

// VerbPhrase is the German text of a card: the verb with "sich" when
// reflexive, and the preposition with its case, e.g.
// "sich freuen über (+Akk.)". Without a preposition it is the verb alone.
func VerbPhrase(verb string, reflexive bool, prep, kase string) string {
	s := verb
	if reflexive {
		s = "sich " + s
	}
	if prep != "" {
		s += " " + prep
		if label := caseLabels[kase]; label != "" {
			s += " (+" + label + ")"
		}
	}
	return s
}

type verbLookupResponse struct {
	verben.Entry
	// Term is the German text for a card: "das Haus", "sich freuen", "schnell".
	Term        string `json:"term"`
	Attribution string `json:"attribution"`
}

// GermanTerm is the German text of a card for a dictionary entry: a noun
// with its article, a verb with "sich" when reflexive.
func GermanTerm(e verben.Entry) string {
	switch {
	case e.POS == verben.KindNoun && e.Article != "":
		return e.Article + " " + e.Word
	case e.POS == verben.KindVerb && e.Reflexive:
		return "sich " + e.Word
	default:
		return e.Word
	}
}

func (a *API) lookupVerb(w http.ResponseWriter, r *http.Request) {
	a.lookup(w, r, "verb lookup", func(ctx context.Context, d VerbLookup) (verben.Entry, error) {
		return d.Lookup(ctx, r.URL.Query().Get("verb"))
	})
}

// lookupWord looks up a word of any kind (verb, noun, adjective) for the
// term sheet.
func (a *API) lookupWord(w http.ResponseWriter, r *http.Request) {
	a.lookup(w, r, "word lookup", func(ctx context.Context, d VerbLookup) (verben.Entry, error) {
		return d.LookupWord(ctx, r.URL.Query().Get("word"))
	})
}

// lookup runs a dictionary lookup when the user allowed it and answers with
// the entry or an HTTP error. The log gets neither the word nor the URL.
func (a *API) lookup(w http.ResponseWriter, r *http.Request, what string, find func(context.Context, VerbLookup) (verben.Entry, error)) {
	if !a.Ctrl.Settings().VerbLookup {
		writeError(w, http.StatusForbidden, ErrVerbLookupOff)
		return
	}
	if a.Verbs == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("verb lookup is not available"))
		return
	}
	e, err := find(r.Context(), a.Verbs)
	switch {
	case errors.Is(err, verben.ErrInvalidVerb), errors.Is(err, verben.ErrInvalidWord):
		writeError(w, http.StatusBadRequest, err)
	case errors.Is(err, verben.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
	case err != nil:
		a.Log.Warn(what, "error", lookupCause(err))
		writeError(w, http.StatusBadGateway, err)
	default:
		e.Examples = PickExamples(e.Examples, LookupExampleCount)
		a.Log.Info(what, "pos", string(e.POS), "prepositions", len(e.Prepositions), "examples", len(e.Examples))
		writeJSON(w, verbLookupResponse{Entry: e, Term: GermanTerm(e), Attribution: verben.Attribution})
	}
}

// lookupCause describes a failed lookup without the verb, which the verben
// errors and the page URL contain: logs never hold the user's words.
func lookupCause(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err.Error() // network error, without the URL
	}
	// "lookup \"warten\": 503 Service Unavailable" → "503 Service Unavailable"
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 {
		msg = msg[i+2:]
	}
	if strings.ContainsRune(msg, '"') {
		return "lookup failed"
	}
	return msg
}

// addVerbRequest adds one verb: one concept per item (a preposition, or the
// verb on its own when Preposition is empty).
type addVerbRequest struct {
	Verb      string    `json:"verb"` // infinitive, optionally with "sich"
	CEFRLevel string    `json:"cefrLevel"`
	Items     []addItem `json:"items"`
}

type addItem struct {
	Preposition string `json:"preposition"`
	Case        string `json:"case"`
	// Translations maps a language code to its words, separated by "," or
	// "|"; the first is the primary word.
	Translations map[string]string `json:"translations"`
}

// verbDecks turns the request into one deck per item, so each concept only
// replaces words of the languages it has.
func (req addVerbRequest) verbDecks() ([]importer.Deck, error) {
	verb, reflexive, err := verben.NormalizeVerb(req.Verb)
	if err != nil {
		return nil, err
	}
	level := strings.ToUpper(strings.TrimSpace(req.CEFRLevel))
	if level != "" && !settings.ValidCEFRLevel(level) {
		return nil, fmt.Errorf("cefrLevel %q must be one of %s or empty", req.CEFRLevel, strings.Join(settings.CEFRLevels, ", "))
	}
	if len(req.Items) == 0 || len(req.Items) > 20 {
		return nil, errors.New("items must hold 1 to 20 entries")
	}
	var decks []importer.Deck
	seen := map[string]bool{}
	for i, it := range req.Items {
		prep := strings.ToLower(strings.TrimSpace(it.Preposition))
		if strings.ContainsAny(prep, ",|") || len(strings.Fields(prep)) > 1 {
			return nil, fmt.Errorf("item %d: preposition %q must be one word", i+1, it.Preposition)
		}
		if _, ok := caseLabels[it.Case]; it.Case != "" && !ok {
			return nil, fmt.Errorf("item %d: case %q must be A, D or G", i+1, it.Case)
		}
		phrase := VerbPhrase(verb, reflexive, prep, it.Case)
		if seen[phrase] {
			return nil, fmt.Errorf("item %d: %q is listed twice", i+1, phrase)
		}
		seen[phrase] = true

		e := importer.Entry{
			Line:      i + 1,
			Key:       "de:" + phrase,
			Terms:     map[string][]string{"de": {phrase}},
			POS:       "verb",
			CEFRLevel: level,
		}
		if prep != "" {
			e.Tags = []string{quiz.TagPreposition}
		}
		langs := []string{"de"}
		for lang, text := range it.Translations {
			if lang == "de" || !settings.ValidLangCode(lang) {
				return nil, fmt.Errorf("item %d: %q is not a translation language", i+1, lang)
			}
			if words := splitWords(text); len(words) > 0 {
				e.Terms[lang] = words
				langs = append(langs, lang)
			}
		}
		if len(langs) == 1 {
			return nil, fmt.Errorf("item %d: %q needs at least one translation", i+1, phrase)
		}
		slices.Sort(langs[1:])
		decks = append(decks, importer.Deck{
			Name: VerbDeckName, Languages: langs,
			HasPOS: true, HasTags: true, HasCEFR: level != "",
			Entries: []importer.Entry{e},
		})
	}
	return decks, nil
}

// splitWords splits "a, b, a" into ["a", "b"]: trimmed, without empties and
// duplicates. A text with "|" is split only there, so a word may contain a
// comma ("Hallo, wie geht's? | Hi"), as in the CSV format.
func splitWords(s string) []string {
	sep := func(r rune) bool { return r == ',' }
	if strings.ContainsRune(s, '|') {
		sep = func(r rune) bool { return r == '|' }
	}
	var out []string
	for _, w := range strings.FieldsFunc(s, sep) {
		w = strings.Join(strings.Fields(w), " ")
		if w != "" && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

func (a *API) addVerb(w http.ResponseWriter, r *http.Request) {
	var req addVerbRequest
	if !readJSON(w, r, &req) {
		return
	}
	decks, err := req.verbDecks()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var created, updated int
	for _, d := range decks {
		st, err := a.Store.ImportDeck(r.Context(), d, a.Ctrl.Now())
		if err != nil {
			a.Log.Error("add verb", "error", err)
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		created += st.Created
		updated += st.Updated
	}
	a.Log.Info("verb added", "created", created, "updated", updated)
	writeJSON(w, map[string]int{"created": created, "updated": updated})
}
