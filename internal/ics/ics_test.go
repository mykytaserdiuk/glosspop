package ics

import (
	"strings"
	"testing"
	"time"
)

func TestParseEvents(t *testing.T) {
	in := "\uFEFFBEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"BEGIN:VTIMEZONE\r\nTZID:Europe/Berlin\r\nBEGIN:STANDARD\r\nDTSTART:19701025T030000\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:one\r\n" +
		"DTSTART:20261221T090000Z\r\n" +
		"DTEND:20261221T100000Z\r\n" +
		"SUMMARY:Meeting with\r\n folded title\r\n" +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:two\r\n" +
		"DTSTART;TZID=Europe/Berlin:20261221T110000\r\n" +
		"DURATION:PT1H30M\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:three\r\n" +
		"DTSTART;VALUE=DATE:20261224\r\n" +
		"DTEND;VALUE=DATE:20261225\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	events, err := parse(strings.NewReader(in), time.UTC)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(events), events)
	}
	if want := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC); !events[0].Start.Equal(want) ||
		!events[0].End.Equal(want.Add(time.Hour)) || events[0].RRule != "" {
		t.Errorf("UTC event = %+v", events[0])
	}
	if want := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC); !events[1].Start.Equal(want) ||
		!events[1].End.Equal(want.Add(90*time.Minute)) {
		t.Errorf("TZID + DURATION event = %+v, want start %v", events[1], want)
	}
	if want := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC); !events[2].Start.Equal(want) ||
		!events[2].End.Equal(want.AddDate(0, 0, 1)) {
		t.Errorf("all-day event = %+v, want %v + 1 day", events[2], want)
	}
}

func TestParseWindowsTimezone(t *testing.T) {
	in := "BEGIN:VTIMEZONE\r\nTZID:W. Europe Standard Time\r\nEND:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\nDTSTART;TZID=W. Europe Standard Time:20261221T110000\r\n" +
		"DTEND;TZID=W. Europe Standard Time:20261221T120000\r\nEND:VEVENT\r\n"
	events, err := parse(strings.NewReader(in), time.UTC)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if want := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC); len(events) != 1 || !events[0].Start.Equal(want) {
		t.Fatalf("events = %+v, want start %v", events, want)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"malformed line", "hello\r\n", "malformed"},
		{"missing DTSTART", "BEGIN:VEVENT\r\nDTEND:20261221T100000Z\r\nEND:VEVENT\r\n", "no DTSTART"},
		{"bad date", "BEGIN:VEVENT\r\nDTSTART:20261321T090000Z\r\nEND:VEVENT\r\n", "DTSTART"},
		{"unknown timezone", "BEGIN:VEVENT\r\nDTSTART;TZID=Nowhere/Nope:20261221T090000\r\nEND:VEVENT\r\n", "time zone"},
		{"end before start", "BEGIN:VEVENT\r\nDTSTART:20261221T100000Z\r\nDTEND:20261221T090000Z\r\nEND:VEVENT\r\n", "ends before"},
		{"bad duration", "BEGIN:VEVENT\r\nDTSTART:20261221T100000Z\r\nDURATION:1 hour\r\nEND:VEVENT\r\n", "DURATION"},
		{"unterminated", "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTART:20261221T100000Z\r\nEND:VEVENT\r\n", "unterminated"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parse(strings.NewReader(tt.in), time.UTC)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("parse() error = %v, want containing %q", err, tt.want)
			}
		})
	}
	if _, err := Parse(strings.NewReader("")); err != nil {
		t.Fatalf("empty calendar: %v", err)
	}
}

func TestOccurrencesSingleAndWindow(t *testing.T) {
	from := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 2)
	events := []Event{
		{Start: from.Add(-2 * time.Hour), End: from.Add(time.Hour)}, // overlaps from
		{Start: from.Add(-2 * time.Hour), End: from},                // ends at from (excluded)
		{Start: to, End: to.Add(time.Hour)},                         // starts at to (excluded)
		{Start: from.Add(time.Hour), End: from.Add(2 * time.Hour)},
	}
	got, err := Occurrences(events, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got[0].Start.Equal(events[0].Start) || !got[1].Start.Equal(events[3].Start) {
		t.Fatalf("Occurrences() = %+v, want first and fourth events", got)
	}
	if _, err := Occurrences(events, from, from); err == nil {
		t.Fatal("empty window accepted")
	}
}

