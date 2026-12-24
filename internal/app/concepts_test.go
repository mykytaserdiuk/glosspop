package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"glosspop/internal/importer"
	"glosspop/internal/store"
)

func TestAPIConceptLifecycle(t *testing.T) {
	f := newAPIFixture(t)
	ctx := context.Background()

	rec := f.do(t, "POST", "/api/concepts", map[string]any{
		"terms": map[string]string{"de": "die Gurke", "uk": "огірок, огірочок"},
		"pos":   "noun", "category": " Essen ", "cefrLevel": "a2",
	})
	var c store.Concept
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if c.Deck != MyWordsDeckName || !slices.Equal(c.Terms["uk"], []string{"огірок", "огірочок"}) || c.Category != "Essen" || c.CEFRLevel != "A2" {
		t.Fatalf("created = %+v", c)
	}
	path := "/api/concepts/" + strconv.FormatInt(c.ID, 10)
	if rec := f.do(t, "POST", "/api/concepts", map[string]any{"terms": map[string]string{"de": "die Gurke", "uk": "x"}}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate POST = %d, want 409", rec.Code)
	}

	rec = f.do(t, "PUT", path, map[string]any{"terms": map[string]string{"de": "die Salatgurke", "uk": "огірок"}, "pos": "noun"})
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	if c.Terms["de"][0] != "die Salatgurke" || c.Category != "" || c.CEFRLevel != "" {
		t.Fatalf("updated = %+v", c)
	}
	v, _ := f.api.view(ctx, f.api.Ctrl.Settings())
	if !slices.ContainsFunc(v.Words, func(w store.Word) bool { return w.ID == c.ID && w.Target == "die Salatgurke" }) {
		t.Fatal("updated word missing from the word list")
	}
	if rec := f.do(t, "GET", path, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET = %d", rec.Code)
	}

	for name, body := range map[string]map[string]any{
		"missing source": {"terms": map[string]string{"de": "das Brot"}},
		"empty words":    {"terms": map[string]string{"de": " , ", "uk": "хліб"}},
		"bad language":   {"terms": map[string]string{"de": "das Brot", "uk": "хліб", "xx1": "a"}},
		"bad level":      {"terms": map[string]string{"de": "das Brot", "uk": "хліб"}, "cefrLevel": "D1"},
	} {
		if rec := f.do(t, "POST", "/api/concepts", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: POST = %d %s, want 400", name, rec.Code, rec.Body)
		}
	}

	if rec := f.do(t, "DELETE", path, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d %s", rec.Code, rec.Body)
	}
	for _, m := range []string{"GET", "DELETE"} {
		if rec := f.do(t, m, path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s after delete = %d, want 404", m, rec.Code)
		}
	}
	if rec := f.do(t, "PUT", path, map[string]any{"terms": map[string]string{"de": "a", "uk": "b"}}); rec.Code != http.StatusNotFound {
		t.Errorf("PUT after delete = %d, want 404", rec.Code)
	}
}

// A word with a comma comes from a CSV file (lists there use "|"): saving the
// concept unchanged must not cut it in two.
func TestAPIConceptCommaWords(t *testing.T) {
	f := newAPIFixture(t)
	ctx := context.Background()
	d, err := importer.Parse(strings.NewReader("de,uk\n\"Hallo, wie geht's?\",\"привіт, як справи?|привіт\"\n"), "Sätze")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.ImportDeck(ctx, d, f.api.Ctrl.Now()); err != nil {
		t.Fatal(err)
	}
	var id int64
	v, _ := f.api.view(ctx, f.api.Ctrl.Settings())
	for _, w := range v.Words {
		if w.Target == "Hallo, wie geht's?" {
			id = w.ID
		}
	}
	if id == 0 {
		t.Fatal("imported phrase missing from the word list")
	}
	path := "/api/concepts/" + strconv.FormatInt(id, 10)
	// The window shows "Hallo, wie geht's?" and "привіт, як справи? | привіт".
	rec := f.do(t, "PUT", path, map[string]any{
		"terms":    map[string]string{"de": "Hallo, wie geht's?", "uk": "привіт, як справи? | привіт"},
		"category": "Grüße",
	})
	var c store.Concept
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	if !slices.Equal(c.Terms["de"], []string{"Hallo, wie geht's?"}) || !slices.Equal(c.Terms["uk"], []string{"привіт, як справи?", "привіт"}) || c.Category != "Grüße" {
		t.Fatalf("after unchanged save = %+v", c)
	}
	// "|" separates words that contain a comma.
	rec = f.do(t, "PUT", path, map[string]any{"terms": map[string]string{"de": "Hallo, wie geht's? | Hallo", "uk": "привіт"}})
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || !slices.Equal(c.Terms["de"], []string{"Hallo, wie geht's?", "Hallo"}) {
		t.Fatalf("PUT with | = %d %+v", rec.Code, c)
	}
}

func TestAPIDeleteConceptOfVisibleCard(t *testing.T) {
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
	card, _ := f.api.Ctrl.VisibleCard()
	if card == nil {
		t.Fatal("no card shown")
	}
	path := "/api/concepts/" + strconv.FormatInt(card.Options[0].ID, 10)
	if rec := f.do(t, "DELETE", path, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d %s", rec.Code, rec.Body)
	}
	if c, _ := f.api.Ctrl.VisibleCard(); c != nil || f.view.hidden != 1 {
		t.Fatalf("after deleting an option's concept: visible %v, hidden %d times; want hidden once", c, f.view.hidden)
	}
}
