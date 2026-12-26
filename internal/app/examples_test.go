package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"glosspop/internal/store"
	"glosspop/internal/verben"
)

func TestCardExamples(t *testing.T) {
	exs := []store.Example{
		{Lang: "de", Text: "ohne Niveau", Translations: map[string]string{"en": "no level"}},
		{Lang: "de", Text: "C1-Satz", CEFRLevel: "C1", Translations: map[string]string{"uk": "речення C1", "en": "C1 sentence"}},
		{Lang: "de", Text: "A2-Satz", CEFRLevel: "A2", Source: ExampleSourceVerben, Translations: map[string]string{}},
		{Lang: "de", Text: "B1-Satz", CEFRLevel: "B1", Translations: map[string]string{"uk": "речення B1"}},
	}
	got, sourced := CardExamples(exs, "uk")
	want := []CardExample{
		{Text: "A2-Satz", CEFRLevel: "A2"},
		{Text: "B1-Satz", CEFRLevel: "B1", Translation: "речення B1", TranslationLang: "uk"},
		{Text: "C1-Satz", CEFRLevel: "C1", Translation: "речення C1", TranslationLang: "uk"},
	}
	if !reflect.DeepEqual(got, want) || !sourced {
		t.Errorf("CardExamples = %#v, %v\nwant %#v, true", got, sourced, want)
	}
	// Without a level the stored order stays; English stands in for a
	// missing translation into the source language.
	got, sourced = CardExamples(exs[:1], "uk")
	if len(got) != 1 || got[0].Translation != "no level" || got[0].TranslationLang != "en" || sourced {
		t.Errorf("fallback = %#v, %v", got, sourced)
	}
	if got, _ := CardExamples(nil, "uk"); got == nil || len(got) != 0 {
		t.Errorf("no sentences = %#v, want empty", got)
	}
}

func TestPickExamples(t *testing.T) {
	ex := func(texts ...string) []verben.Example {
		out := []verben.Example{}
		for _, s := range texts {
			out = append(out, verben.Example{Text: s})
		}
		return out
	}
	texts := func(exs []verben.Example) []string {
		out := []string{}
		for _, e := range exs {
			out = append(out, e.Text)
		}
		return out
	}
	tests := []struct {
		in   []verben.Example
		n    int
		want []string
	}{
		{ex("dddd", "a", "ccc", "bb", "eeeee"), 3, []string{"a", "ccc", "eeeee"}},
		{ex("dddd", "a", "ccc", "bb", "eeeee", "ffffff", "ggggggg"), 3, []string{"a", "dddd", "ggggggg"}},
		{ex("bb", "a"), 3, []string{"a", "bb"}},
		{ex("bb", "a", "ccc"), 1, []string{"a"}},
		{ex("a"), 0, []string{}},
		{nil, 3, []string{}},
	}
	for _, tt := range tests {
		if got := texts(PickExamples(tt.in, tt.n)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("PickExamples(%v, %d) = %q, want %q", texts(tt.in), tt.n, got, tt.want)
		}
	}
}

func TestAPIConceptExamples(t *testing.T) {
	f := newAPIFixture(t)
	body := map[string]any{
		"terms": map[string]string{"de": "warten", "uk": "чекати"},
		"examples": []map[string]any{
			{"text": "  Ich   warte vorne. ", "cefrLevel": "a1", "source": "verben.de",
				"translations": map[string]string{"en": "I'm waiting out front.", "uk": "Я чекаю попереду."}},
			{"text": "Wir warten.", "translations": map[string]string{"uk": " "}},
		},
	}
	rec := f.do(t, "POST", "/api/concepts", body)
	var c store.Concept
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if len(c.Examples) != 2 || c.Examples[0].Text != "Ich warte vorne." || c.Examples[0].CEFRLevel != "A1" ||
		c.Examples[0].Lang != "de" || c.Examples[0].Translations["uk"] != "Я чекаю попереду." || len(c.Examples[1].Translations) != 0 {
		t.Fatalf("created examples = %#v", c.Examples)
	}
	path := "/api/concepts/" + strconv.FormatInt(c.ID, 10)

	// Without "examples" an update keeps them; an empty list removes them.
	rec = f.do(t, "PUT", path, map[string]any{"terms": map[string]string{"de": "warten", "uk": "чекати, очікувати"}})
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || len(c.Examples) != 2 {
		t.Fatalf("PUT without examples = %d %s", rec.Code, rec.Body)
	}
	rec = f.do(t, "PUT", path, map[string]any{"terms": map[string]string{"de": "warten", "uk": "чекати"}, "examples": []any{}})
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || len(c.Examples) != 0 {
		t.Fatalf("PUT with no examples = %d %s", rec.Code, rec.Body)
	}

	many := make([]map[string]any, MaxExamples+1)
	for i := range many {
		many[i] = map[string]any{"text": "Satz."}
	}
	for name, exs := range map[string]any{
		"empty sentence":   []map[string]any{{"text": "  "}},
		"too long":         []map[string]any{{"text": strings.Repeat("a", maxExampleRunes+1)}},
		"bad level":        []map[string]any{{"text": "Satz.", "cefrLevel": "D1"}},
		"bad language":     []map[string]any{{"text": "Satz.", "translations": map[string]string{"xx1": "a"}}},
		"long translation": []map[string]any{{"text": "Satz.", "translations": map[string]string{"uk": strings.Repeat("a", maxExampleRunes+1)}}},
		"too many":         many,
	} {
		rec := f.do(t, "PUT", path, map[string]any{"terms": map[string]string{"de": "warten", "uk": "чекати"}, "examples": exs})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: PUT = %d %s, want 400", name, rec.Code, rec.Body)
		}
	}
}

