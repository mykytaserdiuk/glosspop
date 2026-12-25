package scheduler

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// day returns a UTC time in the week of Monday, 21 December 2026
// (offset 0 = Monday).
func day(offset, hour, minute int) time.Time {
	return time.Date(2026, 12, 21+offset, hour, minute, 0, 0, time.UTC)
}

func TestReason(t *testing.T) {
	c := cfg10to20()
	c.Weekdays[time.Sunday] = false
	c.Weekly = []WeeklyBlock{
		{Days: [7]bool{time.Monday: true}, From: 12 * 60, To: 13 * 60},
		{Days: [7]bool{time.Friday: true}, From: 20 * 60, To: 2 * 60}, // over midnight, inside quiet hours from 22:00
	}
	c.Busy = []Interval{
		{Start: day(1, 9, 0), End: day(1, 10, 0)},                                         // calendar (zero kind)
		{Start: day(1, 9, 30), End: day(1, 11, 0), Kind: KindBlock},                       // own block wins the overlap
		{Start: day(0, 12, 30), End: day(0, 14, 0), Kind: KindCalendar},                   // under the weekly block
		{Start: day(2, 23, 0), End: day(3, 9, 0), Kind: KindCalendar},                     // night: quiet wins
		{Start: day(6, 10, 0), End: day(6, 11, 0), Kind: KindCalendar},                    // Sunday: weekday wins
		{Start: day(3, 15, 0), End: day(3, 15, 0).Add(30 * time.Second), Kind: KindBlock}, // seconds count
	}
	tests := []struct {
		name string
		t    time.Time
		want Kind
	}{
		{"free Monday morning", day(0, 9, 0), KindFree},
		{"weekly block start", day(0, 12, 0), KindBlock},
		{"calendar shows after the weekly block", day(0, 13, 0), KindCalendar},
		{"calendar after weekly block", day(0, 13, 59), KindCalendar},
		{"calendar end is free", day(0, 14, 0), KindFree},
		{"calendar event", day(1, 9, 0), KindCalendar},
		{"block over calendar", day(1, 9, 45), KindBlock},
		{"block after calendar", day(1, 10, 30), KindBlock},
		{"quiet over calendar", day(3, 7, 0), KindQuiet},
		{"calendar after quiet", day(3, 8, 30), KindCalendar},
		{"weekday over calendar", day(6, 10, 30), KindWeekday},
		{"Friday evening block", day(4, 21, 0), KindBlock},
		{"Saturday after midnight (quiet first)", day(5, 1, 0), KindQuiet},
		{"short block", day(3, 15, 0).Add(10 * time.Second), KindBlock},
		{"after short block", day(3, 15, 0).Add(40 * time.Second), KindFree},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.Reason(tt.t); got != tt.want {
				t.Errorf("Reason(%v) = %s, want %s", tt.t, got, tt.want)
			}
			if got := c.Allowed(tt.t); got != (tt.want == KindFree) {
				t.Errorf("Allowed(%v) = %v, want %v", tt.t, got, tt.want == KindFree)
			}
		})
	}
}

func TestWeeklyBlockOverMidnight(t *testing.T) {
	c := Config{Weekdays: allDays(), Weekly: []WeeklyBlock{{Days: [7]bool{time.Friday: true}, From: 22 * 60, To: 2 * 60}}}
	tests := []struct {
		t    time.Time
		want bool
	}{
		{day(4, 21, 59), true},
		{day(4, 22, 0), false},
		{day(5, 1, 59), false}, // Saturday, still Friday's block
		{day(5, 2, 0), true},
		{day(5, 22, 30), true}, // Saturday evening: not a block day
		{day(6, 1, 0), true},
	}
	for _, tt := range tests {
		if got := c.Allowed(tt.t); got != tt.want {
			t.Errorf("Allowed(%v %v) = %v, want %v", tt.t.Weekday(), tt.t.Format("15:04"), got, tt.want)
		}
	}
}

// fmtSegments renders segments as "15:04-15:04 kind" for compact comparison.
func fmtSegments(segs []Segment) string {
	var b strings.Builder
	for i, s := range segs {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s-%s %s", s.Start.Format("15:04"), s.End.Format("15:04"), s.Kind)
	}
	return b.String()
}

