package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"glosspop/internal/quiz"
	"glosspop/internal/store"
	"glosspop/internal/verben"
)

type fakeVerbs struct {
	calls int
	word  string // the last word given to LookupWord
	entry verben.Entry
	err   error
}

func (f *fakeVerbs) LookupWord(_ context.Context, word string) (verben.Entry, error) {
	f.calls++
	f.word = word
	if f.err != nil {
		return verben.Entry{}, f.err
	}
	return f.entry, nil
}

func (f *fakeVerbs) Lookup(_ context.Context, verb string) (verben.Entry, error) {
	f.calls++
	if f.err != nil {
		return verben.Entry{}, f.err
	}
	e := f.entry
	e.Verb = verb
	return e, nil
}

func (f *apiFixture) enableVerbLookup(t *testing.T) {
	t.Helper()
	s := f.api.Ctrl.Settings()
	s.VerbLookup = true
	if rec := f.do(t, "PUT", "/api/settings", s); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
}

func (f *apiFixture) words(t *testing.T, source string) []store.Word {
	t.Helper()
	words, err := f.st.Words(context.Background(), quiz.Pair{Target: "de", Source: source})
	if err != nil {
		t.Fatal(err)
	}
	return words
}

func hasWord(words []store.Word, target, source string) bool {
	return slices.ContainsFunc(words, func(w store.Word) bool {
		return w.Target == target && w.Source == source && w.POS == "verb"
	})
}

func TestVerbPhrase(t *testing.T) {
	tests := []struct {
		verb      string
		reflexive bool
		prep, cas string
		want      string
	}{
		{"warten", false, "auf", "A", "warten auf (+Akk.)"},
		{"freuen", true, "über", "A", "sich freuen über (+Akk.)"},
		{"helfen", false, "bei", "D", "helfen bei (+Dat.)"},
		{"warten", false, "", "", "warten"},
		{"warten", false, "auf", "", "warten auf"},
	}
	for _, tt := range tests {
		if got := VerbPhrase(tt.verb, tt.reflexive, tt.prep, tt.cas); got != tt.want {
			t.Errorf("VerbPhrase(%q, %v, %q, %q) = %q, want %q", tt.verb, tt.reflexive, tt.prep, tt.cas, got, tt.want)
		}
	}
}

func TestLookupVerbNeedsSetting(t *testing.T) {
	f := newAPIFixture(t)
	fake := &fakeVerbs{entry: verben.Entry{CEFRLevel: "A1"}}
	f.api.Verbs = fake

	if rec := f.do(t, "GET", "/api/verbs/lookup?verb=warten", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("lookup with setting off = %d, want 403", rec.Code)
	}
	if fake.calls != 0 {
		t.Fatal("lookup went online although verb_lookup is off")
	}

	f.enableVerbLookup(t)
	rec := f.do(t, "GET", "/api/verbs/lookup?verb=warten", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("lookup = %d %s", rec.Code, rec.Body)
	}
	var got verbLookupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Verb != "warten" || got.CEFRLevel != "A1" || got.Attribution != verben.Attribution {
		t.Errorf("response = %+v", got)
	}
}

func TestLookupVerbErrors(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{fmt.Errorf("x: %w", verben.ErrNotFound), http.StatusNotFound},
		{fmt.Errorf("x: %w", verben.ErrInvalidVerb), http.StatusBadRequest},
		{fmt.Errorf("network down"), http.StatusBadGateway},
		// As verben reports them: the verb is quoted, the URL contains it.
		{fmt.Errorf("lookup %q: %s", "sichverlieben", "503 Service Unavailable"), http.StatusBadGateway},
		{fmt.Errorf("lookup %q: %w", "sichverlieben", &url.Error{Op: "Get", URL: "https://www.verben.de/verben/sichverlieben.htm", Err: errors.New("i/o timeout")}), http.StatusBadGateway},
	}
	f := newAPIFixture(t)
	f.enableVerbLookup(t)
	var logs bytes.Buffer
	f.api.Log = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	for _, tt := range tests {
		f.api.Verbs = &fakeVerbs{err: tt.err}
		if rec := f.do(t, "GET", "/api/verbs/lookup?verb=sichverlieben", nil); rec.Code != tt.want {
			t.Errorf("%v: status %d, want %d", tt.err, rec.Code, tt.want)
		}
	}
	f.api.Verbs = &fakeVerbs{}
	if rec := f.do(t, "GET", "/api/verbs/lookup?verb=sichverlieben", nil); rec.Code != http.StatusOK {
		t.Errorf("lookup: status %d, want 200", rec.Code)
	}
	if strings.Contains(logs.String(), "verlieben") {
		t.Errorf("the log contains the typed verb:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), "503 Service Unavailable") || !strings.Contains(logs.String(), "i/o timeout") {
		t.Errorf("the log lost the cause of the failed lookups:\n%s", logs.String())
	}
	f.api.Verbs = nil
	if rec := f.do(t, "GET", "/api/verbs/lookup?verb=x", nil); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("no lookup: status %d, want 503", rec.Code)
	}
}