func TestOccurrencesRecurring(t *testing.T) {
	utc := time.UTC
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, utc)
	to := time.Date(2027, 1, 1, 0, 0, 0, 0, utc)

	start := func(y int, m time.Month, d, h int) time.Time {
		return time.Date(y, m, d, h, 0, 0, 0, utc)
	}
	tests := []struct {
		name  string
		event Event
		want  []time.Time
	}{
		{
			"weekly BYDAY with COUNT",
			Event{Start: start(2026, 12, 21, 10), End: start(2026, 12, 21, 11), RRule: "FREQ=WEEKLY;BYDAY=MO,WE;COUNT=4"},
			[]time.Time{start(2026, 12, 21, 10), start(2026, 12, 23, 10), start(2026, 12, 28, 10), start(2026, 12, 30, 10)},
		},
		{
			"daily until date is inclusive",
			Event{Start: start(2026, 12, 21, 10), End: start(2026, 12, 21, 11), RRule: "FREQ=DAILY;UNTIL=20261223"},
			[]time.Time{start(2026, 12, 21, 10), start(2026, 12, 22, 10), start(2026, 12, 23, 10)},
		},
		{
			"daily interval",
			Event{Start: start(2026, 12, 21, 10), End: start(2026, 12, 21, 11), RRule: "FREQ=DAILY;INTERVAL=2;COUNT=3"},
			[]time.Time{start(2026, 12, 21, 10), start(2026, 12, 23, 10), start(2026, 12, 25, 10)},
		},
		{
			"monthly clamps day",
			Event{Start: start(2026, 1, 31, 9), End: start(2026, 1, 31, 10), RRule: "FREQ=MONTHLY;COUNT=3"},
			[]time.Time{start(2026, 1, 31, 9), start(2026, 2, 28, 9), start(2026, 3, 31, 9)},
		},
		{
			"unsupported frequency keeps first occurrence",
			Event{Start: start(2026, 12, 21, 10), End: start(2026, 12, 21, 11), RRule: "FREQ=YEARLY;COUNT=2"},
			[]time.Time{start(2026, 12, 21, 10)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Occurrences([]Event{tt.event}, from, to)
			if err != nil {
				t.Fatalf("Occurrences() error = %v", err)
			}
			if tt.name == "monthly clamps day" {
				// The monthly window starts after the first occurrence's month.
				fromMonth := start(2026, 1, 1, 0)
				toMonth := start(2026, 4, 1, 0)
				got, err = Occurrences([]Event{tt.event}, fromMonth, toMonth)
				if err != nil {
					t.Fatalf("Occurrences() error = %v", err)
				}
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %d occurrences %+v, want %d", len(got), got, len(tt.want))
			}
			for i, want := range tt.want {
				if !got[i].Start.Equal(want) || !got[i].End.Equal(want.Add(time.Hour)) {
					t.Errorf("occurrence %d = %+v, want start %v", i, got[i], want)
				}
			}
		})
	}
}

func TestOccurrencesBadRule(t *testing.T) {
	ev := Event{
		Start: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC),
		RRule: "FREQ=DAILY;INTERVAL=0",
	}
	from := ev.Start
	if _, err := Occurrences([]Event{ev}, from, from.AddDate(0, 0, 2)); err == nil || !strings.Contains(err.Error(), "INTERVAL") {
		t.Fatalf("Occurrences() error = %v, want INTERVAL error", err)
	}
}

func TestParseUIDAndSummary(t *testing.T) {
	event := func(uid, summary string) string {
		s := "BEGIN:VEVENT\r\nDTSTART:20261221T090000Z\r\nDTEND:20261221T100000Z\r\n"
		if uid != "" {
			s += "UID:" + uid + "\r\n"
		}
		if summary != "" {
			s += "SUMMARY:" + summary + "\r\n"
		}
		return s + "END:VEVENT\r\n"
	}
	in := event("abc@example.com", `Team\, Planung\; Q1\nRaum 2`) + event("", "Sport") + event("", "Sport") + event("", "Lesen")
	events, err := parse(strings.NewReader(in), time.UTC)
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	tests := []struct {
		name    string
		got     Event
		uid     string
		summary string
	}{
		{"escaped title", events[0], "abc@example.com", "Team, Planung; Q1 Raum 2"},
		{"generated uid", events[1], events[2].UID, "Sport"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got.UID != tt.uid || tt.got.Summary != tt.summary {
				t.Errorf("event = UID %q, Summary %q; want %q, %q", tt.got.UID, tt.got.Summary, tt.uid, tt.summary)
			}
		})
	}
	if events[1].UID == "" || events[1].UID == events[3].UID {
		t.Errorf("generated UIDs %q and %q must be set and differ", events[1].UID, events[3].UID)
	}

	ivs, err := Occurrences(events[:1], time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || len(ivs) != 1 || ivs[0].UID != "abc@example.com" || ivs[0].Summary != events[0].Summary {
		t.Fatalf("Occurrences() = %+v, %v; want UID and summary carried over", ivs, err)
	}
}
