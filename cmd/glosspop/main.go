// Command glosspop is the GlossPop desktop app: a menu bar icon that shows
// a vocabulary card at random intervals, plus the settings window.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"glosspop/assets"
	"glosspop/frontend"
	"glosspop/internal/app"
	"glosspop/internal/i18n"
	"glosspop/internal/logging"
	"glosspop/internal/platform"
	"glosspop/internal/quiz"
	"glosspop/internal/settings"
	"glosspop/internal/store"
	"glosspop/internal/updater"
	"glosspop/internal/verben"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/icons"
)

// version is set at build time: -ldflags "-X main.version=0.1.0".
var version = "dev"

// bundleID must match scripts/build-macos-app.sh; it names the login item
// on macOS (LaunchAgent). On Windows the login item is the value appName in
// the Run key of the registry.
const (
	bundleID = "io.github.mykytaserdiuk.glosspop"
	appName  = "GlossPop"
)

func main() {
	// After an update on Windows, the new version waits here until the old
	// one has quit (internal/updater, Relaunch).
	updater.WaitForPrevious()

	// The setting log_level decides once the database is open, unless the
	// environment asks for a level (it wins, for debugging a single run).
	level := new(slog.LevelVar)
	level.Set(logging.ParseLevel(os.Getenv("GLOSSPOP_LOG_LEVEL")))
	if os.Getenv("GLOSSPOP_DEBUG") != "" {
		level.Set(slog.LevelDebug)
	}
	envLevel := os.Getenv("GLOSSPOP_LOG_LEVEL") != "" || os.Getenv("GLOSSPOP_DEBUG") != ""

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

	setLevel := func(s string) {
		if !envLevel {
			level.Set(logging.ParseLevel(s))
		}
	}
	if err := run(log, setLevel); err != nil {
		log.Error("glosspop failed", "component", "app", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, setLevel func(string)) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	appLog := logging.WithComponent(log, "app")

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
		appLog.Error("import starter deck", "error", err)
	} else if n > 0 {
		appLog.Info("starter deck imported", "concepts", n)
	}
	s, err := st.LoadSettings(ctx)
	if err != nil {
		return err
	}
	setLevel(s.LogLevel)

	tx, err := i18n.LoadFor(frontend.FS, i18n.DefaultLang, runtime.GOOS)
	if err != nil {
		return err
	}

	bundle := installedBundle()
	loginItem := bundleID
	if runtime.GOOS == "windows" {
		loginItem = appName
	}
	autostart, err := platform.DefaultAutostart(loginItem)
	if err != nil {
		return err
	}
	updates := newUpdateController(logging.WithComponent(log, "updater"), version, updateFeedURL, bundle)
	updates.tx = tx
	// The verb lookup only goes online when the user turns on verb_lookup.
	api := &app.API{Log: logging.WithComponent(log, "api"), Store: st, Version: version, Texts: tx,
		Platform: runtime.GOOS, Verbs: &verben.Client{UserAgent: "GlossPop/" + version}}

	wails := application.New(application.Options{
		Name:   "GlossPop",
		Logger: logging.WithComponent(log, "wails"),
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyAccessory, // menu bar only
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		// Windows has no "keep running without windows" switch: the app
		// keeps running because the card window is only ever hidden and the
		// tray icon stays.
		Assets: application.AssetOptions{
			Handler:    http.FileServerFS(frontend.FS),
			Middleware: api.Middleware,
		},
	})

	var ctrl *app.Controller
	var menu *trayMenu
	var view *cardView
	view = newCardView(logging.WithComponent(log, "card"), wails, func() {
		_ = ctrl.Close(ctx, "", app.ReasonEsc)
		view.HideCard()
	})
	updates.beforeQuit = func() { view.HideCard() }
	rng := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0))
	ctrl, err = app.New(app.Options{
		Log:        logging.WithComponent(log, "app"),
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

	win := newSettingsWindow(wails, s.HideOnBlur, tx.T("window.settings"))
	api.Ctrl = ctrl
	api.SetTitle = win.SetTitle
	api.BeforeSave = func(old, next settings.Settings) error {
		if old.Autostart == next.Autostart {
			return nil
		}
		if err := autostart.Set(next.Autostart, bundle); err != nil {
			return errors.New(tx.T("autostart.error", "error", err.Error()))
		}
		return nil
	}
	api.AfterSave = func(next settings.Settings) {
		setLevel(next.LogLevel)
		updates.setAuto(next.UpdateCheck)
		win.setHideOnBlur(next.HideOnBlur)
	}
	api.Actions = map[string]func() (any, error){
		"check-updates": updates.checkNow,
		"update-status": func() (any, error) { return updates.status(), nil },
		"reveal-db":     func() (any, error) { return nil, platform.RevealFile(st.Path()) },
		"export-backup": func() (any, error) { return exportBackup(ctx, appLog, tx, wails, win, st) },
		"export-word-stats": func() (any, error) {
			return exportWordStats(ctx, appLog, tx, wails, win, api)
		},
	}

	tray := wails.SystemTray.New()
	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(icons.SystrayMacTemplate)
	} else {
		// Windows: the icon in the notification area. Wails shows the menu
		// on a right click only; a left click opens it as well, as most
		// tray apps do.
		tray.SetIcon(icons.SystrayLight)
		tray.SetDarkModeIcon(icons.SystrayDark)
		tray.OnClick(tray.OpenMenu)
	}
	tray.SetLabel(trayLabel)
	tray.SetTooltip(appName)
	menu = newTrayMenu(logging.WithComponent(log, "tray"), tx, wails, ctrl, win)
	tray.SetMenu(menu.menu)

	wails.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		updates.start(wails, tray, menu.install, s.UpdateCheck)
		menu.update(ctrl.Status())
		go ctrl.Run(ctx)
	})
	wails.Event.OnApplicationEvent(events.Common.SystemDidWake, func(*application.ApplicationEvent) {
		go ctrl.Woke()
	})

	appLog.Info("app starting", "version", version, "os", runtime.GOOS+"/"+runtime.GOARCH,
		"db", st.Path(), "devMode", s.DevMode, "logLevel", s.LogLevel, "pair", s.TargetLang+"→"+s.SourceLang,
		"updateCheck", s.UpdateCheck, "verbLookup", s.VerbLookup)
	if err := wails.Run(); err != nil {
		return err
	}
	appLog.Info("app stopped")
	return nil
}

