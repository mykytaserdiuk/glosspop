package main

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"glosspop/internal/app"
	"glosspop/internal/i18n"
	"glosspop/internal/scheduler"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// trayMenu is the menu bar menu. Without developer mode there is no way to
// call up a card: cards only come on the schedule.
type trayMenu struct {
	log     *slog.Logger
	tx      i18n.Catalog
	menu    *application.Menu
	install *application.MenuItem // shown when an update is available
	status  *application.MenuItem
	noCard  *application.MenuItem // why the last card could not be shown
	resume  *application.MenuItem
	pause   []*application.MenuItem
	dev     []*application.MenuItem
}

func newTrayMenu(log *slog.Logger, tx i18n.Catalog, a *application.App, ctrl *app.Controller, settings *settingsWindow) *trayMenu {
	ctx := context.Background()
	m := &trayMenu{log: log, tx: tx, menu: a.NewMenu()}
	m.install = m.menu.Add(tx.T("tray.update_install")).SetHidden(true)
	m.status = m.menu.Add("").SetEnabled(false)
	m.noCard = m.menu.Add("").SetEnabled(false).SetHidden(true)
	m.menu.AddSeparator()

	pauseFor := func(label string, until func() time.Time) {
		item := m.menu.Add(label)
		item.OnClick(func(*application.Context) { go ctrl.Pause(ctx, until()) })
		m.pause = append(m.pause, item)
	}
	pauseFor(tx.T("tray.pause_30m"), func() time.Time { return time.Now().Add(30 * time.Minute) })
	pauseFor(tx.T("tray.pause_1h"), func() time.Time { return time.Now().Add(time.Hour) })
	pauseFor(tx.T("tray.pause_tomorrow"), func() time.Time { return scheduler.StartOfNextDay(time.Now()) })
	pauseFor(tx.T("tray.pause_indefinitely"), func() time.Time { return time.Time{} })
	m.resume = m.menu.Add(tx.T("tray.resume")).SetHidden(true)
	m.resume.OnClick(func(*application.Context) { go ctrl.Resume() })

	// Developer mode only (settings.DevMode). The controller refuses as well.
	m.dev = []*application.MenuItem{
		m.menu.Add(tx.T("tray.developer")).SetEnabled(false),
		m.menu.Add(tx.T("tray.show_now")),
		m.menu.Add(tx.T("tray.show_in_5s")),
	}
	m.dev[1].OnClick(func(*application.Context) {
		go func() {
			if err := ctrl.ShowNow(ctx); err != nil {
				log.Warn("show card on demand", "error", err)
			}
		}()
	})
	m.dev[2].OnClick(func(*application.Context) {
		time.AfterFunc(5*time.Second, func() {
			if err := ctrl.ShowNow(ctx); err != nil {
				log.Warn("show card on demand (5 s)", "error", err)
			}
		})
	})

	m.menu.AddSeparator()
	m.menu.Add(tx.T("tray.settings")).SetAccelerator("CmdOrCtrl+,").
		OnClick(func(*application.Context) { settings.Show() })
	m.menu.Add(tx.T("tray.quit")).SetAccelerator("CmdOrCtrl+Q").
		OnClick(func(*application.Context) { a.Quit() })
	return m
}

// update shows the schedule and the items that fit the state.
func (m *trayMenu) update(s app.Status) {
	paused := s.Schedule.State == scheduler.Paused
	switch {
	case paused && s.Schedule.PausedUntil.IsZero():
		m.status.SetLabel(m.tx.T("tray.status.paused"))
	case paused:
		m.status.SetLabel(m.tx.T("tray.status.paused_until", "time", m.clock(s.Schedule.PausedUntil)))
	case s.CardVisible:
		m.status.SetLabel(m.tx.T("tray.status.card_visible"))
	default:
		m.status.SetLabel(m.tx.T("tray.status.next", "time", m.clock(s.Schedule.Due)))
	}
	if text := m.noCardText(s.NoCard); text != "" {
		m.noCard.SetLabel(text)
		m.noCard.SetHidden(false)
	} else {
		m.noCard.SetHidden(true)
	}
	m.resume.SetHidden(!paused)
	for _, item := range m.pause {
		item.SetHidden(paused)
	}
	for _, item := range m.dev {
		item.SetHidden(!s.DevMode)
	}
}

// noCardText explains why no card came; empty if one could be shown.
func (m *trayMenu) noCardText(r app.NoCardReason) string {
	switch r {
	case app.NoCardDailyLimit:
		return m.tx.T("tray.no_card.daily_limit")
	case app.NoCardTooFew:
		return m.tx.T("tray.no_card.too_few")
	case app.NoCardPaused:
		return m.tx.T("tray.no_card.paused")
	default:
		return ""
	}
}

// clock formats a time as "14:35", with the weekday if it is not today.
func (m *trayMenu) clock(t time.Time) string {
	if t.Format("20060102") != time.Now().Format("20060102") {
		return m.tx.T("weekday."+strconv.Itoa(int(t.Weekday()))) + " " + t.Format("15:04")
	}
	return t.Format("15:04")
}
