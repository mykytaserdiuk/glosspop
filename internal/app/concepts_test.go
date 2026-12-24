package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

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
