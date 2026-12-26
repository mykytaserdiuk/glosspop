package main

import (
	"encoding/json"
	"log/slog"
	"slices"

	"glosspop/internal/app"
	"glosspop/internal/platform"
	"glosspop/internal/quiz"
	"glosspop/internal/settings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	cardWidth  = 380
	cardMargin = 16
)

// cardView shows the card in a frameless, always-on-top, non-activating
// panel that takes the keyboard focus (Esc and 1–6 work) without activating
// GlossPop.
// TODO(open-question #6): panel with focus is the favourite from the
// prototype; confirm after the manual test (idea.md §9).
type cardView struct {
	log *slog.Logger
	app *application.App
	win *application.WebviewWindow
}

func newCardView(log *slog.Logger, a *application.App, onClosedBySystem func()) *cardView {
	win := a.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "card",
		Title:                      "GlossPop",
		Width:                      cardWidth,
		Height:                     cardHeight(quiz.Card{Options: make([]quiz.Option, 4)}, settings.SizeMedium),
		Frameless:                  true,
		AlwaysOnTop:                true,
		Hidden:                     true,
		DisableResize:              true,
		DefaultContextMenuDisabled: true,
		URL:                        "/card/",
		BackgroundColour:           application.NewRGB(30, 30, 34),
		Mac: application.MacWindow{
			WindowClass:      application.MacWindowClassPanel,
			PanelPreferences: application.MacPanelPreferences{NonActivating: true},
			WindowLevel:      application.MacWindowLevelFloating,
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary,
		},
		// Windows: no taskbar button for the card (a tool window). Whether
		// showing it takes the keyboard focus without StealFocus follows the
		// foreground rules of Windows.
		// TODO(open-question #6): check focus on Windows in the running app.
		Windows: application.WindowsWindow{HiddenOnTaskbar: true},
	})
	// Never destroy the card window (Cmd+W); hide it and dismiss the card.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		go onClosedBySystem()
	})
	return &cardView{log: log, app: a, win: win}
}

// ShowCard implements app.View.
func (v *cardView) ShowCard(card quiz.Card, d app.Display) {
	w, h := int(cardWidth*sizeScale(d.Size)), cardHeight(card, d.Size)
	v.win.SetSize(w, h)
	v.position(d.Position, w, h)
	args, err := json.Marshal([]any{card, d})
	if err != nil {
		v.log.Error("encode card", "error", err)
		return
	}
	v.win.ExecJS("window.glosspopShow && window.glosspopShow(..." + string(args) + ");")
	if d.Sound {
		if err := platform.PlayCardSound(); err != nil {
			v.log.Warn("card sound", "error", err)
		}
	}
	v.win.Show()
	if d.StealFocus {
		v.win.Focus()
	}
}

// HideCard implements app.View.
func (v *cardView) HideCard() {
	v.win.ExecJS("window.glosspopShow && window.glosspopShow(null);")
	v.win.Hide()
}

// position moves the card into a corner (or the centre) of the primary
// screen's work area.
func (v *cardView) position(pos string, w, h int) {
	screen := v.app.Screen.GetPrimary()
	if screen == nil {
		v.log.Warn("primary screen unknown, card not positioned")
		return
	}
	wa := screen.WorkArea
	left, right := wa.X+cardMargin, wa.X+wa.Width-w-cardMargin
	top, bottom := wa.Y+cardMargin, wa.Y+wa.Height-h-cardMargin
	x, y := right, top
	switch pos {
	case settings.PositionTopLeft:
		x = left
	case settings.PositionBottomLeft:
		x, y = left, bottom
	case settings.PositionBottomRight:
		y = bottom
	case settings.PositionCenter:
		x, y = wa.X+(wa.Width-w)/2, wa.Y+(wa.Height-h)/2
	}
	v.win.SetPosition(x, y)
}

func sizeScale(size string) float64 {
	switch size {
	case settings.SizeSmall:
		return 0.85
	case settings.SizeLarge:
		return 1.2
	}
	return 1
}

// Extra height for hints (idea.md §4 "Hard words"): the context sentence
// under the prompt (up to two lines) and a second line in every option for
// the bridge word or, after the answer, the explanation. A card without bridge
// words adds the line only to the options the answer explains; until then the
// room goes to the prompt.
const (
	contextHeight = 36
	sublineHeight = 16
)

// cardHeight fits the prompt plus the option rows (two options per row) and
// the room the card's hints need.
func cardHeight(card quiz.Card, size string) int {
	rows := (len(card.Options) + 1) / 2
	h := 150 + rows*40
	if card.Context != nil {
		h += contextHeight
	}
	if card.Explain || slices.ContainsFunc(card.Options, func(o quiz.Option) bool { return o.Hint != "" }) {
		h += rows * sublineHeight
	}
	return int(float64(h) * sizeScale(size))
}
