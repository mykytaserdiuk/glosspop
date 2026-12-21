package scheduler

import (
	"math/rand/v2"
	"testing"
	"time"

	"glosspop/internal/settings"
)

// at returns a local time on Monday, 21 December 2026.
func at(hour, minute int) time.Time {
	return time.Date(2026, 12, 21, hour, minute, 0, 0, time.UTC)
}

func allDays() [7]bool { return [7]bool{true, true, true, true, true, true, true} }

func cfg10to20() Config {
	return Config{
		IntervalMin: 10 * time.Minute,
		IntervalMax: 20 * time.Minute,
		Quiet:       true,
		QuietFrom:   22 * 60,
		QuietTo:     8 * 60,
		Weekdays:    allDays(),
	}
}

func newRand() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

func TestMondayFixture(t *testing.T) {
	if d := at(0, 0).Weekday(); d != time.Monday {
		t.Fatalf("fixture day is %v, want Monday", d)
	}
}

func TestConfigFromSettings(t *testing.T) {
	c, err := ConfigFromSettings(settings.Default())
	if err != nil {
		t.Fatal(err)
	}
	if c.IntervalMin != 10*time.Minute || c.IntervalMax != 20*time.Minute {
		t.Errorf("interval = %v–%v, want 10m–20m", c.IntervalMin, c.IntervalMax)
	}
	if !c.Quiet || c.QuietFrom != 22*60 || c.QuietTo != 8*60 {
		t.Errorf("quiet = %v %d–%d, want 22:00–08:00", c.Quiet, c.QuietFrom, c.QuietTo)
	}
	if c.Weekdays != allDays() {
		t.Errorf("weekdays = %v, want all", c.Weekdays)
	}

	s := settings.Default()
	s.QuietFrom, s.QuietTo = "", ""
	s.ActiveWeekdays = []int{1, 3}
	c, err = ConfigFromSettings(s)
	if err != nil {
		t.Fatal(err)
	}
	if c.Quiet {
		t.Error("empty quiet hours must mean no quiet hours")
	}
	if c.Weekdays != [7]bool{false, true, false, true, false, false, false} {
		t.Errorf("weekdays = %v, want Monday and Wednesday", c.Weekdays)
	}

	bad := []func(*settings.Settings){
		func(s *settings.Settings) { s.IntervalMinMinutes = 0 },
		func(s *settings.Settings) { s.IntervalMaxMinutes = 5 },
		func(s *settings.Settings) { s.QuietFrom = "25:00" },
		func(s *settings.Settings) { s.ActiveWeekdays = nil },
		func(s *settings.Settings) { s.ActiveWeekdays = []int{7} },
	}
	for i, mod := range bad {
		s := settings.Default()
		mod(&s)
		if _, err := ConfigFromSettings(s); err == nil {
			t.Errorf("case %d: want error", i)
		}
	}
}

func TestAllowed(t *testing.T) {
	overnight := cfg10to20()
	daytime := cfg10to20()
	daytime.QuietFrom, daytime.QuietTo = 12*60, 13*60
	noQuiet := cfg10to20()
	noQuiet.Quiet = false
	weekdaysOnly := noQuiet
	weekdaysOnly.Weekdays = [7]bool{false, true, true, true, true, true, false}

	sunday := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		cfg  Config
		t    time.Time
		want bool
	}{
		{"overnight: daytime", overnight, at(12, 0), true},
		{"overnight: last minute before quiet", overnight, at(21, 59), true},
		{"overnight: quiet starts", overnight, at(22, 0), false},
		{"overnight: after midnight", overnight, at(3, 0), false},
		{"overnight: last quiet minute", overnight, at(7, 59), false},
		{"overnight: quiet ends", overnight, at(8, 0), true},
		{"daytime quiet: inside", daytime, at(12, 30), false},
		{"daytime quiet: before", daytime, at(11, 59), true},
		{"daytime quiet: end", daytime, at(13, 0), true},
		{"daytime quiet: night", daytime, at(23, 0), true},
		{"no quiet hours", noQuiet, at(3, 0), true},
		{"inactive weekday", weekdaysOnly, sunday, false},
		{"active weekday", weekdaysOnly, at(3, 0), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.Allowed(tt.t); got != tt.want {
				t.Errorf("Allowed(%v) = %v, want %v", tt.t, got, tt.want)
			}
		})
	}
}

