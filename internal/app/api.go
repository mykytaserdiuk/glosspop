package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"glosspop/internal/i18n"
	"glosspop/internal/importer"
	"glosspop/internal/quiz"
	"glosspop/internal/settings"
	"glosspop/internal/store"
)

// API serves the card page and the settings window over plain HTTP inside
// the webview (wails:// origin), so the pages need no generated bindings.
type API struct {
	Log     *slog.Logger
	Ctrl    *Controller
	Store   *store.Store
	Version string
	// Platform is runtime.GOOS of the app ("darwin", "windows"); the settings
	// window hides switches that do not apply there.
	Platform string
	// BeforeSave applies side effects of a settings change outside the
	// database (autostart). An error rejects the change.
	BeforeSave func(old, new settings.Settings) error
	// AfterSave is told about saved settings (e.g. the update check).
	AfterSave func(settings.Settings)
	// Actions are buttons of the settings window, e.g. "check-updates".
	// A returned value is sent as JSON, nil gives 204.
	Actions map[string]func() (any, error)
	// SetTitle sets the settings window title.
	SetTitle func(string)
	// Verbs looks up verbs online when the verb_lookup setting is on; nil
	// disables the lookup (adding verbs by hand still works).
	Verbs VerbLookup
	// Texts are the UI texts the pages load from /api/i18n.js.
	Texts i18n.Catalog

	saveMu sync.Mutex
}

// Middleware serves /api/ and passes everything else to next.
func (a *API) Middleware(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/i18n.js", a.texts)
	mux.HandleFunc("GET /api/card", a.getCard)
	mux.HandleFunc("POST /api/card/answer", a.answer)
	mux.HandleFunc("POST /api/card/close", a.closeCard)
	mux.HandleFunc("POST /api/card/hold", a.holdCard)
	mux.HandleFunc("GET /api/settings", a.getSettings)
	mux.HandleFunc("PUT /api/settings", a.putSettings)
	mux.HandleFunc("POST /api/settings/title", a.title)
	mux.HandleFunc("POST /api/calendar/import", a.importCalendar)
	mux.HandleFunc("DELETE /api/calendar", a.clearCalendar)
	mux.HandleFunc("PUT /api/calendar/ignore", a.ignoreCalendarEvent)
	mux.HandleFunc("GET /api/schedule/preview", a.schedulePreview)
	mux.HandleFunc("POST /api/schedule/blocks", a.addBlock)
	mux.HandleFunc("DELETE /api/schedule/blocks/{id}", a.deleteBlock)
	mux.HandleFunc("DELETE /api/failed", a.clearFailed)
	mux.HandleFunc("DELETE /api/decks/{id}", a.deleteDeck)
	mux.HandleFunc("POST /api/decks/import", a.importDeck)
	mux.HandleFunc("GET /api/concepts/{id}", a.getConcept)
	mux.HandleFunc("POST /api/concepts", a.createConcept)
	mux.HandleFunc("PUT /api/concepts/{id}", a.updateConcept)
	mux.HandleFunc("DELETE /api/concepts/{id}", a.deleteConcept)
	mux.HandleFunc("PUT /api/concepts/{id}/unclear", a.markUnclear)
	mux.HandleFunc("POST /api/action/{name}", a.action)
	mux.HandleFunc("GET /api/verbs/lookup", a.lookupVerb)
	mux.HandleFunc("POST /api/verbs", a.addVerb)
	mux.HandleFunc("GET /api/words/lookup", a.lookupWord)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			mux.ServeHTTP(rec, r)
			// The path only, never the query: it may hold a typed word.
			a.Log.Debug("api request", "method", r.Method, "path", r.URL.Path,
				"status", rec.status, "ms", time.Since(start).Milliseconds())
			return
		}
		next.ServeHTTP(w, r)
	})
}

// texts serves the UI texts as a script, so a page has them before its own
// script runs (a plain <script src>, no async loading).
func (a *API) texts(w http.ResponseWriter, r *http.Request) {
	data, err := json.Marshal(a.Texts)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	fmt.Fprintf(w, "window.I18N_LANG = %q;\nwindow.I18N = %s;\n", i18n.DefaultLang, data)
}

func (a *API) getCard(w http.ResponseWriter, r *http.Request) {
	card, d := a.Ctrl.VisibleCard()
	if card == nil {
		writeJSON(w, nil)
		return
	}
	writeJSON(w, []any{card, d})
}

