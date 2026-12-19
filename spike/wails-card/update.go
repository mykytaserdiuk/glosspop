package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"glosspop/internal/store"
	"glosspop/internal/updater"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// updateFeedURL is the update.json of the latest release, set at build time
// by scripts/build-macos-app.sh. Empty in dev builds: then there is no update
// check. GLOSSPOP_UPDATE_FEED overrides it (e.g. a local test server).
var updateFeedURL = ""

const (
	firstCheckDelay = 10 * time.Second
	checkInterval   = 24 * time.Hour
	checkTimeout    = 30 * time.Second
	installTimeout  = 10 * time.Minute
	trayLabel       = "GP"
	trayLabelUpdate = "GP ↑"
)

// prefs stores whether the user wants the automatic update check.
type prefs interface {
	UpdateCheck(ctx context.Context) (bool, error)
	SetUpdateCheck(ctx context.Context, on bool) error
}

// storePrefs keeps the switch in the settings table of the GlossPop database
// (settings.UpdateCheck, off by default).
type storePrefs struct{ st *store.Store }

func (p storePrefs) UpdateCheck(ctx context.Context) (bool, error) {
	s, err := p.st.LoadSettings(ctx)
	if err != nil {
		return false, err
	}
	return s.UpdateCheck, nil
}

func (p storePrefs) SetUpdateCheck(ctx context.Context, on bool) error {
	s, err := p.st.LoadSettings(ctx)
	if err != nil {
		return err
	}
	s.UpdateCheck = on
	return p.st.SaveSettings(ctx, s)
}

// openPrefs opens the GlossPop database (GLOSSPOP_DB overrides the path).
func openPrefs(ctx context.Context) (prefs, func() error, error) {
	path := os.Getenv("GLOSSPOP_DB")
	if path == "" {
		p, err := store.DefaultPath()
		if err != nil {
			return nil, nil, err
		}
		path = p
	}
	st, err := store.Open(ctx, path)
	if err != nil {
		return nil, nil, err
	}
	return storePrefs{st}, st.Close, nil
}

// updateController wires internal/updater into the tray menu: a manual
// "check for updates", the opt-in automatic check, and "install" (only after
// the user clicks it, never on its own).
type updateController struct {
	log     *slog.Logger
	checker *updater.Checker // nil: dev build or no feed, no update check
	why     string           // reason when checker is nil
	prefs   prefs            // nil: database not available, switch disabled
	bundle  string           // installed .app; "" when not running from one
	cache   string           // download folder
	// installWithoutAsking is a test switch (WAILSCARD_TEST_INSTALL_UPDATE=1)
	// for the end-to-end test: native dialogs cannot be clicked by a script.
	installWithoutAsking bool

	app  *application.App
	tray *application.SystemTray

	checkItem, autoItem, installItem *application.MenuItem

	mu        sync.Mutex
	available *updater.Update
	busy      bool
	stopAuto  context.CancelFunc
}

func newUpdateController(log *slog.Logger, current, feed string, p prefs) *updateController {
	u := &updateController{log: log, prefs: p}
	if env := os.Getenv("GLOSSPOP_UPDATE_FEED"); env != "" {
		feed = env
	}
	v, err := updater.ParseVersion(current)
	switch {
	case err != nil:
		u.why = "Entwicklungs-Build ohne Versionsnummer"
	case feed == "":
		u.why = "Build ohne Update-Adresse"
	default:
		u.checker = &updater.Checker{
			Client:    &http.Client{Timeout: checkTimeout},
			FeedURL:   feed,
			Current:   v,
			UserAgent: "GlossPop/" + v.String(),
		}
	}

	if exe, err := os.Executable(); err == nil {
		if exe, err = filepath.EvalSymlinks(exe); err == nil {
			u.bundle, _ = updater.BundlePath(exe)
		}
	}
	if dir, err := os.UserCacheDir(); err == nil {
		u.cache = filepath.Join(dir, "GlossPop", "updates")
	}
	u.installWithoutAsking = os.Getenv("WAILSCARD_TEST_INSTALL_UPDATE") != ""
	return u
}