func TestNextAllowed(t *testing.T) {
	c := cfg10to20()
	c.Weekdays = [7]bool{false, true, true, true, true, true, false} // Mon–Fri

	friday := time.Date(2026, 12, 25, 23, 30, 0, 0, time.UTC)
	tests := []struct {
		name string
		t    time.Time
		want time.Time
	}{
		{"already allowed", at(12, 34).Add(17 * time.Second), at(12, 34).Add(17 * time.Second)},
		{"in quiet hours", at(23, 15), time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)},
		{"early morning", at(6, 59).Add(30 * time.Second), at(8, 0)},
		{"over the weekend", friday, time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := c.NextAllowed(tt.t)
			if !ok || !got.Equal(tt.want) {
				t.Errorf("NextAllowed(%v) = %v, %v; want %v", tt.t, got, ok, tt.want)
			}
		})
	}

	none := c
	none.Weekdays = [7]bool{}
	if _, ok := none.NextAllowed(at(12, 0)); ok {
		t.Error("NextAllowed without active weekday: want ok = false")
	}
}

func TestIntervalWithinBounds(t *testing.T) {
	c := cfg10to20()
	c.Quiet = false
	now := at(12, 0)
	s := New(c, newRand(), now)
	seen := map[time.Duration]bool{}
	for range 500 {
		s.plan(now)
		d := s.due.Sub(now)
		if d < c.IntervalMin || d > c.IntervalMax {
			t.Fatalf("interval %v outside %v–%v", d, c.IntervalMin, c.IntervalMax)
		}
		seen[d] = true
	}
	if len(seen) < 100 {
		t.Errorf("only %d distinct intervals in 500 draws, want random spread", len(seen))
	}

	fixed := c
	fixed.IntervalMax = fixed.IntervalMin
	s = New(fixed, newRand(), now)
	if got := s.due.Sub(now); got != fixed.IntervalMin {
		t.Errorf("fixed interval = %v, want %v", got, fixed.IntervalMin)
	}
}

func TestTickShowsOnceWhenDue(t *testing.T) {
	now := at(12, 0)
	s := New(cfg10to20(), newRand(), now)
	due := s.Status().Due

	if s.Tick(due.Add(-time.Second)) {
		t.Fatal("Tick before due: want false")
	}
	if !s.Tick(due) {
		t.Fatal("Tick at due: want true")
	}
	if st := s.Status().State; st != Showing {
		t.Fatalf("state after showing = %v, want showing", st)
	}
	if _, ok := s.NextWake(); ok {
		t.Error("NextWake while showing: want ok = false")
	}
	if s.Tick(due.Add(time.Hour)) {
		t.Fatal("Tick while a card is showing: want false (one card at a time)")
	}

	closed := due.Add(30 * time.Second)
	s.CardClosed(closed)
	st := s.Status()
	if st.State != Waiting {
		t.Fatalf("state after close = %v, want waiting", st.State)
	}
	if d := st.Due.Sub(closed); d < 10*time.Minute || d > 20*time.Minute {
		t.Errorf("next card %v after close, want 10–20 min", d)
	}
	if w, ok := s.NextWake(); !ok || !w.Equal(st.Due) {
		t.Errorf("NextWake = %v, %v; want %v", w, ok, st.Due)
	}
}

func TestTickSlightlyLateStillShows(t *testing.T) {
	s := New(cfg10to20(), newRand(), at(12, 0))
	due := s.Status().Due
	if !s.Tick(due.Add(MissedGrace)) {
		t.Fatal("Tick within the grace period: want true")
	}
}

