package app

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"glosspop/internal/importer"
	"glosspop/internal/settings"
	"glosspop/internal/store"
)

// MyWordsDeckName is the deck that words added in the settings window go to.
const MyWordsDeckName = "Meine Wörter"

// conceptRequest adds or edits one concept from the settings window.
type conceptRequest struct {
	Deck string `json:"deck"` // only when adding; empty means MyWordsDeckName
	// Terms maps a language code to its words, separated by "," (or only by
	// "|" when the text has one); the first is the main word. Other languages of the concept are kept.
	Terms     map[string]string `json:"terms"`
	POS       string            `json:"pos"`
	Category  string            `json:"category"`
	CEFRLevel string            `json:"cefrLevel"`
	// Examples, when present, replace the concept's example sentences in the
	// target language (an empty list removes them); absent keeps them.
	Examples *[]exampleRequest `json:"examples"`
	// Notes, when present, set the gloss of the main word per language
	// (empty removes it); absent keeps them.
	Notes *map[string]string `json:"notes"`
	// Unclear, when present, sets or removes the mark "Übersetzung unklar".
	Unclear *bool `json:"unclear"`
}

// setExamples validates the example sentences of the request, if it has
// any, as sentences in lang.
func (req conceptRequest) setExamples(in *store.ConceptInput, lang string) error {
	if req.Examples == nil {
		return nil
	}
	exs, err := exampleInputs(lang, *req.Examples)
	if err != nil {
		return err
	}
	in.ExampleLang, in.Examples = lang, exs
	return nil
}

// input validates the request; every language in need must have a word.
func (req conceptRequest) input(need ...string) (store.ConceptInput, error) {
	in := store.ConceptInput{
		Terms:     map[string][]string{},
		POS:       settings.CanonicalPOS(req.POS),
		Category:  strings.Join(strings.Fields(req.Category), " "),
		CEFRLevel: strings.ToUpper(strings.TrimSpace(req.CEFRLevel)),
	}
	for lang, text := range req.Terms {
		if !settings.ValidLangCode(lang) {
			return in, fmt.Errorf("%q is not a language code", lang)
		}
		words := splitWords(text)
		if len(words) == 0 {
			return in, fmt.Errorf("%s: enter at least one word", lang)
		}
		for _, w := range words {
			if utf8.RuneCountInString(w) > 200 {
				return in, fmt.Errorf("%s: %q is longer than 200 characters", lang, w)
			}
		}
		in.Terms[lang] = words
	}
	for _, lang := range need {
		if len(in.Terms[lang]) == 0 {
			return in, fmt.Errorf("%s: enter at least one word", lang)
		}
	}
	if req.Notes != nil {
		in.Notes = map[string]string{}
		for lang, note := range *req.Notes {
			note = strings.Join(strings.Fields(note), " ")
			if !settings.ValidLangCode(lang) {
				return in, fmt.Errorf("notes: %q is not a language code", lang)
			}
			if utf8.RuneCountInString(note) > importer.MaxNoteRunes {
				return in, fmt.Errorf("%s: the explanation may have %d characters at most", lang, importer.MaxNoteRunes)
			}
			in.Notes[lang] = note
		}
	}
	if in.CEFRLevel != "" && !settings.ValidCEFRLevel(in.CEFRLevel) {
		return in, fmt.Errorf("cefrLevel %q must be one of %s or empty", req.CEFRLevel, strings.Join(settings.CEFRLevels, ", "))
	}
	if utf8.RuneCountInString(in.POS) > 30 || utf8.RuneCountInString(in.Category) > 50 {
		return in, errors.New("pos may have 30 and category 50 characters at most")
	}
	return in, nil
}

// keepUnchanged keeps the stored words of every language whose text came
// back exactly as the window shows it. Splitting it again could cut a word
// with a comma that came from a CSV file, e.g. "Hallo, wie geht's?".
func keepUnchanged(in *store.ConceptInput, req conceptRequest, old store.Concept) {
	for lang, text := range req.Terms {
		words := old.Terms[lang]
		if len(words) == 0 {
			continue
		}
		text = strings.TrimSpace(text)
		if text == strings.Join(words, ", ") || text == strings.Join(words, " | ") {
			in.Terms[lang] = words
		}
	}
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, errors.New("id must be a number")
	}
	return id, nil
}

