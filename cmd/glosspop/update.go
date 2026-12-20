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

	"glosspop/internal/updater"

	"github.com/wailsapp/wails/v3/pkg/application"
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

// updateController wires internal/updater into the app: a manual check, the
// opt-in automatic check (settings.UpdateCheck) and "install" – only after
// the user clicks it, never on its own.
type updateController struct {
	log     *slog.Logger
	checker *updater.Checker // nil: dev build or no feed
	why     string           // reason when checker is nil
	bundle  string           // installed .app; "" when not running from one
	cache   string           // download folder

	app         *application.App
	tray        *application.SystemTray
	installItem *application.MenuItem
	beforeQuit  func() // hide windows before relaunch

	// checking is held from a manual check until its answer is dismissed,
	// offering while the install question is shown: one of each at a time.
	checking busyFlag
	offering busyFlag

	mu        sync.Mutex
	available *updater.Update
	busy      bool
	stopAuto  context.CancelFunc
}

// busyFlag lets only one caller in until done is called.
type busyFlag struct {
	mu sync.Mutex
	on bool
}

// tryStart reports whether the caller may go ahead; it then owns the flag.
func (b *busyFlag) tryStart() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.on {
		return false
	}
	b.on = true
	return true
}

func (b *busyFlag) done() {
	b.mu.Lock()
	b.on = false
	b.mu.Unlock()
}

func newUpdateController(log *slog.Logger, current, feed, bundle string) *updateController {
	u := &updateController{log: log, bundle: bundle}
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
	if dir, err := os.UserCacheDir(); err == nil {
		u.cache = filepath.Join(dir, "GlossPop", "updates")
	}
	return u
}

// installedBundle returns the .app GlossPop runs from, or "".
func installedBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return ""
	}
	b, _ := updater.BundlePath(exe)
	return b
}

// start cleans up after a previous update and applies the setting.
func (u *updateController) start(app *application.App, tray *application.SystemTray, install *application.MenuItem, auto bool) {
	u.app, u.tray, u.installItem = app, tray, install
	install.OnClick(func(*application.Context) { go u.offer() })
	if u.bundle != "" {
		if err := updater.Cleanup(u.bundle); err != nil {
			u.log.Warn("clean up after update", "error", err)
		}
	}
	u.log.Info("updates", "bundle", u.bundle, "check", u.checker != nil, "reason", u.why)
	u.setAuto(auto)
}

// checkNow is the "check for updates" button: the user gets an answer either
// way. Further clicks are ignored until that answer is dismissed.
func (u *updateController) checkNow() error {
	if u.checker == nil {
		return errors.New("Updates: " + u.why)
	}
	if !u.checking.tryStart() {
		u.log.Info("update check already running")
		return nil
	}
	go u.check(true)
	return nil
}

// setAuto starts or stops the automatic check.
func (u *updateController) setAuto(on bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !on || u.checker == nil {
		if u.stopAuto != nil {
			u.stopAuto()
			u.stopAuto = nil
		}
		return
	}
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

// check asks the feed. The automatic check stays silent unless it finds an
// update, and then only marks the menu ("GP ↑" plus the install item).
// A manual check must own u.checking; it is released when the check finishes,
// so that losing window focus during the HTTP request does not permanently
// block "check for updates".
func (u *updateController) check(manual bool) {
	if manual {
		defer u.checking.done()
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	up, err := u.checker.Check(ctx)
	if err != nil {
		u.log.Warn("update check failed", "manual", manual, "error", err)
		if manual {
			u.showCheckResult(u.app.Dialog.Error().SetTitle("Suche nach Updates fehlgeschlagen").
				SetMessage(fmt.Sprintf("GlossPop konnte nicht prüfen, ob es eine neue Version gibt.\n\n%v", err)))
		}
		return
	}
	if up == nil {
		u.log.Info("no update", "current", u.checker.Current.String())
		if manual {
			u.showCheckResult(u.app.Dialog.Info().SetTitle("GlossPop ist aktuell").
				SetMessage(fmt.Sprintf("Du verwendest die neueste Version (%s).", u.checker.Current)))
		}
		return
	}
	u.log.Info("update available", "current", u.checker.Current.String(), "new", up.Version.String())
	u.mu.Lock()
	u.available = up
	u.mu.Unlock()
	u.installItem.SetLabel(fmt.Sprintf("Update auf %s installieren …", up.Version)).SetHidden(false)
	u.tray.SetLabel(trayLabelUpdate)
	if manual {
		u.offer()
	}
}

// showCheckResult shows the answer to a manual check and allows the next
// check once it is dismissed. Wails only reports clicks on buttons added
// here, hence the explicit OK.
func (u *updateController) showCheckResult(d *application.MessageDialog) {
	ok := d.AddButton("OK")
	d.SetDefaultButton(ok)
	d.SetCancelButton(ok)
	d.Show()
}

// offer asks whether to install the available update. Nothing is downloaded
// before the user says yes.
func (u *updateController) offer() {
	u.mu.Lock()
	up := u.available
	u.mu.Unlock()
	if up == nil || !u.offering.tryStart() {
		return
	}
	d := u.app.Dialog.Question().
		SetTitle(fmt.Sprintf("GlossPop %s ist verfügbar", up.Version)).
		SetMessage(fmt.Sprintf("Installiert ist %s. GlossPop lädt das Update, ersetzt die App und startet neu.", u.checker.Current))
	install := d.AddButton("Installieren und neu starten").OnClick(func() {
		u.offering.done()
		go u.install()
	})
	if up.Manifest.ReleaseURL != "" {
		d.AddButton("Versionshinweise").OnClick(func() {
			u.offering.done()
			u.openURL(up.Manifest.ReleaseURL)
		})
	}
	later := d.AddButton("Später").OnClick(u.offering.done)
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
	if u.beforeQuit != nil {
		u.beforeQuit()
	}
	if err := updater.Relaunch(u.bundle); err != nil {
		u.log.Error("relaunch", "error", err)
		u.app.Dialog.Info().SetTitle("Update installiert").
			SetMessage(fmt.Sprintf("GlossPop %s ist installiert. Bitte GlossPop neu starten.", up.Version)).Show()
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