// After sleep the timer fires long after the due time. No card is shown at
// once; the interval starts again (idea.md §9, point 5).
func TestTickAfterSleepRestartsInterval(t *testing.T) {
	s := New(cfg10to20(), newRand(), at(12, 0))
	woke := s.Status().Due.Add(3 * time.Hour)
	if s.Tick(woke) {
		t.Fatal("Tick long after due: want false")
	}
	st := s.Status()
	if st.State != Waiting {
		t.Fatalf("state = %v, want waiting", st.State)
	}
	if d := st.Due.Sub(woke); d < 10*time.Minute || d > 20*time.Minute {
		t.Errorf("next card %v after waking, want 10–20 min", d)
	}
}

func TestWokeReplans(t *testing.T) {
	s := New(cfg10to20(), newRand(), at(12, 0))
	woke := at(15, 0)
	s.Woke(woke)
	if d := s.Status().Due.Sub(woke); d < 10*time.Minute || d > 20*time.Minute {
		t.Errorf("next card %v after Woke, want 10–20 min", d)
	}

	// A visible card is left alone.
	s.Begin()
	s.Woke(at(16, 0))
	if st := s.Status().State; st != Showing {
		t.Errorf("state = %v, want showing", st)
	}
}

func TestPlanSkipsQuietHours(t *testing.T) {
	now := at(21, 55)
	s := New(cfg10to20(), newRand(), now)
	due := s.Status().Due
	morning := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	if due.Before(morning.Add(10*time.Minute)) || due.After(morning.Add(20*time.Minute)) {
		t.Errorf("due = %v, want 08:10–08:20 the next morning", due)
	}
}

// A due time that lies in quiet hours (e.g. after a settings change) is
// moved instead of shown.
func TestTickInQuietHoursReplans(t *testing.T) {
	c := cfg10to20()
	c.Quiet = false
	s := New(c, newRand(), at(21, 50))
	due := s.Status().Due // 22:00–22:10

	c.Quiet = true
	s.cfg = c // as if quiet hours were switched on without replanning
	if s.Tick(due) {
		t.Fatal("Tick in quiet hours: want false")
	}
	if got := s.Status().Due; got.Before(time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("due = %v, want after quiet hours", got)
	}
}

func TestPauseUntil(t *testing.T) {
	s := New(cfg10to20(), newRand(), at(12, 0))
	until := at(12, 30)
	s.Pause(until)

	st := s.Status()
	if st.State != Paused || !st.PausedUntil.Equal(until) {
		t.Fatalf("status = %+v, want paused until %v", st, until)
	}
	if w, ok := s.NextWake(); !ok || !w.Equal(until) {
		t.Errorf("NextWake = %v, %v; want %v", w, ok, until)
	}
	if s.Tick(at(12, 20)) {
		t.Fatal("Tick during pause: want false")
	}
	if s.Begin() {
		t.Fatal("Begin during pause: want false")
	}

	if s.Tick(until) {
		t.Fatal("Tick at pause end: want false (the interval starts then)")
	}
	st = s.Status()
	if st.State != Waiting {
		t.Fatalf("state after pause = %v, want waiting", st.State)
	}
	if d := st.Due.Sub(until); d < 10*time.Minute || d > 20*time.Minute {
		t.Errorf("next card %v after pause, want 10–20 min", d)
	}
}

func TestPauseIndefinitelyAndResume(t *testing.T) {
	s := New(cfg10to20(), newRand(), at(12, 0))
	s.Pause(time.Time{})
	if _, ok := s.NextWake(); ok {
		t.Error("NextWake during an open-ended pause: want ok = false")
	}
	if s.Tick(at(23, 59).Add(48 * time.Hour)) {
		t.Fatal("Tick during an open-ended pause: want false")
	}
	resumed := at(14, 0)
	s.Resume(resumed)
	st := s.Status()
	if st.State != Waiting {
		t.Fatalf("state after resume = %v, want waiting", st.State)
	}
	if d := st.Due.Sub(resumed); d < 10*time.Minute || d > 20*time.Minute {
		t.Errorf("next card %v after resume, want 10–20 min", d)
	}
}