func TestAddVerb(t *testing.T) {
	f := newAPIFixture(t)
	req := addVerbRequest{
		Verb:      "sich freuen",
		CEFRLevel: "a1",
		Items: []addItem{
			{Preposition: "über", Case: "A", Translations: map[string]string{"uk": "радіти з, тішитися з", "en": "to be happy about"}},
			{Preposition: "auf", Case: "A", Translations: map[string]string{"uk": "чекати з нетерпінням"}},
		},
	}
	rec := f.do(t, "POST", "/api/verbs", req)
	var res map[string]int
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusOK || res["created"] != 2 || res["updated"] != 0 {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if uk := f.words(t, "uk"); !hasWord(uk, "sich freuen über (+Akk.)", "радіти з") || !hasWord(uk, "sich freuen auf (+Akk.)", "чекати з нетерпінням") {
		t.Fatalf("added words missing: %+v", uk)
	}
	if !hasWord(f.words(t, "en"), "sich freuen über (+Akk.)", "to be happy about") {
		t.Error("English translation missing")
	}

	// Adding again updates the concept and keeps the English words.
	req.Items = []addItem{{Preposition: "über", Case: "A", Translations: map[string]string{"uk": "радіти"}}}
	rec = f.do(t, "POST", "/api/verbs", req)
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res["created"] != 0 || res["updated"] != 1 {
		t.Fatalf("second POST = %d %s", rec.Code, rec.Body)
	}
	if !hasWord(f.words(t, "uk"), "sich freuen über (+Akk.)", "радіти") {
		t.Error("Ukrainian translation not updated")
	}
	if !hasWord(f.words(t, "en"), "sich freuen über (+Akk.)", "to be happy about") {
		t.Error("update without English removed the English translation")
	}

	cats, err := f.st.Categories(context.Background())
	if err != nil || !slices.Contains(cats, "verb") {
		t.Errorf("categories = %v, %v; want verb (pos fallback)", cats, err)
	}
}

func TestAddVerbRejectsInvalid(t *testing.T) {
	ok := map[string]string{"uk": "чекати"}
	tests := []struct {
		name string
		req  addVerbRequest
	}{
		{"phrase as verb", addVerbRequest{Verb: "warten auf", Items: []addItem{{Translations: ok}}}},
		{"no items", addVerbRequest{Verb: "warten"}},
		{"no translation", addVerbRequest{Verb: "warten", Items: []addItem{{Preposition: "auf", Case: "A", Translations: map[string]string{"uk": " , "}}}}},
		{"bad case", addVerbRequest{Verb: "warten", Items: []addItem{{Preposition: "auf", Case: "X", Translations: ok}}}},
		{"two-word preposition", addVerbRequest{Verb: "warten", Items: []addItem{{Preposition: "auf dem", Translations: ok}}}},
		{"duplicate", addVerbRequest{Verb: "warten", Items: []addItem{{Preposition: "auf", Case: "A", Translations: ok}, {Preposition: "Auf", Case: "A", Translations: ok}}}},
		{"bad level", addVerbRequest{Verb: "warten", CEFRLevel: "D1", Items: []addItem{{Translations: ok}}}},
		{"de as translation", addVerbRequest{Verb: "warten", Items: []addItem{{Translations: map[string]string{"de": "harren"}}}}},
		{"bad language", addVerbRequest{Verb: "warten", Items: []addItem{{Translations: map[string]string{"UKR": "чекати"}}}}},
	}
	f := newAPIFixture(t)
	for _, tt := range tests {
		if rec := f.do(t, "POST", "/api/verbs", tt.req); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400 (%s)", tt.name, rec.Code, rec.Body)
		}
	}
}

func TestGermanTerm(t *testing.T) {
	tests := []struct {
		e    verben.Entry
		want string
	}{
		{verben.Entry{Word: "Haus", POS: verben.KindNoun, Article: "das"}, "das Haus"},
		{verben.Entry{Word: "Leute", POS: verben.KindNoun}, "Leute"},
		{verben.Entry{Word: "freuen", POS: verben.KindVerb, Reflexive: true}, "sich freuen"},
		{verben.Entry{Word: "warten", POS: verben.KindVerb}, "warten"},
		{verben.Entry{Word: "schnell", POS: verben.KindAdjective}, "schnell"},
	}
	for _, tt := range tests {
		if got := GermanTerm(tt.e); got != tt.want {
			t.Errorf("GermanTerm(%+v) = %q, want %q", tt.e, got, tt.want)
		}
	}
}

func TestLookupWord(t *testing.T) {
	f := newAPIFixture(t)
	fake := &fakeVerbs{entry: verben.Entry{
		Word: "Haus", POS: verben.KindNoun, Article: "das", CEFRLevel: "A1",
		Translations: map[string][]string{"uk": {"будинок", "дім"}},
	}}
	f.api.Verbs = fake
	var logs bytes.Buffer
	f.api.Log = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	if rec := f.do(t, "GET", "/api/words/lookup?word=Haus", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("lookup with setting off = %d, want 403", rec.Code)
	}
	if fake.calls != 0 {
		t.Fatal("lookup went online although verb_lookup is off")
	}

	f.enableVerbLookup(t)
	rec := f.do(t, "GET", "/api/words/lookup?word="+url.QueryEscape("das Haus"), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("lookup = %d %s", rec.Code, rec.Body)
	}
	var got verbLookupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if fake.word != "das Haus" || got.Term != "das Haus" || got.POS != verben.KindNoun || got.CEFRLevel != "A1" ||
		got.Attribution != verben.Attribution || len(got.Translations["uk"]) != 2 {
		t.Errorf("asked %q, response = %+v", fake.word, got)
	}
	if strings.Contains(logs.String(), "Haus") {
		t.Errorf("the log contains the typed word:\n%s", logs.String())
	}

	for _, tt := range []struct {
		err  error
		want int
	}{
		{fmt.Errorf("x: %w", verben.ErrNotFound), http.StatusNotFound},
		{fmt.Errorf("x: %w", verben.ErrInvalidWord), http.StatusBadRequest},
		{fmt.Errorf("network down"), http.StatusBadGateway},
	} {
		f.api.Verbs = &fakeVerbs{err: tt.err}
		if rec := f.do(t, "GET", "/api/words/lookup?word=x", nil); rec.Code != tt.want {
			t.Errorf("%v: status %d, want %d", tt.err, rec.Code, tt.want)
		}
	}
}