// setExamples gives a concept example sentences in German.
func (f *apiFixture) setExamples(t *testing.T, id int64, exs []store.Example) {
	t.Helper()
	ctx := context.Background()
	c, err := f.st.Concept(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	err = f.st.UpdateConcept(ctx, id, store.ConceptInput{
		Terms: map[string][]string{}, POS: c.POS, Category: c.Category, CEFRLevel: c.CEFRLevel,
		ExampleLang: "de", Examples: exs,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAPICardExamplesAndHold(t *testing.T) {
	f := newAPIFixture(t)
	ctx := context.Background()
	s := f.api.Ctrl.Settings()
	s.DevMode = true
	if err := f.api.Ctrl.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Ctrl.ShowNow(ctx); err != nil {
		t.Fatal(err)
	}
	card := f.view.shown[0]
	// Every option gets sentences: whichever is correct has some.
	for _, o := range card.Options {
		f.setExamples(t, o.ID, []store.Example{
			{Text: "Satz B1.", CEFRLevel: "B1", Translations: map[string]string{s.SourceLang: "B1"}},
			{Text: "Satz A1.", CEFRLevel: "A1", Source: ExampleSourceVerben, Translations: map[string]string{"en": "A1"}},
		})
	}

	hold := map[string]any{"cardId": card.ID}
	if rec := f.do(t, "POST", "/api/card/hold", hold); rec.Code != http.StatusConflict {
		t.Fatalf("hold before the answer = %d, want 409", rec.Code)
	}

	rec := f.do(t, "POST", "/api/card/answer", map[string]any{"cardId": card.ID, "optionId": card.Options[0].ID})
	var res answerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("answer = %d %s", rec.Code, rec.Body)
	}
	want := []CardExample{
		{Text: "Satz A1.", CEFRLevel: "A1", Translation: "A1", TranslationLang: "en"},
		{Text: "Satz B1.", CEFRLevel: "B1", Translation: "B1", TranslationLang: s.SourceLang},
	}
	if !reflect.DeepEqual(res.Examples, want) || res.ExampleSource != ExampleSourceVerben || res.CorrectOptionID == 0 {
		t.Fatalf("answer response = %+v", res)
	}
	if strings.Contains(f.logs.String(), "Satz A1.") {
		t.Error("the log contains an example sentence")
	}

	// Held, the card outlives the usual close deadline …
	if rec := f.do(t, "POST", "/api/card/hold", hold); rec.Code != http.StatusNoContent {
		t.Fatalf("hold = %d %s", rec.Code, rec.Body)
	}
	clock := f.api.Ctrl.clock.(*fakeClock)
	clock.Add(time.Duration(s.CardTimeoutSeconds)*time.Second + time.Minute)
	f.api.Ctrl.Tick(ctx)
	if !f.api.Ctrl.Status().CardVisible {
		t.Fatal("held card closed after the usual deadline")
	}
	// … until HoldTime is over.
	clock.Add(HoldTime)
	f.api.Ctrl.Tick(ctx)
	if f.api.Ctrl.Status().CardVisible {
		t.Fatal("held card still open after HoldTime")
	}
	if rec := f.do(t, "POST", "/api/card/hold", hold); rec.Code != http.StatusConflict {
		t.Fatalf("hold of a closed card = %d, want 409", rec.Code)
	}
}

func TestAPIAnswerWithoutExamples(t *testing.T) {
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
	// The starter words have sentences: remove them from every option (one
	// of them is the answered word).
	for _, o := range card.Options {
		if err := f.st.UpdateConcept(context.Background(), o.ID, store.ConceptInput{
			Terms: map[string][]string{}, ExampleLang: card.Pair.Target}); err != nil {
			t.Fatal(err)
		}
	}
	rec := f.do(t, "POST", "/api/card/answer", map[string]any{"cardId": card.ID, "optionId": card.Options[0].ID})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"examples":[]`) || strings.Contains(rec.Body.String(), "exampleSource") {
		t.Fatalf("answer = %d %s, want an empty examples list", rec.Code, rec.Body)
	}
}

func TestLookupWordSuggestsExamples(t *testing.T) {
	f := newAPIFixture(t)
	exs := []verben.Example{}
	for _, s := range []string{"Ich warte auf den Bus am Bahnhof.", "Ich warte.", "Ich warte vorne.", "Wir warten auf dich.", "Tom wartet."} {
		exs = append(exs, verben.Example{Text: s, Translations: map[string]string{"en": "x"}})
	}
	f.api.Verbs = &fakeVerbs{entry: verben.Entry{Word: "warten", POS: verben.KindVerb, CEFRLevel: "A1", Examples: exs}}
	f.enableVerbLookup(t)
	rec := f.do(t, "GET", "/api/words/lookup?word="+url.QueryEscape("warten"), nil)
	var got verbLookupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("lookup = %d %s", rec.Code, rec.Body)
	}
	var texts []string
	for _, e := range got.Examples {
		texts = append(texts, e.Text)
	}
	if want := []string{"Ich warte.", "Ich warte vorne.", "Ich warte auf den Bus am Bahnhof."}; !reflect.DeepEqual(texts, want) {
		t.Errorf("suggested examples = %q, want %q", texts, want)
	}
}