func (u *updateController) attach(app *application.App, tray *application.SystemTray) {
	u.app = app
	u.tray = tray
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		u.start()
	})
}

// addTopItems adds the (hidden) "install update" item at the top of the menu.
func (u *updateController) addTopItems(menu *application.Menu) {
	u.installItem = menu.Add("Update installieren …").SetHidden(true)
	u.installItem.OnClick(func(*application.Context) { u.offer() })
}

// addBottomItems adds "check now" and the automatic-check switch.
func (u *updateController) addBottomItems(menu *application.Menu) {
	label := "Nach Updates suchen …"
	if u.checker == nil {
		label = "Updates: " + u.why
	}
	u.checkItem = menu.Add(label).SetEnabled(u.checker != nil)
	u.checkItem.OnClick(func(*application.Context) { go u.check(true) })

	u.autoItem = menu.AddCheckbox("Automatisch nach Updates suchen", false).
		SetEnabled(u.checker != nil && u.prefs != nil)
	u.autoItem.OnClick(func(*application.Context) { u.setAuto(u.autoItem.Checked()) })
}

// start runs once the app is up: clean up after a previous update and start
// the automatic check if the user turned it on.
func (u *updateController) start() {
	if u.bundle != "" {
		if err := updater.Cleanup(u.bundle); err != nil {
			u.log.Warn("clean up after update", "error", err)
		}
	}
	u.log.Info("updates", "bundle", u.bundle, "check", u.checker != nil, "reason", u.why)
	if u.checker == nil || u.prefs == nil {
		return
	}
	on, err := u.prefs.UpdateCheck(context.Background())
	if err != nil {
		u.log.Error("read update setting", "error", err)
		return
	}
	u.autoItem.SetChecked(on)
	if on {
		u.startAuto()
	}
}

func (u *updateController) setAuto(on bool) {
	if err := u.prefs.SetUpdateCheck(context.Background(), on); err != nil {
		u.log.Error("save update setting", "error", err)
		u.autoItem.SetChecked(!on)
		return
	}
	u.log.Info("automatic update check", "on", on)
	if on {
		u.startAuto()
	} else {
		u.stopAutoCheck()
	}
}

func (u *updateController) startAuto() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.stopAuto != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.stopAuto = cancel
	go func() {
		wait := firstCheckDelay
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			u.check(false)
			wait = checkInterval
		}
	}()
}

func (u *updateController) stopAutoCheck() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.stopAuto != nil {
		u.stopAuto()
		u.stopAuto = nil
	}
}

// check asks the feed. manual: the user clicked "check now" and gets an
// answer either way; the automatic check stays silent unless it finds one,
// and then only marks the menu ("GP ↑" plus the install item).
func (u *updateController) check(manual bool) {
	if u.checker == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	up, err := u.checker.Check(ctx)
	if err != nil {
		u.log.Warn("update check failed", "manual", manual, "error", err)
		if manual {
			u.app.Dialog.Error().
				SetTitle("Suche nach Updates fehlgeschlagen").
				SetMessage(fmt.Sprintf("GlossPop konnte nicht prüfen, ob es eine neue Version gibt.\n\n%v", err)).
				Show()
		}
		return
	}
	if up == nil {
		u.log.Info("no update", "current", u.checker.Current.String())
		if manual {
			u.app.Dialog.Info().
				SetTitle("GlossPop ist aktuell").
				SetMessage(fmt.Sprintf("Du verwendest die neueste Version (%s).", u.checker.Current)).
				Show()
		}
		return
	}

	u.log.Info("update available", "current", u.checker.Current.String(), "new", up.Version.String())
	u.mu.Lock()
	u.available = up
	u.mu.Unlock()
	u.installItem.SetLabel(fmt.Sprintf("Update auf %s installieren …", up.Version)).SetHidden(false)
	u.tray.SetLabel(trayLabelUpdate)
	if manual || u.installWithoutAsking {
		u.offer()
	}
}

