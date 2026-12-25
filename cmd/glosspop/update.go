package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"glosspop/internal/i18n"
	"glosspop/internal/updater"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// updateFeedURL is the update.json of the latest release, set at build time
// by scripts/build-macos-app.sh and scripts/build-windows-exe.sh. Empty in dev builds: then there is no update
// check. GLOSSPOP_UPDATE_FEED overrides it (e.g. a local test server).
var updateFeedURL = ""

const (
	firstCheckDelay = 10 * time.Second
	checkInterval   = 24 * time.Hour
	checkTimeout    = 30 * time.Second
	installTimeout  = 10 * time.Minute
	trayLabel       = ""
	trayLabelUpdate = "↑"
)

// updateController wires internal/updater into the app: a manual check, the
// opt-in automatic check (settings.UpdateCheck) and "install" – only after
// the user clicks it, never on its own.
type updateController struct {
	log     *slog.Logger
	checker *updater.Checker // nil: dev build or no feed
	why     string           // reason when checker is nil
	bundle  string           // installed .app or .exe; "" when not running from one
	cache   string           // download folder

	tx          i18n.Catalog // UI texts; set before start
	app         *application.App
	tray        *application.SystemTray
	installItem *application.MenuItem
	beforeQuit  func() // hide windows before relaunch

	// checking is held while a check is running: one check at a time.
	checking busyFlag
	offering busyFlag

	mu        sync.Mutex
	available *updater.Update
	busy      bool
	phase     string // "downloading" or "installing" while install runs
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
		u.why = "update.why_dev" // text key, shown via tx
	case feed == "":
		u.why = "update.why_no_feed"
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

// installedBundle returns what GlossPop runs from and an update replaces:
// the .app on macOS, the .exe on Windows; "" for a development build.
func installedBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return ""
	}
	b, _ := updater.AppPath(exe)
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

// checkStatus is what the settings window shows about updates. Status is
// "current" or "update" after a check, "downloading" or "installing" while an
// update is being installed, and "idle" when nothing is known yet.
type checkStatus struct {
	Status  string `json:"status"`
	Current string `json:"current"`
	Version string `json:"version,omitempty"`
}

// checkNow is the "check for updates" button: it waits for the feed (with
// checkTimeout) and returns the answer or the error for the settings window.
func (u *updateController) checkNow() (any, error) {
	if u.checker == nil {
		return nil, errors.New(u.tx.T("update.unavailable", "reason", u.tx.T(u.why)))
	}
	if !u.checking.tryStart() {
		return nil, errors.New(u.tx.T("update.check_running"))
	}
	defer u.checking.done()
	if st := u.status(); st.Status == phaseDownloading || st.Status == phaseInstalling {
		return st, nil // no new check (and no second offer) during an install
	}
	up, err := u.check()
	if err != nil {
		return nil, errors.New(u.tx.T("update.check_failed", "error", err.Error()))
	}
	if up == nil {
		return checkStatus{Status: "current", Current: u.checker.Current.String()}, nil
	}
	u.offer()
	return checkStatus{Status: "update", Current: u.checker.Current.String(), Version: up.Version.String()}, nil
}

const (
	phaseDownloading = "downloading"
	phaseInstalling  = "installing"
)

// status is the "update-status" action: the settings window asks it so it
// can say that an update is being downloaded or installed instead of still
// showing it as available.
func (u *updateController) status() checkStatus {
	st := checkStatus{Status: "idle"}
	if u.checker != nil {
		st.Current = u.checker.Current.String()
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.available == nil {
		return st
	}
	st.Version = u.available.Version.String()
	st.Status = "update"
	if u.phase != "" {
		st.Status = u.phase
	}
	return st
}

func (u *updateController) setPhase(phase string) {
	u.mu.Lock()
	u.phase = phase
	u.mu.Unlock()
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
			u.check()
			wait = checkInterval
		}
	}()
}

// check asks the feed. Errors are only logged here: the automatic check stays
// silent, a manual check returns the error to the settings window. An update
// only marks the menu ("↑" next to the icon on macOS, the tooltip on Windows,
// plus the install item).
func (u *updateController) check() (*updater.Update, error) {
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	up, err := u.checker.Check(ctx)
	if err != nil {
		u.log.Warn("update check failed", "error", err)
		return nil, err
	}
	if up == nil {
		u.log.Info("no update", "current", u.checker.Current.String())
		return nil, nil
	}
	u.log.Info("update available", "current", u.checker.Current.String(), "new", up.Version.String())
	u.mu.Lock()
	u.available = up
	u.mu.Unlock()
	u.installItem.SetLabel(u.tx.T("update.install_version", "version", up.Version.String())).SetHidden(false)
	u.tray.SetLabel(trayLabelUpdate)
	u.tray.SetTooltip(u.tx.T("tray.tooltip_update", "version", up.Version.String()))
	return up, nil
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
		SetTitle(u.tx.T("update.available_title", "version", up.Version.String())).
		SetMessage(u.tx.T("update.available_message", "current", u.checker.Current.String()))
	install := d.AddButton(u.tx.T("update.install_restart")).OnClick(func() {
		u.offering.done()
		go u.install()
	})
	if up.Manifest.ReleaseURL != "" {
		d.AddButton(u.tx.T("update.release_notes")).OnClick(func() {
			u.offering.done()
			u.openURL(up.Manifest.ReleaseURL)
		})
	}
	later := d.AddButton(u.tx.T("update.later")).OnClick(u.offering.done)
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
		u.phase = ""
		u.mu.Unlock()
	}()

	if u.bundle == "" {
		u.fail(up, updater.ErrNotBundle)
		return
	}
	u.log.Info("installing update", "version", up.Version.String(), "bundle", u.bundle)
	u.setPhase(phaseDownloading)
	u.installItem.SetLabel(u.tx.T("update.downloading")).SetEnabled(false)
	ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
	defer cancel()

	archive, err := updater.Download(ctx, nil, up, u.cache)
	if err != nil {
		u.fail(up, err)
		return
	}
	defer os.Remove(archive)

	u.setPhase(phaseInstalling)
	u.installItem.SetLabel(u.tx.T("update.installing"))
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
		u.app.Dialog.Info().SetTitle(u.tx.T("update.installed_title")).
			SetMessage(u.tx.T("update.installed_message", "version", up.Version.String())).Show()
	}
	u.app.Quit()
}

func (u *updateController) fail(up *updater.Update, err error) {
	u.log.Error("update failed", "version", up.Version.String(), "error", err)
	u.installItem.SetLabel(u.tx.T("update.install_version", "version", up.Version.String())).SetEnabled(true)

	msg := u.tx.T("update.failed_message", "version", up.Version.String(), "error", err.Error())
	switch {
	case errors.Is(err, updater.ErrNotWritable):
		msg = u.tx.T("update.not_writable")
	case errors.Is(err, updater.ErrNotBundle):
		msg = u.tx.T("update.unsupported")
	}
	d := u.app.Dialog.Error().SetTitle(u.tx.T("update.failed_title")).SetMessage(msg)
	if up.Manifest.ReleaseURL != "" {
		d.AddButton(u.tx.T("update.open_release")).OnClick(func() { u.openURL(up.Manifest.ReleaseURL) })
	}
	d.SetCancelButton(d.AddButton(u.tx.T("common.ok")))
	d.Show()
}

func (u *updateController) openURL(url string) {
	if err := u.app.Browser.OpenURL(url); err != nil {
		u.log.Error("open url", "url", url, "error", err)
	}
}
