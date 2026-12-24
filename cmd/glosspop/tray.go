package main

import (
	"context"
	"log/slog"
	"time"

	"glosspop/internal/app"
	"glosspop/internal/scheduler"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// trayMenu is the menu bar menu. Without developer mode there is no way to
// call up a card: cards only come on the schedule.
type trayMenu struct {
	log     *slog.Logger
	menu    *application.Menu
	install *application.MenuItem // shown when an update is available
	status  *application.MenuItem
	resume  *application.MenuItem
	pause   []*application.MenuItem
	dev     []*application.MenuItem
}

func newTrayMenu(log *slog.Logger, a *application.App, ctrl *app.Controller, settings *settingsWindow) *trayMenu {
	ctx := context.Background()
	m := &trayMenu{log: log, menu: a.NewMenu()}
	m.install = m.menu.Add("Update installieren …").SetHidden(true)
	m.status = m.menu.Add("").SetEnabled(false)
	m.menu.AddSeparator()

	pauseFor := func(label string, until func() time.Time) {
		item := m.menu.Add(label)
		item.OnClick(func(*application.Context) { go ctrl.Pause(ctx, until()) })
		m.pause = append(m.pause, item)
	}
	pauseFor("30 Minuten pausieren", func() time.Time { return time.Now().Add(30 * time.Minute) })
	pauseFor("1 Stunde pausieren", func() time.Time { return time.Now().Add(time.Hour) })
	pauseFor("Bis morgen pausieren", func() time.Time { return scheduler.StartOfNextDay(time.Now()) })
	pauseFor("Pausieren bis auf Weiteres", func() time.Time { return time.Time{} })
	m.resume = m.menu.Add("Fortsetzen").SetHidden(true)
	m.resume.OnClick(func(*application.Context) { go ctrl.Resume() })

	// Developer mode only (settings.DevMode). The controller refuses as well.
	m.dev = []*application.MenuItem{
		m.menu.Add("Entwickler").SetEnabled(false),
		m.menu.Add("Karte jetzt zeigen"),
		m.menu.Add("Karte in 5 s zeigen"),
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
	m.menu.Add("Einstellungen …").SetAccelerator("CmdOrCtrl+,").
		OnClick(func(*application.Context) { settings.Show() })
	m.menu.Add("GlossPop beenden").SetAccelerator("CmdOrCtrl+Q").
		OnClick(func(*application.Context) { a.Quit() })
	return m
}

// update shows the schedule and the items that fit the state.
func (m *trayMenu) update(s app.Status) {
	paused := s.Schedule.State == scheduler.Paused
	switch {
	case paused && s.Schedule.PausedUntil.IsZero():
		m.status.SetLabel("Pausiert")
	case paused:
		m.status.SetLabel("Pausiert bis " + clock(s.Schedule.PausedUntil))
	case s.CardVisible:
		m.status.SetLabel("Karte wird gezeigt")
	default:
		m.status.SetLabel("Nächste Karte gegen " + clock(s.Schedule.Due))
	}
	m.resume.SetHidden(!paused)
	for _, item := range m.pause {
		item.SetHidden(paused)
	}
	for _, item := range m.dev {
		item.SetHidden(!s.DevMode)
	}
}

// clock formats a time as "14:35", with the weekday if it is not today.
func clock(t time.Time) string {
	if t.Format("20060102") != time.Now().Format("20060102") {
		return [...]string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"}[t.Weekday()] + " " + t.Format("15:04")
	}
	return t.Format("15:04")
}
