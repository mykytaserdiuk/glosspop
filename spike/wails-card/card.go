package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	cardWidth  = 380
	cardHeight = 230
	cardMargin = 16

	// correctOption is the only "card logic" of the spike: the static sample
	// card "der Schmetterling" has "метелик" as option 1.
	correctOption = 1

	focusCheckDelay = 300 * time.Millisecond
)

// cardKind selects which native window class shows the card.
type cardKind string

const (
	// kindWindow is a standard NSWindow at floating level.
	kindWindow cardKind = "window"
	// kindPanel is an NSPanel with NSWindowStyleMaskNonactivatingPanel.
	kindPanel cardKind = "panel"
)

func (k cardKind) valid() bool { return k == kindWindow || k == kindPanel }

func (k cardKind) nativeClass() string {
	if k == kindPanel {
		return "NSPanel(nonactivating)"
	}
	return "NSWindow"
}

var (
	errNoActiveCard    = errors.New("no card is visible in this window")
	errAlreadyAnswered = errors.New("card was already answered")
)

type answerResult struct {
	Correct       bool `json:"correct"`
	CorrectOption int  `json:"correctOption"`
}

// cardState describes the card that is currently visible, if any.
type cardState struct {
	seq      int
	kind     cardKind
	focus    bool
	shownAt  time.Time
	answered bool
}

type cardController struct {
	log     *slog.Logger
	app     *application.App
	windows map[cardKind]*application.WebviewWindow

	// opMu serialises show/hide sequences (window calls hop to the main thread).
	opMu sync.Mutex
	// mu guards seq and active; it is never held while calling into Wails.
	mu     sync.Mutex
	seq    int
	active *cardState
}

func newCardController(logger *slog.Logger) *cardController {
	return &cardController{
		log:     logger,
		windows: make(map[cardKind]*application.WebviewWindow),
	}
}

// attach creates both card windows. They load the page at startup and stay
// hidden until a menu item shows them.
func (c *cardController) attach(app *application.App) {
	c.app = app
	for _, kind := range []cardKind{kindWindow, kindPanel} {
		win := app.Window.NewWithOptions(cardWindowOptions(kind))
		c.windows[kind] = win
		c.observeWindow(kind, win)
	}
}

func cardWindowOptions(kind cardKind) application.WebviewWindowOptions {
	opts := application.WebviewWindowOptions{
		Name:                       "card-" + string(kind),
		Title:                      "GlossPop",
		Width:                      cardWidth,
		Height:                     cardHeight,
		Frameless:                  true,
		AlwaysOnTop:                true,
		Hidden:                     true,
		DisableResize:              true,
		DefaultContextMenuDisabled: true,
		BackgroundColour:           application.NewRGB(30, 30, 34),
		URL:                        "/card.html?w=" + string(kind),
		Mac: application.MacWindow{
			WindowLevel: application.MacWindowLevelFloating,
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary,
		},
	}
	if kind == kindPanel {
		opts.Mac.WindowClass = application.MacWindowClassPanel
		opts.Mac.PanelPreferences = application.MacPanelPreferences{
			NonActivating: true,
		}
	}
	return opts
}

func (c *cardController) observeWindow(kind cardKind, win *application.WebviewWindow) {
	win.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, func(*application.WindowEvent) {
		c.log.Info("card page loaded", "window", kind)
	})
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		c.log.Info("card page ready", "window", kind)
	})
	win.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		c.log.Info("card window became key (receives keyboard input)", "window", kind)
	})
	win.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		c.log.Info("card window resigned key", "window", kind)
	})
	// Never destroy a card window (e.g. via Cmd+W or Esc reaching
	// cancelOperation:); hide it instead.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		go c.Hide(kind, "window-closing")
	})
}

// ShowAfter schedules Show so the tester can switch to another app first.
func (c *cardController) ShowAfter(kind cardKind, focus bool, delay time.Duration) {
	c.log.Info("card scheduled", "window", kind, "focus", focus, "in", delay)
	time.AfterFunc(delay, func() {
		c.Show(kind, focus, "timer")
	})
}

