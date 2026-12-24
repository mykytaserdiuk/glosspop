// Command glosspop is the GlossPop desktop app: a menu bar icon that shows
// a vocabulary card at random intervals, plus the settings window.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"

	"glosspop/assets"
	"glosspop/frontend"
	"glosspop/internal/app"
	"glosspop/internal/logging"
	"glosspop/internal/platform"
	"glosspop/internal/quiz"
	"glosspop/internal/settings"
	"glosspop/internal/store"
	"glosspop/internal/verben"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/icons"
)

// version is set at build time: -ldflags "-X main.version=0.1.0".
var version = "dev"

// bundleID must match scripts/build-macos-app.sh; it names the login item.
const bundleID = "io.github.mykytaserdiuk.glosspop"

func main() {
	level := logging.ParseLevel(os.Getenv("GLOSSPOP_LOG_LEVEL"))
	if os.Getenv("GLOSSPOP_DEBUG") != "" {
		level = slog.LevelDebug
	}

	// Determine data directory for log files.
	dbPath := os.Getenv("GLOSSPOP_DB")
	var dataDir string
	if dbPath != "" {
		dataDir = filepath.Dir(dbPath)
	} else {
		p, err := store.DefaultPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "glosspop: %v\n", err)
			os.Exit(1)
		}
		dataDir = filepath.Dir(p)
	}

	log, closeLog, err := logging.Setup(dataDir, level)
	if err != nil {
		fmt.Fprintf(os.Stderr, "glosspop: setup logging: %v\n", err)
		os.Exit(1)
	}
	defer closeLog()

	if err := run(log); err != nil {
		log.Error("glosspop failed", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// GLOSSPOP_DB points the app at another database (tests, development).
	path := os.Getenv("GLOSSPOP_DB")
	if path == "" {
		p, err := store.DefaultPath()
		if err != nil {
			return err
		}
		path = p
	}
	st, err := store.Open(ctx, path)
	if err != nil {
		return err
	}
	defer st.Close()
	if n, err := app.SeedStarterDecks(ctx, st, assets.Decks, time.Now()); err != nil {
		log.Error("import starter deck", "error", err)
	} else if n > 0 {
		log.Info("starter deck imported", "concepts", n)
	}
	s, err := st.LoadSettings(ctx)
	if err != nil {
		return err
	}

	bundle := installedBundle()
	autostart, err := platform.DefaultAutostart(bundleID)
	if err != nil {
		return err
	}
	updates := newUpdateController(log.With("component", "updates"), version, updateFeedURL, bundle)
	// The verb lookup only goes online when the user turns on verb_lookup.
	api := &app.API{Log: log, Store: st, Version: version, Verbs: &verben.Client{UserAgent: "GlossPop/" + version}}

	wails := application.New(application.Options{
		Name:   "GlossPop",
		Logger: log.With("component", "wails"),
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyAccessory, // menu bar only
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		Assets: application.AssetOptions{
			Handler:    http.FileServerFS(frontend.FS),
			Middleware: api.Middleware,
		},
	})

	var ctrl *app.Controller
	var menu *trayMenu
	var view *cardView
	view = newCardView(log, wails, func() {
		_ = ctrl.Close(ctx, "", app.ReasonEsc)
		view.HideCard()
	})
	updates.beforeQuit = func() { view.HideCard() }
	rng := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0))
	ctrl, err = app.New(app.Options{
		Log:        log.With("component", "cards"),
		Quiz:       quiz.NewService(st, quiz.SystemClock{}, rng, quiz.ConfigFromSettings(s)),
		View:       view,
		Clock:      quiz.SystemClock{},
		Rand:       rng,
		Settings:   s,
		PauseStore: st,
		Calendar:   st,
		OnChange: func(status app.Status) {
			if menu != nil {
				menu.update(status)
			}
		},
	})
	if err != nil {
		return err
	}

	win := newSettingsWindow(wails, s.HideOnBlur)
	api.Ctrl = ctrl
	api.SetTitle = win.SetTitle
	api.BeforeSave = func(old, next settings.Settings) error {
		if old.Autostart == next.Autostart {
			return nil
		}
		if err := autostart.Set(next.Autostart, bundle); err != nil {
			return fmt.Errorf("Autostart: %w", err)
		}
		return nil
	}
	api.AfterSave = func(next settings.Settings) {
		updates.setAuto(next.UpdateCheck)
		win.setHideOnBlur(next.HideOnBlur)
	}
	api.Actions = map[string]func() (any, error){
		"check-updates": updates.checkNow,
		"reveal-db":     func() (any, error) { return nil, exec.Command("open", "-R", st.Path()).Run() },
		"export-backup": func() (any, error) { return exportBackup(ctx, log, wails, win, st) },
	}

	tray := wails.SystemTray.New()
	tray.SetTemplateIcon(icons.SystrayMacTemplate)
	tray.SetLabel(trayLabel)
	tray.SetTooltip("GlossPop")
	menu = newTrayMenu(log, wails, ctrl, win)
	tray.SetMenu(menu.menu)

	wails.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		updates.start(wails, tray, menu.install, s.UpdateCheck)
		menu.update(ctrl.Status())
		go ctrl.Run(ctx)
	})
	wails.Event.OnApplicationEvent(events.Common.SystemDidWake, func(*application.ApplicationEvent) {
		go ctrl.Woke()
	})

	log.Info("app starting", "version", version, "db", st.Path(), "devMode", s.DevMode)
	if err := wails.Run(); err != nil {
		return err
	}
	log.Info("app stopped")
	return nil
}