// Pausing while a card is visible: the card closes, no new interval starts.
func TestPauseWhileShowing(t *testing.T) {
	s := New(cfg10to20(), newRand(), at(12, 0))
	if !s.Tick(s.Status().Due) {
		t.Fatal("want a card")
	}
	s.Pause(time.Time{})
	s.CardClosed(at(12, 30))
	if st := s.Status().State; st != Paused {
		t.Errorf("state = %v, want paused", st)
	}
}

func TestBeginOutsideSchedule(t *testing.T) {
	s := New(cfg10to20(), newRand(), at(12, 0))
	if !s.Begin() {
		t.Fatal("Begin: want true")
	}
	if s.Tick(s.due) {
		t.Fatal("Tick while a manual card shows: want false")
	}
	closed := at(12, 1)
	s.CardClosed(closed)
	if d := s.Status().Due.Sub(closed); d < 10*time.Minute || d > 20*time.Minute {
		t.Errorf("next card %v after manual card, want 10–20 min", d)
	}
}

func TestSetConfigReplans(t *testing.T) {
	s := New(cfg10to20(), newRand(), at(12, 0))
	c := cfg10to20()
	c.IntervalMin, c.IntervalMax = time.Minute, time.Minute
	now := at(12, 5)
	s.SetConfig(c, now)
	if got := s.Status().Due; !got.Equal(now.Add(time.Minute)) {
		t.Errorf("due = %v, want %v", got, now.Add(time.Minute))
	}
}

func TestBusyBlocksAllowedAndSkipsInPlan(t *testing.T) {
	c := cfg10to20()
	c.Quiet = false
	busyStart := at(12, 0)
	busyEnd := at(13, 0)
	c.Busy = []Interval{{Start: busyStart, End: busyEnd}}

	tests := []struct {
		name string
		t    time.Time
		want bool
	}{
		{"before busy", busyStart.Add(-time.Second), true},
		{"busy start", busyStart, false},
		{"inside busy", busyStart.Add(30 * time.Minute), false},
		{"busy end", busyEnd, true},
	}
	for _, tt := range tests {
		if got := c.Allowed(tt.t); got != tt.want {
			t.Errorf("%s: Allowed(%v) = %v, want %v", tt.name, tt.t, got, tt.want)
		}
	}
	if got, ok := c.NextAllowed(busyStart.Add(10 * time.Minute)); !ok || !got.Equal(busyEnd) {
		t.Errorf("NextAllowed inside busy = %v, %v; want %v", got, ok, busyEnd)
	}

	now := at(11, 50)
	s := New(c, newRand(), now)
	due := s.Status().Due
	if due.Before(at(13, 10)) || due.After(at(13, 20)) {
		t.Errorf("due = %v, want 13:10–13:20 after busy", due)
	}

	// A due time that falls into a busy window (e.g. after import) is moved.
	noBusy := cfg10to20()
	noBusy.Quiet = false
	s = New(noBusy, newRand(), at(12, 0))
	due = s.Status().Due
	s.cfg = c
	if s.Tick(due) {
		t.Fatal("Tick inside busy window: want false")
	}
	if got := s.Status().Due; got.Before(at(13, 10)) || got.After(at(13, 20)) {
		t.Errorf("due after busy replan = %v, want 13:10–13:20", got)
	}
	if c.Equal(noBusy) {
		t.Error("configs with different busy intervals compare equal")
	}
}

func TestStartOfNextDay(t *testing.T) {
	got := StartOfNextDay(at(23, 59))
	want := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("StartOfNextDay = %v, want %v", got, want)
	}
	if got := StartOfNextDay(time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)); got.Year() != 2027 || got.Day() != 1 {
		t.Errorf("StartOfNextDay at new year's eve = %v", got)
	}
}