func (a *API) answer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CardID   string `json:"cardId"`
		OptionID int64  `json:"optionId"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	res, err := a.Ctrl.Answer(r.Context(), req.CardID, req.OptionID)
	switch {
	case errors.Is(err, ErrNoVisibleCard), errors.Is(err, quiz.ErrUnknownCard):
		writeError(w, http.StatusConflict, err)
	case errors.Is(err, quiz.ErrUnknownOption):
		writeError(w, http.StatusBadRequest, err)
	case err != nil:
		a.Log.Error("answer", "error", err)
		writeError(w, http.StatusInternalServerError, err)
	default:
		writeJSON(w, a.withExamples(r.Context(), req.CardID, res))
	}
}

// answerResponse is the result of an answer with the example sentences of
// the card's word for the back of the card. They are only sent now: before
// the answer they would give the solution away.
type answerResponse struct {
	quiz.AnswerResult
	Examples []CardExample `json:"examples"`
	// ExampleSource is ExampleSourceVerben when a sentence came from
	// verben.de, so the card names the source; else empty.
	ExampleSource string `json:"exampleSource,omitempty"`
}

// withExamples adds the example sentences of the answered card's word. A
// failure to load them only costs the back of the card.
func (a *API) withExamples(ctx context.Context, cardID string, res quiz.AnswerResult) answerResponse {
	out := answerResponse{AnswerResult: res, Examples: []CardExample{}}
	card, _ := a.Ctrl.VisibleCard()
	if card == nil || card.ID != cardID || a.Store == nil {
		return out
	}
	exs, err := a.Store.Examples(ctx, res.CorrectOptionID, card.Pair.Target)
	if err != nil {
		a.Log.Error("load examples", "concept", res.CorrectOptionID, "error", err)
		return out
	}
	var sourced bool
	out.Examples, sourced = CardExamples(exs, card.Pair.Source)
	if sourced {
		out.ExampleSource = ExampleSourceVerben
	}
	return out
}

// holdCard keeps an answered card open while its back is shown.
func (a *API) holdCard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CardID string `json:"cardId"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if err := a.Ctrl.Hold(req.CardID); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) closeCard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CardID string `json:"cardId"`
		Reason string `json:"reason"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	reason := ReasonEsc
	if req.Reason == ReasonAnswered {
		reason = ReasonAnswered
	}
	if err := a.Ctrl.Close(r.Context(), req.CardID, reason); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// settingsView is everything the settings window shows.
type settingsView struct {
	Settings settings.Settings `json:"settings"`
	Version  string            `json:"version"`
	Platform string            `json:"platform"`
	DBPath   string            `json:"dbPath"`
	Summary  store.Summary     `json:"summary"`
	Decks    []store.Deck      `json:"decks"`
	Stats    Stats             `json:"stats"`
	// WordStats and DeckStats say how often each word of the pair, and the
	// words of each deck together, were shown and answered.
	WordStats  []store.WordStat `json:"wordStats"`
	DeckStats  []DeckStat       `json:"deckStats"`
	PairCounts map[string]int   `json:"pairCounts"` // "de:uk" → concepts with words in both
	Failed     []failedWord     `json:"failed"`
	Words      []store.Word     `json:"words"`
	Categories []string         `json:"categories"`
	// PrepositionCategories are the categories that hold verbs with a
	// preposition; the window disables the preposition share when the
	// category filter leaves none of them.
	PrepositionCategories []string `json:"prepositionCategories"`
	CalendarEvents        int      `json:"calendarEvents"`
	// NoCard says why no card could be shown right now with these settings
	// (daily_limit, too_few), empty if one could; the Learning tab explains it.
	NoCard NoCardReason `json:"noCard"`
}

type failedWord struct {
	Target string `json:"target"`
	Source string `json:"source"`
	DueIn  int64  `json:"dueIn"`
}

func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	v, err := a.view(r.Context(), a.Ctrl.Settings())
	if err != nil {
		a.Log.Error("load settings view", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, v)
}

func (a *API) view(ctx context.Context, s settings.Settings) (settingsView, error) {
	pair := quiz.Pair{Target: s.TargetLang, Source: s.SourceLang}
	v := settingsView{Settings: s, Version: a.Version, Platform: a.Platform, DBPath: a.Store.Path(), Failed: []failedWord{}, Categories: []string{}, PrepositionCategories: []string{}}
	var err error
	if v.Summary, err = a.Store.Summary(ctx, pair); err != nil {
		return v, err
	}
	if v.Words, err = a.Store.Words(ctx, pair); err != nil {
		return v, err
	}
	decks, err := a.Store.Decks(ctx)
	if err != nil {
		return v, err
	}
	v.Decks = append([]store.Deck{}, decks...)
	words, err := a.Store.WordStats(ctx, pair)
	if err != nil {
		return v, err
	}
	v.WordStats = append([]store.WordStat{}, words...)
	v.DeckStats = deckStatsFrom(decks, words)
	answers, err := a.Store.Answers(ctx, time.Time{})
	if err != nil {
		return v, err
	}
	now := a.Ctrl.Now().In(time.Local)
	// One day more than the chart shows covers any clock change in between.
	unanswered, err := a.Store.Unanswered(ctx, now.AddDate(0, 0, -statsDays-1))
	if err != nil {
		return v, err
	}
	v.Stats = statsFrom(answers, unanswered, pair, now, statsDays)
	if v.PairCounts, err = a.Store.PairCounts(ctx); err != nil {
		return v, err
	}
	cats, err := a.Store.Categories(ctx)
	if err != nil {
		return v, err
	}
	v.Categories = append(v.Categories, cats...)
	prepCats, err := a.Store.PrepositionCategories(ctx)
	if err != nil {
		return v, err
	}
	v.PrepositionCategories = append(v.PrepositionCategories, prepCats...)
	failed, err := a.Store.FailedWords(ctx, pair)
	for _, f := range failed {
		v.Failed = append(v.Failed, failedWord{Target: f.Target, Source: f.Source, DueIn: max(f.DueIn, 0)})
	}
	if err != nil {
		return v, err
	}
	events, err := a.Store.CalendarEvents(ctx)
	if err != nil {
		return v, err
	}
	v.CalendarEvents = len(events)
	// Only a hint: the window still opens if the check fails.
	if v.NoCard, err = a.Ctrl.CheckCard(ctx); err != nil {
		a.Log.Warn("check card for the settings window", "error", err)
	}
	return v, nil
}

// putSettings replaces all settings: validate, side effects, save, apply.
func (a *API) putSettings(w http.ResponseWriter, r *http.Request) {
	next := settings.Default()
	if !readJSON(w, r, &next) {
		return
	}
	if err := next.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	old := a.Ctrl.Settings()
	if a.BeforeSave != nil {
		if err := a.BeforeSave(old, next); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if err := a.Store.SaveSettings(r.Context(), next); err != nil {
		a.Log.Error("save settings", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := a.Ctrl.ApplySettings(next); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if a.AfterSave != nil {
		a.AfterSave(next)
	}
	a.Log.Info("settings saved", "changes", settingsChanges(old, next))
	a.getSettings(w, r)
}

func (a *API) title(w http.ResponseWriter, r *http.Request) {
	t := strings.TrimSpace(r.URL.Query().Get("t"))
	if t == "" || utf8.RuneCountInString(t) > 40 {
		writeError(w, http.StatusBadRequest, errors.New("t must be 1-40 characters"))
		return
	}
	if a.SetTitle != nil {
		a.SetTitle(t)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) importCalendar(w http.ResponseWriter, r *http.Request) {
	n, err := a.Ctrl.ImportCalendar(r.Context(), http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		a.Log.Warn("import calendar", "error", err)
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]int{"events": n})
}

// clearFailed empties the failed list of the active language pair.
func (a *API) clearFailed(w http.ResponseWriter, r *http.Request) {
	s := a.Ctrl.Settings()
	n, err := a.Store.ClearFailed(r.Context(), quiz.Pair{Target: s.TargetLang, Source: s.SourceLang})
	if err != nil {
		a.Log.Error("clear failed list", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	a.Log.Info("failed list cleared", "removed", n)
	writeJSON(w, map[string]int{"removed": n})
}

// importResult reports a deck import to the settings window.
type importResult struct {
	Deck      string   `json:"deck"`
	Languages []string `json:"languages"`
	Created   int      `json:"created"`
	Updated   int      `json:"updated"`
}

// importDeck imports a CSV/TSV word list (idea.md §8.6) sent as the request
// body. The query parameter name is the deck name, usually the file name;
// importing the same deck again updates it and keeps the learning progress.
func (a *API) importDeck(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" || utf8.RuneCountInString(name) > 100 {
		writeError(w, http.StatusBadRequest, errors.New("name must be 1-100 characters"))
		return
	}
	d, err := importer.Parse(http.MaxBytesReader(w, r.Body, 8<<20), name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	st, err := a.Store.ImportDeck(r.Context(), d, a.Ctrl.Now())
	if err != nil {
		a.Log.Error("import deck", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	a.Log.Info("deck imported", "deck", st.DeckID, "created", st.Created, "updated", st.Updated)
	writeJSON(w, importResult{Deck: d.Name, Languages: d.Languages, Created: st.Created, Updated: st.Updated})
}

// deleteDeck removes a deck with all its words and learning data.
func (a *API) deleteDeck(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	d, err := a.Store.DeleteDeck(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrDeckNotFound):
		writeError(w, http.StatusNotFound, err)
	case err != nil:
		a.Log.Error("delete deck", "deck", id, "error", err)
		writeError(w, http.StatusInternalServerError, err)
	default:
		a.Log.Info("deck deleted", "deck", id, "concepts", d.Concepts)
		if err := a.Ctrl.DropRemovedCard(r.Context(), a.Store.ConceptsExist); err != nil {
			a.Log.Error("drop card of deleted deck", "error", err)
		}
		writeJSON(w, d)
	}
}

func (a *API) action(w http.ResponseWriter, r *http.Request) {
	fn := a.Actions[r.PathValue("name")]
	if fn == nil {
		writeError(w, http.StatusNotFound, errors.New("unknown action"))
		return
	}
	res, err := fn()
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	if res == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, res)
}

// settingsChanges lists the changed settings as "key" → "old → new".
func settingsChanges(old, next settings.Settings) map[string]string {
	a, errA := old.ToMap()
	b, errB := next.ToMap()
	if errA != nil || errB != nil {
		return nil
	}
	out := map[string]string{}
	for k, v := range b {
		if string(a[k]) != string(v) {
			out[k] = string(a[k]) + " → " + string(v)
		}
	}
	return out
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v) // the client went away; nothing to do
}

func writeError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