// offer asks whether to install the available update. Nothing is downloaded
// before the user says yes.
func (u *updateController) offer() {
	u.mu.Lock()
	up := u.available
	u.mu.Unlock()
	if up == nil {
		return
	}
	if u.installWithoutAsking {
		go u.install()
		return
	}

	d := u.app.Dialog.Question().
		SetTitle(fmt.Sprintf("GlossPop %s ist verfügbar", up.Version)).
		SetMessage(fmt.Sprintf("Installiert ist %s. GlossPop lädt das Update, ersetzt die App und startet neu.", u.checker.Current))
	install := d.AddButton("Installieren und neu starten").OnClick(func() { go u.install() })
	if up.Manifest.ReleaseURL != "" {
		d.AddButton("Versionshinweise").OnClick(func() { u.openURL(up.Manifest.ReleaseURL) })
	}
	later := d.AddButton("Später")
	d.SetDefaultButton(install)
	d.SetCancelButton(later)
	d.Show()
}

// install downloads, checks and installs the update, then relaunches.
func (u *updateController) install() {
	u.mu.Lock()
	up := u.available
	if u.busy || up == nil {
		u.mu.Unlock()
		return
	}
	u.busy = true
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		u.busy = false
		u.mu.Unlock()
	}()

	if u.bundle == "" {
		u.fail(up, updater.ErrNotBundle)
		return
	}
	u.log.Info("installing update", "version", up.Version.String(), "bundle", u.bundle)
	u.installItem.SetLabel("Update wird geladen …").SetEnabled(false)
	ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
	defer cancel()

	archive, err := updater.Download(ctx, nil, up, u.cache)
	if err != nil {
		u.fail(up, err)
		return
	}
	defer os.Remove(archive)

	u.installItem.SetLabel("Update wird installiert …")
	if err := updater.Install(ctx, archive, u.bundle, up.Version); err != nil {
		u.fail(up, err)
		return
	}
	u.log.Info("update installed, relaunching", "version", up.Version.String())
	if err := updater.Relaunch(u.bundle); err != nil {
		u.log.Error("relaunch", "error", err)
		u.app.Dialog.Info().
			SetTitle("Update installiert").
			SetMessage(fmt.Sprintf("GlossPop %s ist installiert. Bitte GlossPop neu starten.", up.Version)).
			Show()
	}
	u.app.Quit()
}

func (u *updateController) fail(up *updater.Update, err error) {
	u.log.Error("update failed", "version", up.Version.String(), "error", err)
	u.installItem.SetLabel(fmt.Sprintf("Update auf %s installieren …", up.Version)).SetEnabled(true)

	msg := fmt.Sprintf("Das Update auf %s wurde nicht installiert, die bisherige Version bleibt.\n\n%v", up.Version, err)
	switch {
	case errors.Is(err, updater.ErrNotWritable):
		msg = "GlossPop darf sich an seinem Ort nicht selbst ersetzen. Läuft es direkt aus dem DMG? " +
			"Dann GlossPop zuerst in den Ordner „Programme“ ziehen und von dort starten."
	case errors.Is(err, updater.ErrNotBundle):
		msg = "Updates lassen sich nur in der installierten App (GlossPop.app) einspielen, nicht in einem Entwicklungs-Build."
	}
	if u.installWithoutAsking {
		return // test run: no dialog nobody can click
	}
	d := u.app.Dialog.Error().SetTitle("Update fehlgeschlagen").SetMessage(msg)
	if up.Manifest.ReleaseURL != "" {
		d.AddButton("Release-Seite öffnen").OnClick(func() { u.openURL(up.Manifest.ReleaseURL) })
	}
	d.SetCancelButton(d.AddButton("OK"))
	d.Show()
}

func (u *updateController) openURL(url string) {
	if err := u.app.Browser.OpenURL(url); err != nil {
		u.log.Error("open url", "url", url, "error", err)
	}
}
