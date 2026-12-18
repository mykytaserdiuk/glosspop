package main

import (
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"glosspop/frontend"
)

func TestAssetHandler(t *testing.T) {
	card, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		t.Fatal(err)
	}
	h := assetHandler(card, frontend.FS)

	tests := []struct {
		path       string
		wantStatus int
		wantBody   string
	}{
		{"/settings/", http.StatusOK, `aria-label="Einstellungsbereiche"`},
		{"/settings/settings.css", http.StatusOK, "--window"},
		{"/settings/settings.js", http.StatusOK, "selectPane"},
		{"/card.html", http.StatusOK, "der Schmetterling"},
		{"/settings/missing.css", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body does not contain %q", tt.wantBody)
			}
		})
	}
}

func TestSettingsTitleAPI(t *testing.T) {
	s := newSettingsWindow(slog.New(slog.NewTextHandler(io.Discard, nil)))
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	h := s.apiMiddleware(next)

	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
	}{
		// No window is open in the test; the title is accepted and dropped.
		{"pane title", http.MethodPost, "/api/settings/title?t=Zeitplan", http.StatusNoContent},
		{"umlaut title", http.MethodPost, "/api/settings/title?t=W%C3%B6rter", http.StatusNoContent},
		{"empty title", http.MethodPost, "/api/settings/title?t=%20", http.StatusBadRequest},
		{"too long", http.MethodPost, "/api/settings/title?t=" + strings.Repeat("x", maxTitleLen+1), http.StatusBadRequest},
		{"wrong method", http.MethodGet, "/api/settings/title?t=Zeitplan", http.StatusMethodNotAllowed},
		{"card api passes through", http.MethodPost, "/api/answer?option=1&w=panel", http.StatusTeapot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.target, nil))
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}