// exportBackup asks where to save a copy of the database and writes it there.
// The webview cannot download files, so the native save panel picks the path.
func exportBackup(ctx context.Context, log *slog.Logger, tx i18n.Catalog, a *application.App, win *settingsWindow, st *store.Store) (any, error) {
	d := a.Dialog.SaveFile().
		SetFilename(tx.T("backup.file_name", "date", time.Now().Format(time.DateOnly))).
		SetMessage(tx.T("backup.dialog_message")).
		SetButtonText(tx.T("backup.dialog_button")).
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

// exportWordStats asks where to save the word statistics of the active pair
// (words shown at least once) and writes them there as CSV.
func exportWordStats(ctx context.Context, log *slog.Logger, tx i18n.Catalog, a *application.App, win *settingsWindow, api *app.API) (any, error) {
	d := a.Dialog.SaveFile().
		SetFilename(tx.T("word_stats_export.file_name", "date", time.Now().Format(time.DateOnly))).
		SetMessage(tx.T("word_stats_export.dialog_message")).
		SetButtonText(tx.T("word_stats_export.dialog_button")).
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
	f, err := os.Create(path)
	if err != nil {
		log.Error("export word stats", "error", err)
		return nil, err
	}
	n, err := api.ExportWordStats(ctx, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		log.Error("export word stats", "error", err)
		_ = os.Remove(path) // no half-written file
		return nil, err
	}
	log.Info("word stats exported", "rows", n)
	return map[string]any{"path": path, "rows": n}, nil
}

// settingsWindow is created on first use and only hidden when closed, so it
// reopens on the pane that was visible last.
//
// GlossPop is a menu bar app without a Dock icon, so a settings window left
// behind other apps could only be found again through the menu bar. The window
// therefore hides as soon as the user switches to another app (setting
// HideOnBlur, on by default). Dialogs of GlossPop itself (e.g. the update
// check) keep the app active and leave the window open. On Windows the window
// has a taskbar button and stays where it is (the settings window hides the
// switch there).
type settingsWindow struct {
	app        *application.App
	title      string
	win        *application.WebviewWindow
	hideOnBlur atomic.Bool
}

func newSettingsWindow(a *application.App, hideOnBlur bool, title string) *settingsWindow {
	s := &settingsWindow{app: a, title: title}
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
			Title:               s.title,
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
