package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"glosspop/internal/quiz"
	"glosspop/internal/settings"
	"glosspop/internal/store"
)

// With hints on every card, a starter word shows its sentence and the English
// words under the options; a wrong answer says what the chosen word means.
func TestAPICardHints(t *testing.T) {
	f := newAPIFixture(t)
	ctx := context.Background()
	s := f.api.Ctrl.Settings()
	s.DevMode, s.Hints, s.HintLang = true, settings.HintsAlways, "en"
	if err := f.api.Ctrl.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	if err := f.api.Ctrl.ShowNow(ctx); err != nil {
		t.Fatal(err)
	}
	card := f.view.shown[len(f.view.shown)-1]
	if card.Context == nil || card.Context.Before+card.Context.Word+card.Context.After == "" || !card.Explain {
		t.Fatalf("card context = %+v, explain = %v", card.Context, card.Explain)
	}
	for _, o := range card.Options {
		if o.Hint == "" {
			t.Fatalf("option %d has no English hint: %+v", o.ID, card.Options)
		}
	}

	// Find a wrong option: the correct one is only known after answering, so
	// ask the store which option has the prompt as its German word.
	var wrong int64
	for _, o := range card.Options {
		c, err := f.st.Concept(ctx, o.ID)
		if err != nil {
			t.Fatal(err)
		}
		if c.Terms[s.TargetLang][0] != card.Prompt {
			wrong = o.ID
			break
		}
	}
	rec := f.do(t, "POST", "/api/card/answer", map[string]any{"cardId": card.ID, "optionId": wrong})
	var res answerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("answer = %d %s", rec.Code, rec.Body)
	}
	chosen, _ := f.st.Concept(ctx, wrong)
	if res.Correct || res.ChosenMeaning != chosen.Terms[s.TargetLang][0] || len(res.CorrectTerms) == 0 || res.CorrectHint == "" {
		t.Fatalf("answer response = %+v", res.AnswerResult)
	}
}

func TestAPIUnclearAndNotes(t *testing.T) {
	f := newAPIFixture(t)
	ctx := context.Background()
	s := f.api.Ctrl.Settings()
	words, err := f.st.Words(ctx, quiz.Pair{Target: s.TargetLang, Source: s.SourceLang})
	if err != nil || len(words) == 0 {
		t.Fatalf("Words() = %v, %v", words, err)
	}
	id := words[0].ID
	path := "/api/concepts/" + strconv.FormatInt(id, 10)

	if rec := f.do(t, "PUT", path+"/unclear", map[string]any{"unclear": true}); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT unclear = %d %s", rec.Code, rec.Body)
	}
	if c, _ := f.st.Concept(ctx, id); !c.Unclear {
		t.Fatal("concept not marked unclear")
	}
	if rec := f.do(t, "PUT", "/api/concepts/99999/unclear", map[string]any{"unclear": true}); rec.Code != http.StatusNotFound {
		t.Fatalf("PUT unclear (unknown) = %d, want 404", rec.Code)
	}

	// The term sheet sets a gloss and removes the mark in one save.
	c, _ := f.st.Concept(ctx, id)
	rec := f.do(t, "PUT", path, map[string]any{
		"terms":   map[string]string{s.TargetLang: words[0].Target, s.SourceLang: words[0].Source},
		"notes":   map[string]string{s.SourceLang: "  коротке   пояснення "},
		"unclear": false, "pos": c.POS, "category": c.Category, "cefrLevel": c.CEFRLevel,
	})
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	if c.Unclear || c.Notes[s.SourceLang] != "коротке пояснення" {
		t.Fatalf("after save: unclear %v notes %v", c.Unclear, c.Notes)
	}
	long := map[string]any{
		"terms": map[string]string{s.TargetLang: words[0].Target, s.SourceLang: words[0].Source},
		"notes": map[string]string{s.SourceLang: strings.Repeat("я", 121)},
	}
	if rec := f.do(t, "PUT", path, long); rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT with a long note = %d, want 400", rec.Code)
	}
	var v struct {
		Words []store.Word `json:"words"`
	}
	rec = f.do(t, "GET", "/api/settings", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	for _, w := range v.Words {
		if w.ID == id && w.Unclear {
			t.Fatal("word list still shows the mark")
		}
	}
}