// exportBackup asks where to save a copy of the database and writes it there.
// The webview cannot download files, so the native save panel picks the path.
func exportBackup(ctx context.Context, log *slog.Logger, a *application.App, win *settingsWindow, st *store.Store) (any, error) {
	d := a.Dialog.SaveFile().
		SetFilename("GlossPop-Backup-" + time.Now().Format("2006-01-02") + ".db").
		SetMessage("Wähle, wo die Sicherung deiner Wörter und Lerndaten gespeichert wird.").
		SetButtonText("Sichern").
		CanCreateDirectories(true)
	if win.win != nil {
		d.AttachToWindow(win.win)
	}
	path, err := d.PromptForSingleSelection()
	if err != nil {
		return nil, err
	}
	if path == "" {
		return map[string]bool{"cancelled": true}, nil
	}
	if err := st.Backup(ctx, path); err != nil {
		log.Error("export backup", "error", err)
		return nil, err
	}
	log.Info("backup exported")
	return map[string]string{"path": path}, nil
}

// settingsWindow is created on first use and only hidden when closed, so it
// reopens on the pane that was visible last.
//
// GlossPop is a menu bar app without a Dock icon, so a settings window left
// behind other apps could only be found again through the menu bar. The window
// therefore hides as soon as the user switches to another app (setting
// HideOnBlur, on by default). Dialogs of GlossPop itself (e.g. the update
// check) keep the app active and leave the window open.
type settingsWindow struct {
	app        *application.App
	win        *application.WebviewWindow
	hideOnBlur atomic.Bool
}

func newSettingsWindow(a *application.App, hideOnBlur bool) *settingsWindow {
	s := &settingsWindow{app: a}
	s.hideOnBlur.Store(hideOnBlur)
	a.Event.OnApplicationEvent(events.Mac.ApplicationDidResignActive, func(*application.ApplicationEvent) {
		if s.hideOnBlur.Load() {
			s.hide()
		}
	})
	return s
}

func (s *settingsWindow) setHideOnBlur(on bool) {
	s.hideOnBlur.Store(on)
}

// hide hides the window if it was ever opened. Runs on the main thread, where
// Show creates the window.
func (s *settingsWindow) hide() {
	application.InvokeAsync(func() {
		if s.win != nil {
			s.win.Hide()
		}
	})
}

// Show opens the settings window and brings GlossPop to the front.
func (s *settingsWindow) Show() {
	if s.win == nil {
		s.win = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:                "settings",
			Title:               "Einstellungen",
			Width:               720,
			Height:              640,
			MinWidth:            600,
			MinHeight:           420,
			URL:                 "/settings/",
			MinimiseButtonState: application.ButtonDisabled,
			MaximiseButtonState: application.ButtonDisabled,
		})
		win := s.win
		win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			e.Cancel()
			win.Hide()
		})
	} else {
		s.win.Reload() // fresh data, e.g. statistics
	}
	s.win.Show()
	s.win.Focus()
}

// SetTitle shows the active pane in the title bar, as macOS settings windows do.
func (s *settingsWindow) SetTitle(title string) {
	if s.win != nil {
		s.win.SetTitle(title)
	}
}
