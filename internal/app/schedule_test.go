package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"glosspop/internal/scheduler"
)

// local returns a local time in the week of Monday, 21 December 2026.
func local(day, hour, minute int) time.Time {
	return time.Date(2026, 12, 21+day, hour, minute, 0, 0, time.Local)
}

func (f *apiFixture) preview(t *testing.T, query string) schedulePreview {
	t.Helper()
	rec := f.do(t, http.MethodGet, "/api/schedule/preview"+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET preview%s = %d %s", query, rec.Code, rec.Body)
	}
	var p schedulePreview
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// kindAt returns the segment kind at t.
func (p schedulePreview) kindAt(t time.Time) scheduler.Kind {
	for _, d := range p.Days {
		for _, s := range d.Segments {
			if s.Start <= t.Unix() && t.Unix() < s.End {
				return s.Kind
			}
		}
	}
	return ""
}

func TestAPISchedulePreview(t *testing.T) {
	f := newAPIFixture(t) // now: Monday 21 Dec 2026, 12:00 UTC; quiet hours 22:00–08:00
	// Floating times are local: a weekly series on Tuesdays and a single event.
	cal := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\nUID:jour-fixe\r\nSUMMARY:Jour fixe\r\nDTSTART:20261222T100000\r\nDTEND:20261222T110000\r\n" +
		"RRULE:FREQ=WEEKLY;COUNT=3\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:arzt\r\nSUMMARY:Arzt\r\nDTSTART:20261223T150000\r\nDTEND:20261223T160000\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/calendar/import", strings.NewReader(cal)))
	if rec.Code != http.StatusOK {
		t.Fatalf("import = %d %s", rec.Code, rec.Body)
	}

	p := f.preview(t, "?from=2026-12-21&days=7")
	if len(p.Days) != 7 || p.Days[0].Date != "2026-12-21" || p.Days[6].Date != "2026-12-27" {
		t.Fatalf("days = %+v", p.Days)
	}
	if p.State != "waiting" || p.Next <= p.Now || p.CalendarEvents != 4 {
		t.Errorf("state %q, next %d, now %d, calendarEvents %d", p.State, p.Next, p.Now, p.CalendarEvents)
	}
	kinds := []struct {
		name string
		at   time.Time
		want scheduler.Kind
	}{
		{"night", local(1, 3, 0), scheduler.KindQuiet},
		{"jour fixe", local(1, 10, 30), scheduler.KindCalendar},
		{"after jour fixe", local(1, 11, 0), scheduler.KindFree},
		{"arzt", local(2, 15, 0), scheduler.KindCalendar},
	}
	for _, k := range kinds {
		if got := p.kindAt(k.at); got != k.want {
			t.Errorf("%s: kind = %q, want %q", k.name, got, k.want)
		}
	}
	if len(p.Events) != 2 || p.Events[0].Title != "Jour fixe" || p.Events[1].UID != "arzt" {
		t.Errorf("events in range = %+v", p.Events)
	}
	if len(p.Series) != 2 || p.Series[0].UID != "jour-fixe" || p.Series[0].Count != 3 ||
		p.Series[0].Next != local(1, 10, 0).Unix() || p.Series[1].Count != 1 {
		t.Errorf("series = %+v", p.Series)
	}

	// Ignore the whole series and one single event.
	for _, in := range []ignoreInput{{UID: "jour-fixe", Ignored: true}, {UID: "arzt", Start: local(2, 15, 0).Unix(), Ignored: true}} {
		if rec := f.do(t, http.MethodPut, "/api/calendar/ignore", in); rec.Code != http.StatusNoContent {
			t.Fatalf("ignore %+v = %d %s", in, rec.Code, rec.Body)
		}
	}
	p = f.preview(t, "?from=2026-12-21&days=7")
	if got := p.kindAt(local(1, 10, 30)); got != scheduler.KindFree {
		t.Errorf("ignored series still %q", got)
	}
	if got := p.kindAt(local(2, 15, 30)); got != scheduler.KindFree {
		t.Errorf("ignored event still %q", got)
	}
	if !p.Events[0].SeriesIgnored || !p.Events[1].Ignored || p.Events[1].SeriesIgnored ||
		!p.Series[0].Ignored || p.Series[0].IgnoredCount != 3 || p.Series[1].IgnoredCount != 1 {
		t.Errorf("ignore state: events %+v, series %+v", p.Events, p.Series)
	}

	// Own blocks: weekly on Monday, once on Thursday.
	var ids []int64
	for _, in := range []blockInput{
		{Weekdays: []int{1}, From: "12:00", To: "13:00", Label: "Mittag"},
		{Date: "2026-12-24", From: "14:00", To: "15:30"},
	} {
		rec := f.do(t, http.MethodPost, "/api/schedule/blocks", in)
		var out struct{ ID int64 }
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.ID == 0 {
			t.Fatalf("add block %+v = %d %s", in, rec.Code, rec.Body)
		}
		ids = append(ids, out.ID)
	}
	invalid := []blockInput{
		{Weekdays: []int{1}, From: "25:00", To: "13:00"},
		{Weekdays: []int{9}, From: "12:00", To: "13:00"},
		{Weekdays: []int{1}, From: "12:00", To: "12:00"},
		{Date: "24.12.2026", From: "12:00", To: "13:00"},
		{Date: "2026-12-24", From: "12:00", To: "13:00", Label: strings.Repeat("x", 61)},
	}
	for _, in := range invalid {
		if rec := f.do(t, http.MethodPost, "/api/schedule/blocks", in); rec.Code != http.StatusBadRequest {
			t.Errorf("invalid block %+v = %d, want 400", in, rec.Code)
		}
	}
	p = f.preview(t, "?from=2026-12-21&days=7")
	if got := p.kindAt(local(0, 12, 30)); got != scheduler.KindBlock {
		t.Errorf("weekly block: kind %q", got)
	}
	if got := p.kindAt(local(3, 15, 0)); got != scheduler.KindBlock {
		t.Errorf("one-off block: kind %q", got)
	}
	if len(p.Blocks) != 2 || p.Blocks[0].Label != "Mittag" || p.Blocks[0].From != "12:00" ||
		p.Blocks[1].Start != local(3, 14, 0).Unix() || p.Blocks[1].End != local(3, 15, 30).Unix() {
		t.Errorf("blocks = %+v", p.Blocks)
	}
	path := "/api/schedule/blocks/" + strconv.FormatInt(ids[0], 10)
	if rec := f.do(t, http.MethodDelete, path, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete block = %d %s", rec.Code, rec.Body)
	}
	if rec := f.do(t, http.MethodDelete, path, nil); rec.Code != http.StatusNotFound {
		t.Errorf("delete block again = %d, want 404", rec.Code)
	}

	// Removing the calendar drops events and ignores.
	if rec := f.do(t, http.MethodDelete, "/api/calendar", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("clear calendar = %d %s", rec.Code, rec.Body)
	}
	p = f.preview(t, "")
	if p.CalendarEvents != 0 || len(p.Series) != 0 || len(p.Blocks) != 1 || len(p.Days) != 7 {
		t.Errorf("after clear: %d events, series %+v, blocks %+v", p.CalendarEvents, p.Series, p.Blocks)
	}

	for _, q := range []string{"?days=0", "?days=15", "?from=21.12.2026"} {
		if rec := f.do(t, http.MethodGet, "/api/schedule/preview"+q, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("preview%s = %d, want 400", q, rec.Code)
		}
	}
	// Event titles and UIDs are the user's data and never reach the log.
	for _, secret := range []string{"Jour fixe", "Arzt", "jour-fixe"} {
		if strings.Contains(f.logs.String(), secret) {
			t.Errorf("log contains %q", secret)
		}
	}
}