// Show displays the card in the window of the given kind. With focus=true it
// additionally calls Window.Focus().
func (c *cardController) Show(kind cardKind, focus bool, trigger string) {
	c.opMu.Lock()
	defer c.opMu.Unlock()

	// Only one card at a time: hide a card that is visible in the other window.
	if prev := c.snapshot(); prev != nil && prev.kind != kind {
		c.hideLocked(prev.kind, "replaced")
	}

	win := c.windows[kind]

	c.mu.Lock()
	c.seq++
	state := &cardState{seq: c.seq, kind: kind, focus: focus, shownAt: time.Now()}
	c.active = state
	c.mu.Unlock()

	x, y, positioned := c.positionTopRight(win)

	// Reset the page (clears feedback, starts the 500 ms key lock).
	win.ExecJS(resetScript(state))
	win.Show()
	if focus {
		win.Focus()
	}

	c.log.Info("card shown",
		"seq", state.seq,
		"window", kind,
		"class", kind.nativeClass(),
		"focusVariant", focusLabel(focus),
		"trigger", trigger,
		"x", x, "y", y, "positioned", positioned,
	)

	time.AfterFunc(focusCheckDelay, func() {
		c.log.Info("card focus check",
			"seq", state.seq,
			"window", kind,
			"isKeyWindow", win.IsFocused(),
			"after", focusCheckDelay,
		)
	})
}

// Hide hides the card window of the given kind.
func (c *cardController) Hide(kind cardKind, reason string) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	c.hideLocked(kind, reason)
}

// HideActive hides whichever card is visible.
func (c *cardController) HideActive(reason string) {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	if prev := c.snapshot(); prev != nil {
		c.hideLocked(prev.kind, reason)
	}
}

func (c *cardController) hideLocked(kind cardKind, reason string) {
	c.mu.Lock()
	state := c.active
	if state != nil && state.kind == kind {
		c.active = nil
	} else {
		state = nil
	}
	c.mu.Unlock()

	win := c.windows[kind]
	win.Hide()
	// Clear the feedback while hidden so the next Show never flashes it.
	win.ExecJS(resetScript(nil))

	if state == nil {
		c.log.Info("card hidden (no active card)", "window", kind, "reason", reason)
		return
	}
	c.log.Info("card hidden",
		"seq", state.seq,
		"window", kind,
		"reason", reason,
		"answered", state.answered,
		"visibleFor", time.Since(state.shownAt).Round(time.Millisecond),
	)
}

// Answer evaluates the chosen option. The frontend never knows the correct
// answer before it has answered.
func (c *cardController) Answer(kind cardKind, option int, via string) (answerResult, error) {
	c.mu.Lock()
	state := c.active
	if state == nil || state.kind != kind {
		c.mu.Unlock()
		return answerResult{}, errNoActiveCard
	}
	if state.answered {
		c.mu.Unlock()
		return answerResult{}, errAlreadyAnswered
	}
	state.answered = true
	c.mu.Unlock()

	res := answerResult{Correct: option == correctOption, CorrectOption: correctOption}
	c.log.Info("card answered",
		"seq", state.seq,
		"window", kind,
		"focusVariant", focusLabel(state.focus),
		"option", option,
		"via", via,
		"correct", res.Correct,
		"latency", time.Since(state.shownAt).Round(time.Millisecond),
	)
	return res, nil
}

func (c *cardController) snapshot() *cardState {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active == nil {
		return nil
	}
	s := *c.active
	return &s
}

// positionTopRight moves the window to the top-right corner of the primary
// screen's work area. Screen.WorkArea and Window.SetPosition both use points
// with a top-left origin on the primary screen.
func (c *cardController) positionTopRight(win *application.WebviewWindow) (x, y int, ok bool) {
	screen := c.app.Screen.GetPrimary()
	if screen == nil {
		c.log.Warn("primary screen unknown, card not positioned")
		return 0, 0, false
	}
	wa := screen.WorkArea
	x = wa.X + wa.Width - cardWidth - cardMargin
	y = wa.Y + cardMargin
	win.SetPosition(x, y)
	return x, y, true
}

func resetScript(state *cardState) string {
	info := map[string]any{"visible": false}
	if state != nil {
		info = map[string]any{
			"visible": true,
			"seq":     state.seq,
			"variant": fmt.Sprintf("%s · %s", kindLabel(state.kind), focusLabel(state.focus)),
		}
	}
	payload, _ := json.Marshal(info) // map of primitives, cannot fail
	return fmt.Sprintf("window.glosspopReset && window.glosspopReset(%s);", payload)
}

func focusLabel(focus bool) string {
	if focus {
		return "mit Fokus"
	}
	return "ohne Fokus"
}

func kindLabel(kind cardKind) string {
	if kind == kindPanel {
		return "Panel"
	}
	return "Fenster"
}
