package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestCalendarIgnores(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	h := time.Hour
	events := []CalendarEvent{
		{UID: "weekly", Title: "Jour fixe", Start: testNow, End: testNow.Add(h)},
		{UID: "weekly", Title: "Jour fixe", Start: testNow.Add(7 * 24 * h), End: testNow.Add(7*24*h + h)},
		{UID: "once", Title: "Arzt", Start: testNow.Add(2 * h), End: testNow.Add(3 * h)},
	}
	if err := s.ReplaceCalendarEvents(ctx, events); err != nil {
		t.Fatal(err)
	}
	ignored := func() []bool {
		t.Helper()
		got, err := s.CalendarEvents(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []bool
		for _, e := range got {
			out = append(out, e.Ignored)
		}
		return out
	}
	// Order by start: weekly#1, once, weekly#2.
	steps := []struct {
		name    string
		uid     string
		start   time.Time
		ignored bool
		want    []bool
	}{
		{"single occurrence", "weekly", testNow, true, []bool{true, false, false}},
		{"whole series", "weekly", time.Time{}, true, []bool{true, false, true}},
		{"restore series drops single ignores", "weekly", time.Time{}, false, []bool{false, false, false}},
		{"other event", "once", testNow.Add(2 * h), true, []bool{false, true, false}},
	}
	for _, st := range steps {
		if err := s.SetCalendarIgnored(ctx, st.uid, st.start, st.ignored); err != nil {
			t.Fatalf("%s: %v", st.name, err)
		}
		if got := ignored(); !slices.Equal(got, st.want) {
			t.Fatalf("%s: ignored = %v, want %v", st.name, got, st.want)
		}
	}

	got, _ := s.CalendarEvents(ctx)
	if got[1].Title != "Arzt" || got[1].UID != "once" || got[1].SeriesIgnored {
		t.Fatalf("event = %+v, want title, uid and no series ignore", got[1])
	}
	// A re-import keeps the ignores; clearing the calendar drops them.
	if err := s.ReplaceCalendarEvents(ctx, events); err != nil {
		t.Fatal(err)
	}
	if got := ignored(); !slices.Equal(got, []bool{false, true, false}) {
		t.Fatalf("after re-import ignored = %v", got)
	}
	if err := s.ClearCalendar(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceCalendarEvents(ctx, events); err != nil {
		t.Fatal(err)
	}
	if got := ignored(); slices.Contains(got, true) {
		t.Fatalf("after clear ignored = %v, want none", got)
	}
}

func TestScheduleBlocks(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	weekly := ScheduleBlock{Weekdays: []time.Weekday{time.Monday, time.Friday}, FromMin: 12 * 60, ToMin: 13 * 60, Label: " Mittag "}
	once := ScheduleBlock{Start: testNow, End: testNow.Add(2 * time.Hour)}

	invalid := []struct {
		name string
		b    ScheduleBlock
	}{
		{"one-off without end", ScheduleBlock{Start: testNow}},
		{"one-off reversed", ScheduleBlock{Start: testNow, End: testNow.Add(-time.Hour)}},
		{"weekly same times", ScheduleBlock{Weekdays: []time.Weekday{time.Monday}, FromMin: 60, ToMin: 60}},
		{"weekly time out of day", ScheduleBlock{Weekdays: []time.Weekday{time.Monday}, FromMin: 60, ToMin: 24 * 60}},
		{"weekday out of range", ScheduleBlock{Weekdays: []time.Weekday{7}, FromMin: 0, ToMin: 60}},
	}
	for _, tt := range invalid {
		if _, err := s.AddScheduleBlock(ctx, tt.b, testNow); err == nil {
			t.Errorf("%s: accepted", tt.name)
		}
	}

	idOnce, err := s.AddScheduleBlock(ctx, once, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddScheduleBlock(ctx, weekly, testNow); err != nil {
		t.Fatal(err)
	}
	got, err := s.ScheduleBlocks(ctx)
	if err != nil || len(got) != 2 {
		t.Fatalf("ScheduleBlocks() = %+v, %v", got, err)
	}
	if !got[0].Weekly() || got[0].Label != "Mittag" || got[0].FromMin != 720 || got[0].ToMin != 780 ||
		!slices.Equal(got[0].Weekdays, weekly.Weekdays) {
		t.Errorf("weekly block = %+v", got[0])
	}
	if got[1].Weekly() || !got[1].Start.Equal(once.Start) || !got[1].End.Equal(once.End) || got[1].ID != idOnce {
		t.Errorf("one-off block = %+v", got[1])
	}
	if err := s.DeleteScheduleBlock(ctx, idOnce); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteScheduleBlock(ctx, idOnce); !errors.Is(err, ErrBlockNotFound) {
		t.Fatalf("second delete error = %v, want ErrBlockNotFound", err)
	}
	if got, _ := s.ScheduleBlocks(ctx); len(got) != 1 {
		t.Fatalf("blocks after delete = %+v", got)
	}
}
