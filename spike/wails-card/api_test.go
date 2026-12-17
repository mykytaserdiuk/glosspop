package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestController(active *cardState) *cardController {
	c := newCardController(slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.active = active
	return c
}

func TestAnswerAPI(t *testing.T) {
	tests := []struct {
		name       string
		active     *cardState
		method     string
		target     string
		wantStatus int
		wantResult *answerResult
	}{
		{
			name:       "correct option",
			active:     &cardState{seq: 1, kind: kindWindow, shownAt: time.Now()},
			method:     http.MethodPost,
			target:     "/api/answer?option=1&w=window&via=key",
			wantStatus: http.StatusOK,
			wantResult: &answerResult{Correct: true, CorrectOption: 1},
		},
		{
			name:       "wrong option",
			active:     &cardState{seq: 1, kind: kindPanel, shownAt: time.Now()},
			method:     http.MethodPost,
			target:     "/api/answer?option=3&w=panel&via=click",
			wantStatus: http.StatusOK,
			wantResult: &answerResult{Correct: false, CorrectOption: 1},
		},
		{
			name:       "no visible card",
			method:     http.MethodPost,
			target:     "/api/answer?option=1&w=window",
			wantStatus: http.StatusConflict,
		},
		{
			name:       "answer from the other window",
			active:     &cardState{seq: 1, kind: kindPanel, shownAt: time.Now()},
			method:     http.MethodPost,
			target:     "/api/answer?option=1&w=window",
			wantStatus: http.StatusConflict,
		},
		{
			name:       "already answered",
			active:     &cardState{seq: 1, kind: kindWindow, shownAt: time.Now(), answered: true},
			method:     http.MethodPost,
			target:     "/api/answer?option=1&w=window",
			wantStatus: http.StatusConflict,
		},
		{
			name:       "option out of range",
			active:     &cardState{seq: 1, kind: kindWindow, shownAt: time.Now()},
			method:     http.MethodPost,
			target:     "/api/answer?option=5&w=window",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "unknown window",
			active:     &cardState{seq: 1, kind: kindWindow, shownAt: time.Now()},
			method:     http.MethodPost,
			target:     "/api/answer?option=1&w=other",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "GET is rejected",
			active:     &cardState{seq: 1, kind: kindWindow, shownAt: time.Now()},
			method:     http.MethodGet,
			target:     "/api/answer?option=1&w=window",
			wantStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestController(tt.active)
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Fatal("API request must not reach the asset handler")
			})
			rec := httptest.NewRecorder()
			c.apiMiddleware(next).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.target, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantResult == nil {
				return
			}
			var got answerResult
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if got != *tt.wantResult {
				t.Fatalf("result = %+v, want %+v", got, *tt.wantResult)
			}
			if !c.active.answered {
				t.Fatal("card should be marked as answered")
			}
		})
	}
}

func TestMiddlewarePassesAssetRequests(t *testing.T) {
	c := newTestController(nil)
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	c.apiMiddleware(next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/card.html", nil))
	if !reached {
		t.Fatal("asset request did not reach the next handler")
	}
}

func TestEmbeddedCardPage(t *testing.T) {
	data, err := frontendFS.ReadFile("frontend/card.html")
	if err != nil {
		t.Fatalf("card.html not embedded: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("card.html is empty")
	}
}
