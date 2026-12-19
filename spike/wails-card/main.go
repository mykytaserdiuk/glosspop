// Command wailscard is a throwaway spike that checks whether Wails v3.1.0 can
// show the GlossPop vocabulary card the way we need it on macOS (menu bar only,
// frameless always-on-top card, keyboard focus behaviour).
package main

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"glosspop/frontend"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/icons"
)

//go:embed frontend
var frontendFS embed.FS

const showDelay = 5 * time.Second

// version is set at build time: -ldflags "-X main.version=0.1.0".
var version = "dev"

func main() {
	// WAILSCARD_DEBUG=1 also shows Wails debug output, including every asset
	// and API request.
	debug := os.Getenv("WAILSCARD_DEBUG") != ""
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	assets, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		logger.Error("load embedded frontend", "error", err)
		os.Exit(1)
	}

	ctrl := newCardController(logger)
	settings := newSettingsWindow(logger)

	// The database only holds the update switch so far (settings.UpdateCheck).
	updatePrefs, closePrefs, err := openPrefs(context.Background())
	if err != nil {
		logger.Error("open database: update setting unavailable", "error", err)
	} else {
		defer closePrefs()
	}
	updates := newUpdateController(logger, version, updateFeedURL, updatePrefs)

	app := application.New(application.Options{
		Name:        "GlossPop Spike",
		Description: "Wails v3 spike for the GlossPop popup card",
		Logger:      logger.With("component", "wails"),
		Mac: application.MacOptions{
			// No Dock icon; the app only lives in the menu bar.
			ActivationPolicy: application.ActivationPolicyAccessory,
			// Keep running while every card window is hidden.
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		Assets: application.AssetOptions{
			// Plain stdlib file servers: application.AssetFileServerFS insists on
			// an index.html somewhere in the FS and answers 500 otherwise.
			Handler: assetHandler(assets, frontend.FS),
			// The settings API goes first: the card middleware takes all of /api/.
			Middleware: application.ChainMiddleware(settings.apiMiddleware, ctrl.apiMiddleware),
			// Asset logging stays on: request lines are DEBUG, errors are ERROR.
		},
	})

	ctrl.attach(app)
	settings.attach(app)
	logAppActivation(app, logger)
	setupTray(app, ctrl, settings, updates, logger)

	// Show one card right after start, so the spike visibly works even when
	// the menu bar icon is hidden (e.g. behind the MacBook notch).
	// WAILSCARD_NO_START_CARD=1 turns this off.
	if os.Getenv("WAILSCARD_NO_START_CARD") == "" {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			ctrl.ShowAfter(kindPanel, true, 1500*time.Millisecond)
		})
	}

	// WAILSCARD_OPEN_SETTINGS=1 opens the settings mockup right after start.
	if os.Getenv("WAILSCARD_OPEN_SETTINGS") != "" {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			// Wails caches the screens concurrently; give it a moment.
			time.AfterFunc(500*time.Millisecond, settings.Show)
		})
	}

	logger.Info("app starting", "version", version, "wails", "v3.1.0")
	if err := app.Run(); err != nil {
		logger.Error("app run failed", "error", err)
		os.Exit(1)
	}
	logger.Info("app stopped")
}

// logAppActivation logs when GlossPop becomes or stops being the active
// application. "app activated" right after a card appears means the card
// stole the focus from the app the user was typing in.
func logAppActivation(app *application.App, logger *slog.Logger) {
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		logger.Info("app started")
		// Wails caches the screens in its own listener for the same native
		// event, concurrently with this one, so look a moment later.
		time.AfterFunc(500*time.Millisecond, func() {
			if s := app.Screen.GetPrimary(); s != nil {
				logger.Info("primary screen", "name", s.Name, "workArea", s.WorkArea, "scale", s.ScaleFactor)
			} else {
				logger.Warn("primary screen unknown")
			}
		})
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationDidBecomeActive, func(*application.ApplicationEvent) {
		logger.Info("app activated (GlossPop is now the active app)")
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationDidResignActive, func(*application.ApplicationEvent) {
		logger.Info("app deactivated (another app is active again)")
	})
}

func setupTray(app *application.App, ctrl *cardController, settings *settingsWindow, updates *updateController, logger *slog.Logger) {
	tray := app.SystemTray.New()
	tray.SetTemplateIcon(icons.SystrayMacTemplate)
	tray.SetLabel(trayLabel) // the generic Wails icon alone is easy to overlook
	tray.SetTooltip("GlossPop Spike")

	menu := app.NewMenu()
	updates.addTopItems(menu)

	addShowItems := func(prefix string, kind cardKind) {
		menu.Add(prefix + "Karte zeigen (mit Fokus)").OnClick(func(*application.Context) {
			ctrl.Show(kind, true, "menu")
		})
		menu.Add(prefix + "Karte zeigen (ohne Fokus)").OnClick(func(*application.Context) {
			ctrl.Show(kind, false, "menu")
		})
		menu.Add(prefix + "Karte in 5 s zeigen (mit Fokus)").OnClick(func(*application.Context) {
			ctrl.ShowAfter(kind, true, showDelay)
		})
		menu.Add(prefix + "Karte in 5 s zeigen (ohne Fokus)").OnClick(func(*application.Context) {
			ctrl.ShowAfter(kind, false, showDelay)
		})
	}

	menu.AddSectionHeader("Fenster (NSWindow, floating)")
	addShowItems("", kindWindow)
	menu.AddSeparator()
	menu.AddSectionHeader("Panel (NSPanel, nicht aktivierend)")
	addShowItems("Panel: ", kindPanel)
	menu.AddSeparator()
	menu.Add("Karte verstecken").OnClick(func(*application.Context) {
		ctrl.HideActive("menu")
	})
	menu.AddSeparator()
	updates.addBottomItems(menu)
	menu.AddSeparator()
	menu.Add("Einstellungen …").SetAccelerator("CmdOrCtrl+,").OnClick(func(*application.Context) {
		settings.Show()
	})
	menu.AddSeparator()
	menu.Add("Beenden").OnClick(func(*application.Context) {
		logger.Info("quit requested", "source", "menu")
		app.Quit()
	})

	tray.SetMenu(menu)
	updates.attach(app, tray)
}