func (a *API) getConcept(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	a.writeConcept(w, r, id, nil)
}

func (a *API) createConcept(w http.ResponseWriter, r *http.Request) {
	var req conceptRequest
	if !readJSON(w, r, &req) {
		return
	}
	s := a.Ctrl.Settings()
	in, err := req.input(s.TargetLang, s.SourceLang)
	if err == nil {
		err = req.setExamples(&in, s.TargetLang)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	deck := strings.TrimSpace(req.Deck)
	if deck == "" {
		deck = MyWordsDeckName
	}
	if utf8.RuneCountInString(deck) > 100 {
		writeError(w, http.StatusBadRequest, errors.New("deck may have 100 characters at most"))
		return
	}
	id, err := a.Store.CreateConcept(r.Context(), deck, s.TargetLang, in, a.Ctrl.Now())
	if err == nil {
		a.Log.Info("concept added", "concept", id)
		err = a.setUnclear(r, id, req.Unclear)
	}
	a.writeConcept(w, r, id, err)
}

func (a *API) updateConcept(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var req conceptRequest
	if !readJSON(w, r, &req) {
		return
	}
	s := a.Ctrl.Settings()
	in, err := req.input(s.TargetLang, s.SourceLang)
	if err == nil {
		err = req.setExamples(&in, s.TargetLang)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	old, err := a.Store.Concept(r.Context(), id)
	if err != nil {
		a.writeConcept(w, r, id, err)
		return
	}
	keepUnchanged(&in, req, old)
	err = a.Store.UpdateConcept(r.Context(), id, in)
	if err == nil {
		a.Log.Info("concept updated", "concept", id)
		err = a.setUnclear(r, id, req.Unclear)
	}
	a.writeConcept(w, r, id, err)
}

// setUnclear sets the mark "Übersetzung unklar" when the request has one.
func (a *API) setUnclear(r *http.Request, id int64, unclear *bool) error {
	if unclear == nil {
		return nil
	}
	if err := a.Store.SetUnclear(r.Context(), id, *unclear); err != nil {
		return err
	}
	a.Log.Info("concept unclear mark", "concept", id, "unclear", *unclear)
	return nil
}

// markUnclear sets or removes the mark "Übersetzung unklar" from the card's
// back (idea.md §4 "Hard words"). The word counts as hard while marked.
func (a *API) markUnclear(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var req struct {
		Unclear bool `json:"unclear"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	err = a.setUnclear(r, id, &req.Unclear)
	switch {
	case errors.Is(err, store.ErrConceptNotFound):
		writeError(w, http.StatusNotFound, err)
	case err != nil:
		a.Log.Error("mark unclear", "concept", id, "error", err)
		writeError(w, http.StatusInternalServerError, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *API) deleteConcept(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := a.Store.DeleteConcept(r.Context(), id); err != nil {
		a.writeConcept(w, r, id, err)
		return
	}
	a.Log.Info("concept deleted", "concept", id)
	if err := a.Ctrl.DropRemovedCard(r.Context(), a.Store.ConceptsExist); err != nil {
		a.Log.Error("drop card of deleted concept", "error", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeConcept reports err, or else sends the stored concept.
func (a *API) writeConcept(w http.ResponseWriter, r *http.Request, id int64, err error) {
	var c store.Concept
	if err == nil {
		c, err = a.Store.Concept(r.Context(), id)
	}
	switch {
	case errors.Is(err, store.ErrConceptNotFound):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, store.ErrConceptExists):
		writeError(w, http.StatusConflict, err)
	case err != nil:
		a.Log.Error("concept", "concept", id, "error", err)
		writeError(w, http.StatusInternalServerError, err)
	default:
		writeJSON(w, c)
	}
}
