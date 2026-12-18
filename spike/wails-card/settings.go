package main

import (
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// settingsURL is where the settings mockup (glosspop/frontend, settings/) is
// served inside the webview.
const settingsURL = "/settings/"

// maxTitleLen caps the window title the page may set.
const maxTitleLen = 40

// assetHandler serves the settings mockup under /settings/ and the card page
// from the spike's own frontend for everything else.
func assetHandler(card, shared fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(settingsURL, http.FileServerFS(shared))
	mux.Handle("/", http.FileServerFS(card))
	return mux
}

// settingsWindow opens the settings mockup in a normal, resizable window.
// The window is created on first use and only hidden when closed, so it
// reopens on the pane that was visible last.
type settingsWindow struct {
	log *slog.Logger

	mu  sync.Mutex
	app *application.App
	win *application.WebviewWindow
}

func newSettingsWindow(log *slog.Logger) *settingsWindow {
	return &settingsWindow{log: log}
}

func (s *settingsWindow) attach(app *application.App) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.app = app
}

// Show opens the settings window and brings GlossPop to the front.
func (s *settingsWindow) Show() {
	s.mu.Lock()
	win := s.win
	if win == nil {
		win = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:      "settings",
			Title:     "Einstellungen",
			Width:     720,
			Height:    640,
			MinWidth:  600,
			MinHeight: 420,
			URL:       settingsURL,
			// macOS settings windows dim minimize and zoom.
			MinimiseButtonState: application.ButtonDisabled,
			MaximiseButtonState: application.ButtonDisabled,
		})
		win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			e.Cancel()
			win.Hide()
			s.log.Info("settings hidden")
		})
		s.win = win
	}
	s.mu.Unlock()

	win.Show()
	win.Focus() // activates the app; fine here, the user asked for the window
	s.log.Info("settings shown")
}

// SetTitle shows the active pane in the title bar, as macOS settings windows do.
func (s *settingsWindow) SetTitle(title string) {
	s.mu.Lock()
	win := s.win
	s.mu.Unlock()
	if win != nil {
		win.SetTitle(title)
	}
}

// apiMiddleware serves POST /api/settings/title?t=<title> for the page.
func (s *settingsWindow) apiMiddleware(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/settings/title", s.handleTitle)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/settings/") {
			mux.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *settingsWindow) handleTitle(w http.ResponseWriter, r *http.Request) {
	title := strings.TrimSpace(r.URL.Query().Get("t"))
	if title == "" || utf8.RuneCountInString(title) > maxTitleLen {
		http.Error(w, "t must be 1-40 characters", http.StatusBadRequest)
		return
	}
	s.SetTitle(title)
	w.WriteHeader(http.StatusNoContent)
}
