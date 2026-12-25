// Package scheduler decides when the next card is due: a random interval
// between the configured minimum and maximum, shifted out of quiet hours
// and inactive weekdays, with pauses. It has no timers of its own and no
// I/O; the app asks it with the current time (Tick) and arms one timer for
// the moment NextWake returns.
package scheduler

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"glosspop/internal/settings"
)

// MissedGrace is how late a due card may still be shown. A tick later than
// that means the computer slept (or the clock jumped): the interval starts
// again instead of showing a card at once (idea.md §9, point 5).
const MissedGrace = 2 * time.Minute

// maxSearch bounds the search for the next allowed minute. With at least one
// active weekday an allowed minute is always found within eight days.
const maxSearch = 8 * 24 * time.Hour

// Kind says whether cards may appear in a time segment and, if not, why.
type Kind string

// Kinds of time segments, in the order Reason checks them: a time that is
// blocked for several reasons reports the first one.
const (
	KindFree     Kind = "free"     // cards may appear
	KindPaused   Kind = "paused"   // GlossPop is paused (Timeline only)
	KindWeekday  Kind = "weekday"  // inactive weekday
	KindQuiet    Kind = "quiet"    // quiet hours
	KindBlock    Kind = "block"    // the user's own block (weekly or one-off)
	KindCalendar Kind = "calendar" // busy in the imported calendar
)

// Interval is a busy time window [Start, End): a calendar event or a
// one-off block. A zero Kind counts as KindCalendar.
type Interval struct {
	Start time.Time
	End   time.Time
	Kind  Kind
}

// WeeklyBlock is a time without cards on the given weekdays, in minutes
// since local midnight. To <= From ends on the next day: Friday 22:00–02:00
// blocks Friday from 22:00 and Saturday until 02:00.
type WeeklyBlock struct {
	Days [7]bool // indexed by time.Weekday
	From int
	To   int
}

func (b WeeklyBlock) covers(wd time.Weekday, m int) bool {
	if b.From < b.To {
		return b.Days[wd] && m >= b.From && m < b.To
	}
	return (b.Days[wd] && m >= b.From) || (b.Days[(wd+6)%7] && m < b.To)
}

// Config are the schedule settings.
type Config struct {
	IntervalMin time.Duration
	IntervalMax time.Duration
	// Quiet hours in minutes since local midnight. Quiet is false when the
	// user set none; QuietFrom > QuietTo spans midnight (22:00–08:00).
	Quiet     bool
	QuietFrom int
	QuietTo   int
	Weekdays  [7]bool // indexed by time.Weekday
	Busy      []Interval
	Weekly    []WeeklyBlock
}

// Equal reports whether two configs describe the same schedule.
func (c Config) Equal(o Config) bool {
	if c.IntervalMin != o.IntervalMin || c.IntervalMax != o.IntervalMax ||
		c.Quiet != o.Quiet || c.QuietFrom != o.QuietFrom || c.QuietTo != o.QuietTo ||
		c.Weekdays != o.Weekdays || len(c.Busy) != len(o.Busy) || !slices.Equal(c.Weekly, o.Weekly) {
		return false
	}
	for i := range c.Busy {
		if !c.Busy[i].Start.Equal(o.Busy[i].Start) || !c.Busy[i].End.Equal(o.Busy[i].End) ||
			c.Busy[i].Kind != o.Busy[i].Kind {
			return false
		}
	}
	return true
}

// ConfigFromSettings derives the schedule from user settings.
func ConfigFromSettings(s settings.Settings) (Config, error) {
	c := Config{
		IntervalMin: time.Duration(s.IntervalMinMinutes) * time.Minute,
		IntervalMax: time.Duration(s.IntervalMaxMinutes) * time.Minute,
	}
	if c.IntervalMin <= 0 || c.IntervalMax < c.IntervalMin {
		return Config{}, fmt.Errorf("invalid interval %d–%d minutes", s.IntervalMinMinutes, s.IntervalMaxMinutes)
	}
	if s.QuietFrom != "" || s.QuietTo != "" {
		from, err := settings.ParseClock(s.QuietFrom)
		if err != nil {
			return Config{}, fmt.Errorf("quiet_from: %w", err)
		}
		to, err := settings.ParseClock(s.QuietTo)
		if err != nil {
			return Config{}, fmt.Errorf("quiet_to: %w", err)
		}
		c.Quiet, c.QuietFrom, c.QuietTo = from != to, from, to
	}
	for _, d := range s.ActiveWeekdays {
		if d < 0 || d > 6 {
			return Config{}, fmt.Errorf("weekday %d out of range", d)
		}
		c.Weekdays[d] = true
	}
	if !slices.Contains(c.Weekdays[:], true) {
		return Config{}, errors.New("no active weekday")
	}
	return c, nil
}

