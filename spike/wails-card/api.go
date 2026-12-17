package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// apiMiddleware is plugged into application.AssetOptions.Middleware. It serves
// the card API from the same wails:// origin as the page, so the frontend can
// use plain fetch() without the bindings generator.
func (c *cardController) apiMiddleware(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/answer", c.handleAnswer)
	mux.HandleFunc("POST /api/hide", c.handleHide)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			mux.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleAnswer: POST /api/answer?option=N&w=<window>&via=<key|click>
func (c *cardController) handleAnswer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := cardKind(q.Get("w"))
	option, err := strconv.Atoi(q.Get("option"))
	if err != nil || option < 1 || option > 4 || !kind.valid() {
		c.log.Warn("bad answer request", "query", r.URL.RawQuery)
		http.Error(w, "option must be 1-4 and w must be window|panel", http.StatusBadRequest)
		return
	}

	res, err := c.Answer(kind, option, q.Get("via"))
	if errors.Is(err, errNoActiveCard) || errors.Is(err, errAlreadyAnswered) {
		c.log.Info("answer ignored", "window", kind, "option", option, "reason", err)
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if err != nil {
		c.log.Error("answer failed", "window", kind, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(res); err != nil {
		c.log.Error("write answer response", "error", err)
	}
}

// handleHide: POST /api/hide?w=<window>&reason=<esc|after-correct|...>
func (c *cardController) handleHide(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := cardKind(q.Get("w"))
	if !kind.valid() {
		http.Error(w, "w must be window|panel", http.StatusBadRequest)
		return
	}
	reason := q.Get("reason")
	if reason == "" {
		reason = "frontend"
	}
	c.Hide(kind, reason)
	w.WriteHeader(http.StatusNoContent)
}
