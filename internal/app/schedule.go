package app

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"glosspop/internal/scheduler"
	"glosspop/internal/settings"
	"glosspop/internal/store"
)

// Days the schedule preview may cover.
const (
	previewDaysDefault = 7
	previewDaysMax     = 14
)

// schedulePreview is what the settings window draws as a timeline: per day
// the segments in which cards may appear or why not, plus the calendar
// events and own blocks to list and edit. Times are Unix seconds.
type schedulePreview struct {
	Now            int64            `json:"now"`
	State          string           `json:"state"`       // waiting | showing | paused
	Next           int64            `json:"next"`        // next planned card while waiting, else 0
	PausedUntil    int64            `json:"pausedUntil"` // 0 while not paused or paused until resumed
	Days           []previewDay     `json:"days"`
	Events         []previewEvent   `json:"events"` // calendar events in the range, ignored ones included
	Series         []calendarSeries `json:"series"` // every event series with an occurrence still ahead
	Blocks         []blockView      `json:"blocks"`
	CalendarEvents int              `json:"calendarEvents"` // all stored occurrences
}

type previewDay struct {
	Date     string           `json:"date"` // YYYY-MM-DD, local
	Segments []previewSegment `json:"segments"`
}

type previewSegment struct {
	Start int64          `json:"start"`
	End   int64          `json:"end"`
	Kind  scheduler.Kind `json:"kind"`
}

type previewEvent struct {
	UID           string `json:"uid"`
	Title         string `json:"title"`
	Start         int64  `json:"start"`
	End           int64  `json:"end"`
	Ignored       bool   `json:"ignored"`
	SeriesIgnored bool   `json:"seriesIgnored"`
}

type calendarSeries struct {
	UID          string `json:"uid"`
	Title        string `json:"title"`
	Count        int    `json:"count"`        // occurrences still ahead
	IgnoredCount int    `json:"ignoredCount"` // of those, ignored
	Next         int64  `json:"next"`         // start of the next occurrence
	NextEnd      int64  `json:"nextEnd"`
	Ignored      bool   `json:"ignored"` // the whole series
}

type blockView struct {
	ID       int64  `json:"id"`
	Weekdays []int  `json:"weekdays"` // weekly block when not empty (0 = Sunday)
	From     string `json:"from"`     // weekly: HH:MM
	To       string `json:"to"`
	Start    int64  `json:"start"` // one-off block
	End      int64  `json:"end"`
	Label    string `json:"label"`
}

func blockViewOf(b store.ScheduleBlock) blockView {
	v := blockView{ID: b.ID, Weekdays: []int{}, Label: b.Label}
	if !b.Weekly() {
		v.Start, v.End = b.Start.Unix(), b.End.Unix()
		return v
	}
	for _, d := range b.Weekdays {
		v.Weekdays = append(v.Weekdays, int(d))
	}
	v.From, v.To = clock(b.FromMin), clock(b.ToMin)
	return v
}

func clock(min int) string { return fmt.Sprintf("%02d:%02d", min/60, min%60) }

// previewRange parses ?from=YYYY-MM-DD&days=N: local midnight of from
// (default today) and the number of days (default 7, at most 14).
func previewRange(q map[string][]string, now time.Time) (time.Time, int, error) {
	y, m, d := now.In(time.Local).Date()
	from := time.Date(y, m, d, 0, 0, 0, 0, time.Local)
	if v := first(q["from"]); v != "" {
		t, err := time.ParseInLocation(time.DateOnly, v, time.Local)
		if err != nil {
			return time.Time{}, 0, fmt.Errorf("from must be a date YYYY-MM-DD, got %q", v)
		}
		from = t
	}
	days := previewDaysDefault
	if v := first(q["days"]); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > previewDaysMax {
			return time.Time{}, 0, fmt.Errorf("days must be 1–%d", previewDaysMax)
		}
		days = n
	}
	return from, days, nil
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return strings.TrimSpace(v[0])
}