// Allowed reports whether a card may appear at t (local time of t).
func (c Config) Allowed(t time.Time) bool { return c.Reason(t) == KindFree }

// Reason returns KindFree if a card may appear at t, otherwise why not
// (local time of t). Pauses are not part of the config.
func (c Config) Reason(t time.Time) Kind {
	wd := t.Weekday()
	if !c.Weekdays[wd] {
		return KindWeekday
	}
	m := t.Hour()*60 + t.Minute()
	if c.inQuiet(m) {
		return KindQuiet
	}
	for _, b := range c.Weekly {
		if b.covers(wd, m) {
			return KindBlock
		}
	}
	busy := false
	for _, iv := range c.Busy {
		if t.Before(iv.Start) || !t.Before(iv.End) {
			continue
		}
		if iv.Kind == KindBlock {
			return KindBlock
		}
		busy = true
	}
	if busy {
		return KindCalendar
	}
	return KindFree
}

func (c Config) inQuiet(m int) bool {
	if !c.Quiet {
		return false
	}
	if c.QuietFrom < c.QuietTo {
		return m >= c.QuietFrom && m < c.QuietTo
	}
	return m >= c.QuietFrom || m < c.QuietTo
}

// Segment is a stretch of time of one Kind.
type Segment struct {
	Start time.Time
	End   time.Time
	Kind  Kind
}

// Timeline splits [from, to) into segments by Kind, in the local time zone
// of from. pause is the time GlossPop is paused (zero: not paused; a zero
// End: until to); it takes precedence over every other reason. Adjacent
// segments of the same kind are merged.
func (c Config) Timeline(from, to time.Time, pause Interval) []Segment {
	if !to.After(from) {
		return nil
	}
	loc := from.Location()
	if !pause.Start.IsZero() && pause.End.IsZero() {
		pause.End = to
	}
	cuts := []time.Time{from, to}
	add := func(t time.Time) {
		if t.After(from) && t.Before(to) {
			cuts = append(cuts, t)
		}
	}
	// Day-based boundaries: midnight, quiet hours and weekly blocks, from
	// the day before from (a span over midnight) to the day of to. Days are
	// counted by index: where midnight does not exist (a DST change at
	// 00:00, e.g. America/Santiago), time.Date normalizes it to the evening
	// before, and stepping from that day would never advance.
	y, mo, d := from.In(loc).Date()
	for i := -1; ; i++ {
		day := time.Date(y, mo, d+i, 0, 0, 0, 0, loc)
		if !day.Before(to) {
			break
		}
		at := func(min int) time.Time {
			return time.Date(y, mo, d+i, min/60, min%60, 0, 0, loc)
		}
		add(day)
		if c.Quiet {
			add(at(c.QuietFrom))
			add(at(c.QuietTo))
		}
		for _, b := range c.Weekly {
			add(at(b.From))
			add(at(b.To))
		}
	}
	for _, iv := range c.Busy {
		add(iv.Start)
		add(iv.End)
	}
	if !pause.Start.IsZero() {
		add(pause.Start)
		add(pause.End)
	}
	slices.SortFunc(cuts, func(a, b time.Time) int { return a.Compare(b) })
	cuts = slices.CompactFunc(cuts, func(a, b time.Time) bool { return a.Equal(b) })

	var out []Segment
	for i := 0; i+1 < len(cuts); i++ {
		start, end := cuts[i], cuts[i+1]
		kind := c.Reason(start.In(loc))
		if !pause.Start.IsZero() && !start.Before(pause.Start) && start.Before(pause.End) {
			kind = KindPaused
		}
		if n := len(out); n > 0 && out[n-1].Kind == kind {
			out[n-1].End = end
			continue
		}
		out = append(out, Segment{Start: start, End: end, Kind: kind})
	}
	return out
}

// NextAllowed returns t if Allowed(t), otherwise the start of the next
// allowed minute. ok is false if there is none (no active weekday).
func (c Config) NextAllowed(t time.Time) (next time.Time, ok bool) {
	if c.Allowed(t) {
		return t, true
	}
	end := t.Add(maxSearch)
	for m := t.Truncate(time.Minute).Add(time.Minute); m.Before(end); m = m.Add(time.Minute) {
		if c.Allowed(m) {
			return m, true
		}
	}
	return time.Time{}, false
}

// State is what the scheduler is doing.
type State int

const (
	// Waiting for the next card at Status.Due.
	Waiting State = iota
	// Showing: a card is visible; the next interval starts with CardClosed.
	Showing
	// Paused until Status.PausedUntil, or indefinitely if that is zero.
	Paused
)

func (s State) String() string {
	switch s {
	case Waiting:
		return "waiting"
	case Showing:
		return "showing"
	case Paused:
		return "paused"
	}
	return fmt.Sprintf("State(%d)", int(s))
}