func TestTimeline(t *testing.T) {
	base := cfg10to20()
	base.Weekdays[time.Saturday], base.Weekdays[time.Sunday] = false, false
	base.Weekly = []WeeklyBlock{{Days: [7]bool{time.Monday: true, time.Tuesday: true}, From: 12 * 60, To: 13 * 60}}
	base.Busy = []Interval{
		{Start: day(0, 9, 0), End: day(0, 10, 30)},
		{Start: day(0, 10, 0), End: day(0, 11, 0), Kind: KindCalendar}, // overlaps: merged
		{Start: day(0, 15, 0), End: day(0, 16, 0), Kind: KindBlock},
		{Start: day(1, 21, 0), End: day(2, 9, 0), Kind: KindCalendar}, // through the night
	}
	tests := []struct {
		name     string
		from, to time.Time
		pause    Interval
		want     string
	}{
		{
			name: "Monday",
			from: day(0, 0, 0), to: day(1, 0, 0),
			want: "00:00-08:00 quiet, 08:00-09:00 free, 09:00-11:00 calendar, 11:00-12:00 free, " +
				"12:00-13:00 block, 13:00-15:00 free, 15:00-16:00 block, 16:00-22:00 free, 22:00-00:00 quiet",
		},
		{
			name: "Tuesday evening into Wednesday",
			from: day(1, 18, 0), to: day(2, 12, 0),
			want: "18:00-21:00 free, 21:00-22:00 calendar, 22:00-08:00 quiet, 08:00-09:00 calendar, 09:00-12:00 free",
		},
		{
			name: "Saturday is one inactive day",
			from: day(5, 0, 0), to: day(6, 0, 0),
			want: "00:00-00:00 weekday",
		},
		{
			name: "pause until 14:30 hides everything below it",
			from: day(0, 8, 0), to: day(0, 18, 0),
			pause: Interval{Start: day(0, 10, 15), End: day(0, 14, 30)},
			want:  "08:00-09:00 free, 09:00-10:15 calendar, 10:15-14:30 paused, 14:30-15:00 free, 15:00-16:00 block, 16:00-18:00 free",
		},
		{
			name: "indefinite pause runs to the end",
			from: day(0, 20, 0), to: day(1, 0, 0),
			pause: Interval{Start: day(0, 21, 0)},
			want:  "20:00-21:00 free, 21:00-00:00 paused",
		},
		{
			name: "empty range",
			from: day(0, 10, 0), to: day(0, 10, 0),
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			segs := base.Timeline(tt.from, tt.to, tt.pause)
			if got := fmtSegments(segs); got != tt.want {
				t.Errorf("Timeline() =\n  %s\nwant\n  %s", got, tt.want)
			}
			for i, s := range segs {
				if i > 0 && !segs[i-1].End.Equal(s.Start) {
					t.Errorf("gap between segment %d and %d", i-1, i)
				}
			}
		})
	}
}

func TestTimelineDST(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no time zone data:", err)
	}
	c := Config{Weekdays: allDays(), Quiet: true, QuietFrom: 22 * 60, QuietTo: 8 * 60}
	// 28 March 2027: clocks jump from 02:00 to 03:00, the day has 23 hours.
	from := time.Date(2027, 3, 28, 0, 0, 0, 0, berlin)
	to := time.Date(2027, 3, 29, 0, 0, 0, 0, berlin)
	segs := c.Timeline(from, to, Interval{})
	if got, want := fmtSegments(segs), "00:00-08:00 quiet, 08:00-22:00 free, 22:00-00:00 quiet"; got != want {
		t.Fatalf("Timeline() = %s, want %s", got, want)
	}
	if d := segs[0].End.Sub(segs[0].Start); d != 7*time.Hour {
		t.Errorf("night segment lasts %v, want 7h on the DST day", d)
	}
}

func TestConfigEqualWeeklyAndKind(t *testing.T) {
	a := cfg10to20()
	b := cfg10to20()
	a.Weekly = []WeeklyBlock{{Days: [7]bool{time.Monday: true}, From: 60, To: 120}}
	if a.Equal(b) {
		t.Error("configs with different weekly blocks are equal")
	}
	b.Weekly = []WeeklyBlock{{Days: [7]bool{time.Monday: true}, From: 60, To: 120}}
	a.Busy = []Interval{{Start: day(0, 9, 0), End: day(0, 10, 0), Kind: KindBlock}}
	b.Busy = []Interval{{Start: day(0, 9, 0), End: day(0, 10, 0), Kind: KindCalendar}}
	if a.Equal(b) {
		t.Error("configs with different busy kinds are equal")
	}
	b.Busy[0].Kind = KindBlock
	if !a.Equal(b) {
		t.Error("equal configs differ")
	}
}

// Where midnight does not exist (America/Santiago moves 00:00 to 01:00 on
// 5 September 2027), Timeline must still end and cover the whole span.
func TestTimelineMissingMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skipf("no tz data: %v", err)
	}
	c := cfg10to20()
	from := time.Date(2027, 9, 3, 0, 0, 0, 0, loc)
	to := time.Date(2027, 9, 8, 0, 0, 0, 0, loc)
	done := make(chan []Segment, 1)
	go func() { done <- c.Timeline(from, to, Interval{}) }()
	var segs []Segment
	select {
	case segs = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Timeline did not return")
	}
	if len(segs) == 0 || !segs[0].Start.Equal(from) || !segs[len(segs)-1].End.Equal(to) {
		t.Fatalf("Timeline = %v, want [%v, %v)", segs, from, to)
	}
	for i := 1; i < len(segs); i++ {
		if !segs[i].Start.Equal(segs[i-1].End) {
			t.Fatalf("gap between %v and %v", segs[i-1], segs[i])
		}
	}
}