func (a *API) schedulePreview(w http.ResponseWriter, r *http.Request) {
	now := a.Ctrl.Now()
	from, days, err := previewRange(r.URL.Query(), now)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	p := schedulePreview{Now: now.Unix(), Days: []previewDay{}, Events: []previewEvent{}, Series: []calendarSeries{}, Blocks: []blockView{}}
	to := from
	for i := range days {
		dayStart := time.Date(from.Year(), from.Month(), from.Day()+i, 0, 0, 0, 0, time.Local)
		dayEnd := time.Date(from.Year(), from.Month(), from.Day()+i+1, 0, 0, 0, 0, time.Local)
		segs, st, err := a.Ctrl.Timeline(dayStart, dayEnd)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if i == 0 {
			p.State = st.Schedule.State.String()
			if st.Schedule.State == scheduler.Waiting {
				p.Next = st.Schedule.Due.Unix()
			}
			if !st.Schedule.PausedUntil.IsZero() {
				p.PausedUntil = st.Schedule.PausedUntil.Unix()
			}
		}
		// The date from noon: where midnight does not exist (DST change at
		// 00:00), dayStart falls on the evening before.
		noon := time.Date(from.Year(), from.Month(), from.Day()+i, 12, 0, 0, 0, time.Local)
		day := previewDay{Date: noon.Format(time.DateOnly), Segments: make([]previewSegment, 0, len(segs))}
		for _, s := range segs {
			day.Segments = append(day.Segments, previewSegment{Start: s.Start.Unix(), End: s.End.Unix(), Kind: s.Kind})
		}
		p.Days = append(p.Days, day)
		to = dayEnd
	}

	events, err := a.Store.CalendarEvents(r.Context())
	if err != nil {
		a.Log.Error("load calendar events", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	p.CalendarEvents = len(events)
	series := map[string]*calendarSeries{}
	for _, e := range events {
		if e.End.After(from) && e.Start.Before(to) {
			p.Events = append(p.Events, previewEvent{UID: e.UID, Title: e.Title, Start: e.Start.Unix(), End: e.End.Unix(),
				Ignored: e.Ignored, SeriesIgnored: e.SeriesIgnored})
		}
		if !e.End.After(now) {
			continue
		}
		s := series[e.UID]
		if s == nil { // events come ordered by start: the first one ahead is the next
			s = &calendarSeries{UID: e.UID, Title: e.Title, Next: e.Start.Unix(), NextEnd: e.End.Unix(), Ignored: e.SeriesIgnored}
			series[e.UID] = s
		}
		s.Count++
		if e.Ignored {
			s.IgnoredCount++
		}
	}
	for _, s := range series {
		p.Series = append(p.Series, *s)
	}
	slices.SortFunc(p.Series, func(x, y calendarSeries) int {
		return cmp.Or(cmp.Compare(x.Next, y.Next), strings.Compare(x.Title, y.Title))
	})

	blocks, err := a.Store.ScheduleBlocks(r.Context())
	if err != nil {
		a.Log.Error("load schedule blocks", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for _, b := range blocks {
		p.Blocks = append(p.Blocks, blockViewOf(b))
	}
	writeJSON(w, p)
}

// ignoreInput ignores or restores calendar events: one occurrence (start)
// or, with start 0, the whole series.
type ignoreInput struct {
	UID     string `json:"uid"`
	Start   int64  `json:"start"`
	Ignored bool   `json:"ignored"`
}

func (a *API) ignoreCalendarEvent(w http.ResponseWriter, r *http.Request) {
	var in ignoreInput
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.UID) > 1024 || in.Start < 0 {
		writeError(w, http.StatusBadRequest, errors.New("invalid event"))
		return
	}
	var start time.Time
	if in.Start != 0 {
		start = time.Unix(in.Start, 0)
	}
	if err := a.Store.SetCalendarIgnored(r.Context(), in.UID, start, in.Ignored); err != nil {
		a.Log.Error("ignore calendar event", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// The UID and title are the user's data: log only what kind of change it was.
	a.Log.Info("calendar event ignore changed", "series", in.Start == 0, "ignored", in.Ignored)
	a.reloadSchedule(w, r)
}

func (a *API) clearCalendar(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.ClearCalendar(r.Context()); err != nil {
		a.Log.Error("clear calendar", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	a.Log.Info("calendar removed")
	a.reloadSchedule(w, r)
}

// blockInput is a new own block: weekly on Weekdays, or once on Date. To at
// or before From ends on the next day.
type blockInput struct {
	Weekdays []int  `json:"weekdays"`
	Date     string `json:"date"` // YYYY-MM-DD, one-off blocks only
	From     string `json:"from"` // HH:MM
	To       string `json:"to"`
	Label    string `json:"label"`
}

func (in blockInput) block() (store.ScheduleBlock, error) {
	from, err := settings.ParseClock(in.From)
	if err != nil {
		return store.ScheduleBlock{}, fmt.Errorf("from: %w", err)
	}
	to, err := settings.ParseClock(in.To)
	if err != nil {
		return store.ScheduleBlock{}, fmt.Errorf("to: %w", err)
	}
	b := store.ScheduleBlock{Label: strings.TrimSpace(in.Label)}
	if len(in.Weekdays) > 0 {
		for _, d := range in.Weekdays {
			if d < 0 || d > 6 {
				return store.ScheduleBlock{}, fmt.Errorf("weekday %d out of range", d)
			}
			if !slices.Contains(b.Weekdays, time.Weekday(d)) {
				b.Weekdays = append(b.Weekdays, time.Weekday(d))
			}
		}
		b.FromMin, b.ToMin = from, to
		return b, b.Validate()
	}
	day, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(in.Date), time.Local)
	if err != nil {
		return store.ScheduleBlock{}, errors.New("date must be YYYY-MM-DD")
	}
	at := func(min, plusDays int) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day()+plusDays, min/60, min%60, 0, 0, time.Local)
	}
	b.Start, b.End = at(from, 0), at(to, 0)
	if to <= from {
		b.End = at(to, 1)
	}
	return b, b.Validate()
}

func (a *API) addBlock(w http.ResponseWriter, r *http.Request) {
	var in blockInput
	if !readJSON(w, r, &in) {
		return
	}
	b, err := in.block()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id, err := a.Store.AddScheduleBlock(r.Context(), b, a.Ctrl.Now())
	if err != nil {
		a.Log.Error("add schedule block", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	a.Log.Info("schedule block added", "id", id, "weekly", b.Weekly())
	if err := a.Ctrl.ReloadSchedule(r.Context()); err != nil {
		a.Log.Error("reload schedule", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]int64{"id": id})
}

func (a *API) deleteBlock(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid block id"))
		return
	}
	if err := a.Store.DeleteScheduleBlock(r.Context(), id); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrBlockNotFound) {
			code = http.StatusNotFound
		}
		writeError(w, code, err)
		return
	}
	a.Log.Info("schedule block removed", "id", id)
	a.reloadSchedule(w, r)
}

// reloadSchedule replans with the changed calendar or blocks and answers 204.
func (a *API) reloadSchedule(w http.ResponseWriter, r *http.Request) {
	if err := a.Ctrl.ReloadSchedule(r.Context()); err != nil {
		a.Log.Error("reload schedule", "error", err)
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