// Status is a snapshot for the menu and the log.
type Status struct {
	State       State
	Due         time.Time // next card; only for Waiting
	PausedUntil time.Time // only for Paused; zero = until resumed
}

// Scheduler tracks when the next card is due. It is not safe for concurrent
// use; the app serialises access.
type Scheduler struct {
	cfg Config
	rng *rand.Rand

	showing     bool
	due         time.Time
	paused      bool
	pausedUntil time.Time // zero with paused = indefinitely
}

// New creates a scheduler and plans the first card from now.
func New(cfg Config, rng *rand.Rand, now time.Time) *Scheduler {
	s := &Scheduler{cfg: cfg, rng: rng}
	s.plan(now)
	return s
}

// SetConfig replaces the settings and, while waiting, plans the next card
// anew from now.
func (s *Scheduler) SetConfig(cfg Config, now time.Time) {
	s.cfg = cfg
	if !s.showing && !s.paused {
		s.plan(now)
	}
}

// Status returns the current state.
func (s *Scheduler) Status() Status {
	switch {
	case s.paused:
		return Status{State: Paused, PausedUntil: s.pausedUntil}
	case s.showing:
		return Status{State: Showing}
	default:
		return Status{State: Waiting, Due: s.due}
	}
}

// Tick reports whether a card is to be shown now. If so the scheduler is
// Showing until CardClosed. Call it whenever the timer from NextWake fires.
func (s *Scheduler) Tick(now time.Time) bool {
	if s.showing {
		return false
	}
	if s.paused {
		if s.pausedUntil.IsZero() || now.Before(s.pausedUntil) {
			return false
		}
		s.paused, s.pausedUntil = false, time.Time{}
		s.plan(now)
		return false
	}
	if now.Before(s.due) {
		return false
	}
	if now.Sub(s.due) > MissedGrace || !s.cfg.Allowed(now) {
		// Woke from sleep, or the due time fell into quiet hours after a
		// settings change: start over instead of catching up.
		s.plan(now)
		return false
	}
	s.showing = true
	return true
}

// Begin marks a card as shown outside the schedule (developer mode). The
// next interval starts when it closes. It reports false while paused.
func (s *Scheduler) Begin() bool {
	if s.paused {
		return false
	}
	s.showing = true
	return true
}

// CardClosed starts the next interval after the visible card was answered,
// dismissed or timed out.
func (s *Scheduler) CardClosed(now time.Time) {
	s.showing = false
	if !s.paused {
		s.plan(now)
	}
}

// Woke restarts the interval after the computer woke from sleep.
func (s *Scheduler) Woke(now time.Time) {
	if !s.showing && !s.paused {
		s.plan(now)
	}
}

// Pause stops cards until the given time; a zero time pauses until Resume.
// A visible card is not affected: the caller closes it.
func (s *Scheduler) Pause(until time.Time) {
	s.paused, s.pausedUntil = true, until
	s.showing = false
}

// Resume ends a pause and plans the next card from now.
func (s *Scheduler) Resume(now time.Time) {
	if !s.paused {
		return
	}
	s.paused, s.pausedUntil = false, time.Time{}
	s.plan(now)
}

// NextWake returns when Tick has something to do next. ok is false while a
// card is showing or the pause has no end: then nothing is due on its own.
func (s *Scheduler) NextWake() (t time.Time, ok bool) {
	switch {
	case s.showing:
		return time.Time{}, false
	case s.paused:
		return s.pausedUntil, !s.pausedUntil.IsZero()
	default:
		return s.due, true
	}
}

// plan sets the next due time: now plus a random interval, moved behind
// quiet hours and inactive weekdays (plus another interval, so the first
// card of the day does not appear exactly when quiet hours end).
func (s *Scheduler) plan(now time.Time) {
	t := now.Add(s.interval())
	for range 3 {
		if s.cfg.Allowed(t) {
			s.due = t
			return
		}
		next, ok := s.cfg.NextAllowed(t)
		if !ok {
			break
		}
		t = next.Add(s.interval())
	}
	if next, ok := s.cfg.NextAllowed(t); ok {
		s.due = next
		return
	}
	// No allowed time at all (cannot happen with a validated config): try
	// again in a day rather than spinning.
	s.due = now.Add(24 * time.Hour)
}

// interval returns a random duration in [IntervalMin, IntervalMax] with
// second resolution.
func (s *Scheduler) interval() time.Duration {
	span := int64((s.cfg.IntervalMax - s.cfg.IntervalMin) / time.Second)
	if span <= 0 {
		return s.cfg.IntervalMin
	}
	return s.cfg.IntervalMin + time.Duration(s.rng.Int64N(span+1))*time.Second
}

// StartOfNextDay returns local midnight after now ("pause until tomorrow").
func StartOfNextDay(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
}
