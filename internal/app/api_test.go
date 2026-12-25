package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"glosspop/assets"
	"glosspop/internal/i18n"
	"glosspop/internal/quiz"
	"glosspop/internal/settings"
	"glosspop/internal/store"
)

type apiFixture struct {
	api   *API
	st    *store.Store
	view  *fakeView
	h     http.Handler
	saved []settings.Settings
	logs  bytes.Buffer // JSON lines from controller and API, debug level
}

// logLines returns the logged records with the given message.
func (f *apiFixture) logLines(t *testing.T, msg string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(f.logs.String()), "\n") {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if rec["msg"] == msg {
			out = append(out, rec)
		}
	}
	return out
}

// newAPIFixture wires a real store (temporary database) with the starter deck.
func newAPIFixture(t *testing.T) *apiFixture {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	if n, err := SeedStarterDecks(ctx, st, assets.Decks, now); err != nil || n == 0 {
		t.Fatalf("SeedStarterDecks = %d, %v", n, err)
	}
	if n, err := SeedStarterDecks(ctx, st, assets.Decks, now); err != nil || n != 0 {
		t.Fatalf("second SeedStarterDecks = %d, %v; want 0 (database not empty)", n, err)
	}

	s, err := st.LoadSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: now}
	rng := rand.New(rand.NewPCG(3, 4))
	f := &apiFixture{st: st, view: &fakeView{}}
	log := slog.New(slog.NewJSONHandler(&f.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ctrl, err := New(Options{
		Log:      log,
		Quiz:     quiz.NewService(st, clock, rng, quiz.ConfigFromSettings(s)),
		View:     f.view,
		Clock:    clock,
		Rand:     rng,
		Settings: s,
		Calendar: st,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.api = &API{
		Log:       log,
		Ctrl:      ctrl,
		Store:     st,
		Version:   "test",
		Platform:  "windows",
		Texts:     i18n.Catalog{"tray.quit": "GlossPop beenden", "tricky": `"</script>`},
		AfterSave: func(s settings.Settings) { f.saved = append(f.saved, s) },
	}
	f.h = f.api.Middleware(http.NotFoundHandler())
	return f
}

func TestAPITexts(t *testing.T) {
	f := newAPIFixture(t)
	rec := f.do(t, http.MethodGet, "/api/i18n.js", nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("GET /api/i18n.js = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	body := rec.Body.String()
	lang, texts, ok := strings.Cut(strings.TrimSpace(body), "\nwindow.I18N = ")
	if !ok || lang != `window.I18N_LANG = "de";` || !strings.HasSuffix(texts, ";") {
		t.Fatalf("body = %q", body)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(strings.TrimSuffix(texts, ";")), &got); err != nil {
		t.Fatal(err)
	}
	// encoding/json escapes < and >, so a text cannot end the script.
	if got["tray.quit"] != "GlossPop beenden" || got["tricky"] != `"</script>` || strings.Contains(body, "</script>") {
		t.Errorf("texts = %v, body %q", got, body)
	}
}

func (f *apiFixture) do(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, httptest.NewRequest(method, path, &buf))
	return rec
}

func TestAPISettingsRoundTrip(t *testing.T) {
	f := newAPIFixture(t)

	rec := f.do(t, "GET", "/api/settings", nil)
	var v settingsView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || rec.Code != 200 {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body)
	}
	if v.Settings.DevMode || len(v.Words) == 0 || v.Summary.Ready != len(v.Words) || len(v.Categories) == 0 {
		t.Fatalf("view = dev %v, %d words, ready %d, categories %v", v.Settings.DevMode, len(v.Words), v.Summary.Ready, v.Categories)
	}
	if v.Version != "test" || v.Platform != "windows" {
		t.Fatalf("view = version %q, platform %q", v.Version, v.Platform)
	}

	s := v.Settings
	s.DevMode = true
	s.IntervalMinMinutes, s.IntervalMaxMinutes = 1, 2
	s.CardSize = settings.SizeLarge
	s.CategoryFilter = []string{v.Categories[0]}
	if rec := f.do(t, "PUT", "/api/settings", s); rec.Code != 200 {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	stored, err := f.st.LoadSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !stored.DevMode || stored.IntervalMaxMinutes != 2 || stored.CardSize != settings.SizeLarge || len(stored.CategoryFilter) != 1 || stored.CategoryFilter[0] != v.Categories[0] {
		t.Errorf("stored = %+v", stored)
	}
	if !f.api.Ctrl.Settings().DevMode || len(f.saved) != 1 {
		t.Error("saved settings not applied")
	}
	recs := f.logLines(t, "settings saved")
	changes, _ := recs[0]["changes"].(map[string]any)
	if len(recs) != 1 || changes["dev_mode"] != "false → true" || changes["card_size"] == nil || changes["theme"] != nil {
		t.Errorf("settings saved log = %v", recs)
	}
}

// The settings view tells the Learning tab why no card could come.
func TestAPISettingsNoCard(t *testing.T) {
	f := newAPIFixture(t)
	put := func(mod func(*settings.Settings)) settingsView {
		t.Helper()
		s := f.api.Ctrl.Settings()
		mod(&s)
		rec := f.do(t, "PUT", "/api/settings", s)
		var v settingsView
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || rec.Code != 200 {
			t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
		}
		return v
	}

	rec := f.do(t, "GET", "/api/settings", nil)
	if !strings.Contains(rec.Body.String(), `"noCard":""`) {
		t.Fatalf("GET without a reason: noCard missing or set in %.200s…", rec.Body)
	}
	if v := put(func(s *settings.Settings) { s.NewPerDay = 0 }); v.NoCard != NoCardDailyLimit {
		t.Errorf("noCard with new_per_day 0 = %q, want %q", v.NoCard, NoCardDailyLimit)
	}
	if v := put(func(s *settings.Settings) { s.NewPerDay = 10; s.CategoryFilter = []string{"nothing-here"} }); v.NoCard != NoCardTooFew {
		t.Errorf("noCard with an empty category = %q, want %q", v.NoCard, NoCardTooFew)
	}
	if v := put(func(s *settings.Settings) { s.CategoryFilter = nil }); v.NoCard != NoCardNone {
		t.Errorf("noCard with all words = %q, want none", v.NoCard)
	}
	if len(f.view.shown) != 0 {
		t.Error("the check showed a card")
	}
}

func TestAPIRejectsInvalidSettings(t *testing.T) {
	f := newAPIFixture(t)
	s := f.api.Ctrl.Settings()
	s.SourceLang = s.TargetLang
	if rec := f.do(t, "PUT", "/api/settings", s); rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT invalid = %d, want 400", rec.Code)
	}
	if rec := f.do(t, "PUT", "/api/settings", map[string]any{"no_such_key": 1}); rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT unknown key = %d, want 400", rec.Code)
	}

	f.api.BeforeSave = func(_, _ settings.Settings) error { return errors.New("autostart failed") }
	s = f.api.Ctrl.Settings()
	s.Autostart = true
	if rec := f.do(t, "PUT", "/api/settings", s); rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT with failing side effect = %d, want 400", rec.Code)
	}
	if stored, _ := f.st.LoadSettings(context.Background()); stored.Autostart {
		t.Error("rejected settings were saved")
	}
}

func TestAPICardFlow(t *testing.T) {
	f := newAPIFixture(t)
	s := f.api.Ctrl.Settings()
	s.DevMode = true
	if err := f.api.Ctrl.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Ctrl.ShowNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	card := f.view.shown[0]
	if len(card.Options) != s.OptionsCount {
		t.Fatalf("card has %d options, want %d", len(card.Options), s.OptionsCount)
	}

	opt := map[string]any{"cardId": card.ID, "optionId": card.Options[0].ID}
	rec := f.do(t, "POST", "/api/card/answer", opt)
	var res quiz.AnswerResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != 200 || res.CorrectOptionID == 0 {
		t.Fatalf("answer = %d %s", rec.Code, rec.Body)
	}
	if rec := f.do(t, "POST", "/api/card/answer", opt); rec.Code != http.StatusConflict {
		t.Fatalf("second answer = %d, want 409", rec.Code)
	}
	if rec := f.do(t, "POST", "/api/card/close", map[string]any{"cardId": card.ID, "reason": "answered"}); rec.Code != http.StatusNoContent {
		t.Fatalf("close = %d %s", rec.Code, rec.Body)
	}
	if f.view.hidden != 1 || f.api.Ctrl.Status().CardVisible {
		t.Fatal("card not hidden")
	}
	// One cycle_id follows the card from show to close; no words in the log.
	for _, msg := range []string{"card shown", "card answered", "card closed"} {
		if recs := f.logLines(t, msg); len(recs) != 1 || recs[0]["cycle_id"] != float64(1) {
			t.Errorf("%q log = %v, want one record with cycle_id 1", msg, recs)
		}
	}
	if strings.Contains(f.logs.String(), card.Prompt) {
		t.Errorf("log contains the prompt %q", card.Prompt)
	}
	if recs := f.logLines(t, "api request"); len(recs) < 2 || recs[0]["path"] != "/api/card/answer" || recs[0]["status"] != float64(200) {
		t.Errorf("api request logs = %v", recs)
	}
	sum, _ := f.st.Summary(context.Background(), quiz.Pair{Target: s.TargetLang, Source: s.SourceLang})
	if sum.Answered != 1 {
		t.Errorf("answered = %d, want 1", sum.Answered)
	}
	v, err := f.api.view(context.Background(), f.api.Ctrl.Settings())
	if err != nil {
		t.Fatal(err)
	}
	today := v.Stats.Days[len(v.Stats.Days)-1]
	if len(v.Stats.Days) != statsDays || today.Correct+today.Wrong != 1 || today.Unanswered != 0 || v.Stats.Streak != 1 {
		t.Errorf("stats = %+v, want today's answer and a 1-day streak", v.Stats)
	}

	// A card closed with Esc shows up as unanswered, not as an answer.
	if err := f.api.Ctrl.ShowNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Ctrl.Close(context.Background(), "", ReasonEsc); err != nil {
		t.Fatal(err)
	}
	if v, err = f.api.view(context.Background(), f.api.Ctrl.Settings()); err != nil {
		t.Fatal(err)
	}
	today = v.Stats.Days[len(v.Stats.Days)-1]
	if today.Correct+today.Wrong != 1 || today.Unanswered != 1 || v.Stats.Streak != 1 {
		t.Errorf("stats after Esc = %+v, want 1 answer and 1 unanswered card today", v.Stats)
	}

	// Per word and per deck: two cards shown, one answered, one closed.
	var shown, answered, unanswered, seen int
	for _, w := range v.WordStats {
		shown += w.Shown
		answered += w.Correct + w.Wrong
		unanswered += w.Unanswered
		if w.Shown > 0 {
			seen++
		}
	}
	if len(v.WordStats) != v.Summary.Ready || shown != 2 || answered != 1 || unanswered != 1 || seen == 0 {
		t.Errorf("word stats: %d words (ready %d), shown %d, answered %d, unanswered %d, seen %d; want shown 2, answered 1, unanswered 1",
			len(v.WordStats), v.Summary.Ready, shown, answered, unanswered, seen)
	}
	var deckWords, deckShown, deckSeen int
	for _, d := range v.DeckStats {
		deckWords += d.Words
		deckShown += d.Shown
		deckSeen += d.Seen
	}
	if len(v.DeckStats) != len(v.Decks) || deckWords != len(v.WordStats) || deckShown != 2 || deckSeen != seen {
		t.Errorf("deck stats = %+v, want %d decks with %d words, 2 shown, %d seen", v.DeckStats, len(v.Decks), len(v.WordStats), seen)
	}
}

func TestAPISwitchLanguagePair(t *testing.T) {
	f := newAPIFixture(t)
	ctx := context.Background()
	s := f.api.Ctrl.Settings()
	s.DevMode = true
	deUk := quiz.Pair{Target: s.TargetLang, Source: s.SourceLang}
	f.failFirst(t) // a failed word in the starting pair

	s.SourceLang = "en"
	rec := f.do(t, "PUT", "/api/settings", s)
	var v settingsView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	deEn := quiz.Pair{Target: s.TargetLang, Source: "en"}
	if v.Summary.Ready == 0 || v.Summary.Ready != v.PairCounts["de:en"] || len(v.Failed) != 0 {
		t.Fatalf("view after switch: ready %d, pairCounts %v, failed %d", v.Summary.Ready, v.PairCounts["de:en"], len(v.Failed))
	}

	if err := f.api.Ctrl.ShowNow(ctx); err != nil {
		t.Fatal(err)
	}
	card := f.view.shown[len(f.view.shown)-1]
	if card.Pair != deEn {
		t.Fatalf("card pair = %+v, want %+v right after the switch", card.Pair, deEn)
	}
	if _, err := f.api.Ctrl.Answer(ctx, card.ID, card.Options[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Ctrl.Close(ctx, card.ID, ReasonAnswered); err != nil {
		t.Fatal(err)
	}

	sumEn, _ := f.st.Summary(ctx, deEn)
	sumUk, _ := f.st.Summary(ctx, deUk)
	if sumEn.Correct+sumEn.Wrong != 1 || sumUk.Wrong != 1 || sumUk.Correct != 0 || sumUk.Failed != 1 {
		t.Fatalf("progress de→en %+v, de→uk %+v; want them kept apart", sumEn, sumUk)
	}
}

func TestAPICalendarImport(t *testing.T) {
	f := newAPIFixture(t)
	cal := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n" +
		"DTSTART:20261221T120000Z\r\nDTEND:20261221T130000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/calendar/import", strings.NewReader(cal)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"events":1`) {
		t.Fatalf("import = %d %s", rec.Code, rec.Body)
	}
	v, err := f.api.view(context.Background(), f.api.Ctrl.Settings())
	if err != nil || v.CalendarEvents != 1 {
		t.Fatalf("view calendarEvents = %d, %v; want 1", v.CalendarEvents, err)
	}
	w, ok := f.api.Ctrl.NextWake()
	if !ok {
		t.Fatal("nothing planned after import")
	}
	if w.Before(time.Date(2026, 12, 21, 13, 10, 0, 0, time.UTC)) || w.After(time.Date(2026, 12, 21, 13, 20, 0, 0, time.UTC)) {
		t.Errorf("next card = %v, want 13:10–13:20 after the event", w)
	}

	rec = httptest.NewRecorder()
	f.h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/calendar/import", strings.NewReader("not a calendar")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid import = %d, want 400", rec.Code)
	}
	if events, _ := f.st.CalendarEvents(context.Background()); len(events) != 1 {
		t.Fatalf("events after invalid import = %d, want 1", len(events))
	}
}

// failFirst puts the first concept of the active pair into the failed list.
func (f *apiFixture) failFirst(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	s := f.api.Ctrl.Settings()
	pair := quiz.Pair{Target: s.TargetLang, Source: s.SourceLang}
	cands, err := f.st.Candidates(ctx, pair, quiz.ModeTranslate)
	if err != nil || len(cands) == 0 {
		t.Fatalf("Candidates = %d, %v", len(cands), err)
	}
	now := f.api.Ctrl.Now()
	err = f.st.RecordOutcome(ctx, quiz.Outcome{
		ConceptID: cands[0].ID, Pair: pair, Mode: quiz.ModeTranslate, Result: quiz.ResultWrong,
		ShownAt: now, ClosedAt: now, NewAnsweredSeq: 1, FailedAction: quiz.FailedUpsert,
		Failed: quiz.FailedEntry{ConceptID: cands[0].ID, DueSeq: 6, AddedAt: now},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAPIClearFailed(t *testing.T) {
	f := newAPIFixture(t)
	f.failFirst(t)
	if v, _ := f.api.view(context.Background(), f.api.Ctrl.Settings()); len(v.Failed) != 1 {
		t.Fatalf("failed list before = %d, want 1", len(v.Failed))
	}
	rec := f.do(t, "DELETE", "/api/failed", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"removed":1`) {
		t.Fatalf("DELETE /api/failed = %d %s", rec.Code, rec.Body)
	}
	if v, _ := f.api.view(context.Background(), f.api.Ctrl.Settings()); len(v.Failed) != 0 {
		t.Fatalf("failed list after = %d, want 0", len(v.Failed))
	}
}

func TestAPIDeleteDeck(t *testing.T) {
	f := newAPIFixture(t)
	ctx := context.Background()
	v, err := f.api.view(ctx, f.api.Ctrl.Settings())
	if err != nil || len(v.Decks) == 0 {
		t.Fatalf("view decks = %+v, %v", v.Decks, err)
	}
	// A card is on screen while its deck goes away.
	s := f.api.Ctrl.Settings()
	s.DevMode = true
	if err := f.api.Ctrl.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	// One card answered first: it counts for the streak.
	if err := f.api.Ctrl.ShowNow(ctx); err != nil {
		t.Fatal(err)
	}
	first, _ := f.api.Ctrl.VisibleCard()
	if first == nil {
		t.Fatal("no card shown")
	}
	if _, err := f.api.Ctrl.Answer(ctx, first.ID, first.Options[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Ctrl.Close(ctx, first.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Ctrl.ShowNow(ctx); err != nil {
		t.Fatal(err)
	}
	card, _ := f.api.Ctrl.VisibleCard()
	if card == nil {
		t.Fatal("no card shown")
	}
	hiddenBefore := f.view.hidden
	for _, d := range v.Decks {
		path := "/api/decks/" + strconv.FormatInt(d.ID, 10)
		if rec := f.do(t, "DELETE", path, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), d.Name) {
			t.Fatalf("DELETE %s = %d %s", path, rec.Code, rec.Body)
		}
		if rec := f.do(t, "DELETE", path, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("second DELETE %s = %d, want 404", path, rec.Code)
		}
	}
	if rec := f.do(t, "DELETE", "/api/decks/abc", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("DELETE /api/decks/abc = %d, want 400", rec.Code)
	}
	if c, _ := f.api.Ctrl.VisibleCard(); c != nil || f.view.hidden != hiddenBefore+1 {
		t.Fatalf("after deleting its deck: visible card %v, hidden %d times; want hidden once", c, f.view.hidden-hiddenBefore)
	}
	if _, err := f.api.Ctrl.Answer(ctx, card.ID, card.Options[0].ID); !errors.Is(err, ErrNoVisibleCard) {
		t.Fatalf("Answer on the dropped card = %v, want ErrNoVisibleCard", err)
	}
	if v, _ := f.api.view(ctx, f.api.Ctrl.Settings()); len(v.Decks) != 0 || len(v.Words) != 0 {
		t.Fatalf("after deleting all: %d decks, %d words", len(v.Decks), len(v.Words))
	}
	// The answer given before stays in the streak (answer_history).
	if v, _ := f.api.view(ctx, f.api.Ctrl.Settings()); v.Stats.Streak != 1 || v.Stats.BestStreak != 1 {
		t.Fatalf("streak after deleting all decks = %d (best %d), want 1", v.Stats.Streak, v.Stats.BestStreak)
	}
	// An emptied database is not seeded again on the next start.
	if n, err := SeedStarterDecks(ctx, f.st, assets.Decks, f.api.Ctrl.Now()); err != nil || n != 0 {
		t.Fatalf("SeedStarterDecks after deleting all decks = %d, %v; want 0", n, err)
	}
}

func TestAPIImportDeck(t *testing.T) {
	f := newAPIFixture(t)
	post := func(name, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/decks/import?name="+url.QueryEscape(name), strings.NewReader(body))
		f.h.ServeHTTP(rec, req)
		return rec
	}
	csv := "de;uk;en\nder Mond;місяць;moon\ndie Sonne;сонце;sun\n"
	rec := post("Himmel & Erde", csv)
	var res importResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("import = %d %s", rec.Code, rec.Body)
	}
	if res.Deck != "Himmel & Erde" || res.Created != 2 || res.Updated != 0 || strings.Join(res.Languages, ",") != "de,uk,en" {
		t.Fatalf("import result = %+v", res)
	}
	if rec := post("Himmel & Erde", csv); !strings.Contains(rec.Body.String(), `"created":0,"updated":2`) {
		t.Fatalf("second import = %d %s, want 2 updated", rec.Code, rec.Body)
	}
	v, _ := f.api.view(context.Background(), f.api.Ctrl.Settings())
	found := false
	for _, d := range v.Decks {
		found = found || (d.Name == "Himmel & Erde" && d.Concepts == 2)
	}
	if !found {
		t.Fatalf("decks after import = %+v", v.Decks)
	}

	for name, tc := range map[string]struct{ name, body string }{
		"no name":       {"", csv},
		"no entries":    {"leer", "de,uk\n"},
		"duplicate key": {"doppelt", "de,uk\nder Mond,a\nder Mond,b\n"},
	} {
		if rec := post(tc.name, tc.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: import = %d %s, want 400", name, rec.Code, rec.Body)
		}
	}
}

func TestAPIActions(t *testing.T) {
	f := newAPIFixture(t)
	called := false
	f.api.Actions = map[string]func() (any, error){
		"reveal-db": func() (any, error) { called = true; return nil, nil },
		"status":    func() (any, error) { return map[string]string{"ok": "1"}, nil },
	}
	if rec := f.do(t, "POST", "/api/action/reveal-db", nil); rec.Code != http.StatusNoContent || !called {
		t.Fatalf("action = %d, called %v", rec.Code, called)
	}
	if rec := f.do(t, "POST", "/api/action/status", nil); rec.Code != http.StatusOK || rec.Body.String() != "{\"ok\":\"1\"}\n" {
		t.Fatalf("status action = %d %q", rec.Code, rec.Body.String())
	}
	if rec := f.do(t, "POST", "/api/action/nope", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown action = %d, want 404", rec.Code)
	}
}
