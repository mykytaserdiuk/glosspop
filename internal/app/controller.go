// Package app connects scheduler, quiz and settings: it decides when a card
// is shown, forwards answers and closes cards. It knows no GUI framework;
// the desktop app (cmd/glosspop) implements View with Wails.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"glosspop/internal/ics"
	"glosspop/internal/logging"
	"glosspop/internal/quiz"
	"glosspop/internal/scheduler"
	"glosspop/internal/settings"
	"glosspop/internal/store"
)

// maxSleep caps how long Run waits between two ticks (a safety net for
// timers that fire late after sleep).
const maxSleep = time.Minute

// Close reasons.
const (
	ReasonEsc      = "esc"      // Esc key or close button: dismissed
	ReasonTimeout  = "timeout"  // nobody reacted
	ReasonAnswered = "answered" // feedback shown, card goes away
	ReasonPaused   = "paused"   // the user paused GlossPop
	ReasonReplaced = "replaced" // a new card was requested in developer mode
)

var (
	// ErrDevModeOff means a card was requested by hand without developer
	// mode. Without it cards only appear on the schedule.
	ErrDevModeOff = errors.New("app: showing a card on demand needs developer mode")
	// ErrPaused means GlossPop is paused.
	ErrPaused = errors.New("app: paused")
	// ErrNoVisibleCard means the request names a card that is not on screen.
	ErrNoVisibleCard = errors.New("app: card is not visible")
	// ErrNotAnswered means the card has to be answered first.
	ErrNotAnswered = errors.New("app: card is not answered yet")
)

// HoldTime is how long an answered card stays open after the user turned it
// to its back (example sentences), unless it is closed earlier. It is a
// safety net for a page that never reports back.
const HoldTime = 5 * time.Minute

// PauseStore persists the pause state across restarts.
type PauseStore interface {
	GetPausedUntil(ctx context.Context) (until time.Time, paused bool, err error)
	SetPausedUntil(ctx context.Context, until time.Time, paused bool) error
}

// CalendarStore persists the busy time windows imported from a calendar
// and the user's own blocks.
type CalendarStore interface {
	CalendarEvents(ctx context.Context) ([]store.CalendarEvent, error)
	ReplaceCalendarEvents(ctx context.Context, events []store.CalendarEvent) error
	ScheduleBlocks(ctx context.Context) ([]store.ScheduleBlock, error)
}

// Quiz is the learning logic (implemented by *quiz.Service).
type Quiz interface {
	Next(ctx context.Context) (quiz.Card, error)
	Answer(ctx context.Context, cardID string, optionID int64) (quiz.AnswerResult, error)
	Dismiss(ctx context.Context, cardID string, timeout bool) error
	Drop(cardID string)
	SetConfig(cfg quiz.Config)
	// Check reports, like Next, why no card could be built, without
	// opening one.
	Check(ctx context.Context) error
}

// Display tells the view how to present a card.
type Display struct {
	Position        string `json:"position"`
	Size            string `json:"size"`
	TimeoutSeconds  int    `json:"timeoutSeconds"`
	WrongFeedbackMs int    `json:"wrongFeedbackMs"`
	StealFocus      bool   `json:"stealFocus"`
	DevMode         bool   `json:"devMode"`
	Sound           bool   `json:"sound"`
	// HintLang names the bridge language of the option hints (idea.md §4
	// "Hard words"), for the language tag on the back of the card.
	HintLang string `json:"hintLang"`
}

// displayLocked derives the Display from the settings. c.mu must be held.
func (c *Controller) displayLocked() Display {
	return Display{
		Position:        c.settings.CardPosition,
		Size:            c.settings.CardSize,
		TimeoutSeconds:  c.settings.CardTimeoutSeconds,
		WrongFeedbackMs: c.settings.WrongFeedbackMs,
		StealFocus:      c.settings.CardStealFocus,
		DevMode:         c.settings.DevMode,
		Sound:           c.settings.CardSound,
		HintLang:        c.settings.HintLang,
	}
}

// View shows and hides the card window. Implementations must not call back
// into the Controller synchronously.
type View interface {
	ShowCard(card quiz.Card, d Display)
	HideCard()
}

// Status is a snapshot for the menu.
type Status struct {
	Schedule    scheduler.Status
	CardVisible bool
	DevMode     bool
	// NoCard says why the last card, on schedule or on demand, could not
	// be shown today; empty once a card was shown or the settings changed.
	NoCard NoCardReason
}

// NoCardReason says why no card could be shown.
type NoCardReason string

const (
	NoCardNone NoCardReason = ""
	// NoCardDailyLimit: the words left are new and the daily limit for new
	// words is reached (quiz.ErrDailyLimit).
	NoCardDailyLimit NoCardReason = "daily_limit"
	// NoCardTooFew: the language pair with the level and category filters
	// leaves too few words (quiz.ErrTooFewConcepts, any other ErrNoCard).
	NoCardTooFew NoCardReason = "too_few"
	// NoCardPaused: GlossPop is paused (ErrPaused).
	NoCardPaused NoCardReason = "paused"
)

// noCardReason maps an error of showing a card to a reason for the user;
// errors that are not about missing cards give NoCardNone.
func noCardReason(err error) NoCardReason {
	switch {
	case errors.Is(err, quiz.ErrDailyLimit):
		return NoCardDailyLimit
	case errors.Is(err, quiz.ErrNoCard):
		return NoCardTooFew
	case errors.Is(err, ErrPaused):
		return NoCardPaused
	default:
		return NoCardNone
	}
}

// Options configure a Controller.
type Options struct {
	Log        *slog.Logger
	Quiz       Quiz
	View       View
	Clock      quiz.Clock
	Rand       *rand.Rand
	Settings   settings.Settings
	PauseStore PauseStore
	Calendar   CalendarStore
	// OnChange, if set, is called in its own goroutine after the state
	// changed, e.g. to refresh the menu.
	OnChange func(Status)
}

type visibleCard struct {
	card      quiz.Card
	shownAt   time.Time
	answered  bool
	heldUntil time.Time    // set by Hold: the back is shown, stay open until then
	log       *slog.Logger // tagged with the cycle_id of this card
}

// Controller runs the card cycle. It is safe for concurrent use.
type Controller struct {
	log        *slog.Logger
	quiz       Quiz
	view       View
	clock      quiz.Clock
	onChange   func(Status)
	kick       chan struct{}
	pauseStore PauseStore
	calendar   CalendarStore

	mu       sync.Mutex
	settings settings.Settings
	sched    *scheduler.Scheduler
	blocks   blocking // calendar events and own blocks, from the CalendarStore
	visible  *visibleCard
	cycle    int64 // counts shown cards; logged as cycle_id from show to close
	noCard   NoCardReason
	noCardAt time.Time // when noCard was set; it is reported on that day only
}

// blocking is what keeps cards away besides settings and pause: calendar
// events that are not ignored and the user's own blocks.
type blocking struct {
	busy   []scheduler.Interval
	weekly []scheduler.WeeklyBlock
}

func (b blocking) apply(cfg scheduler.Config) scheduler.Config {
	cfg.Busy, cfg.Weekly = b.busy, b.weekly
	return cfg
}

func blockingFrom(events []store.CalendarEvent, blocks []store.ScheduleBlock) blocking {
	var b blocking
	for _, e := range events {
		if !e.Ignored {
			b.busy = append(b.busy, scheduler.Interval{Start: e.Start, End: e.End, Kind: scheduler.KindCalendar})
		}
	}
	for _, sb := range blocks {
		if !sb.Weekly() {
			b.busy = append(b.busy, scheduler.Interval{Start: sb.Start, End: sb.End, Kind: scheduler.KindBlock})
			continue
		}
		w := scheduler.WeeklyBlock{From: sb.FromMin, To: sb.ToMin}
		for _, d := range sb.Weekdays {
			w.Days[d] = true
		}
		b.weekly = append(b.weekly, w)
	}
	return b
}

func loadBlocking(ctx context.Context, cs CalendarStore) (blocking, error) {
	events, err := cs.CalendarEvents(ctx)
	if err != nil {
		return blocking{}, fmt.Errorf("load calendar events: %w", err)
	}
	blocks, err := cs.ScheduleBlocks(ctx)
	if err != nil {
		return blocking{}, fmt.Errorf("load schedule blocks: %w", err)
	}
	return blockingFrom(events, blocks), nil
}

// New creates a controller and plans the first card.
func New(o Options) (*Controller, error) {
	cfg, err := scheduler.ConfigFromSettings(o.Settings)
	if err != nil {
		return nil, fmt.Errorf("schedule settings: %w", err)
	}
	log := o.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	var blocks blocking
	if o.Calendar != nil {
		if blocks, err = loadBlocking(context.Background(), o.Calendar); err != nil {
			log.Warn("load blocked times", "error", err)
		}
	}
	cfg = blocks.apply(cfg)
	c := &Controller{
		log:        log,
		quiz:       o.Quiz,
		view:       o.View,
		clock:      o.Clock,
		onChange:   o.OnChange,
		kick:       make(chan struct{}, 1),
		pauseStore: o.PauseStore,
		calendar:   o.Calendar,
		settings:   o.Settings,
		blocks:     blocks,
		sched:      scheduler.New(cfg, o.Rand, o.Clock.Now()),
	}
	c.quiz.SetConfig(quiz.ConfigFromSettings(o.Settings))
	if o.PauseStore != nil {
		if until, paused, err := o.PauseStore.GetPausedUntil(context.Background()); err != nil {
			log.Warn("load pause state", "error", err)
		} else if paused {
			now := o.Clock.Now()
			if !until.IsZero() && !now.Before(until) {
				_ = o.PauseStore.SetPausedUntil(context.Background(), time.Time{}, false)
			} else {
				c.sched.Pause(until)
				log.Info("restored pause", "until", fmtTime(until))
			}
		}
	}
	c.log.Info("schedule planned", "status", fmtStatus(c.sched.Status()))
	return c, nil
}

// VisibleCard returns the currently visible card and its display parameters,
// or nil if no card is on screen.
func (c *Controller) VisibleCard() (*quiz.Card, *Display) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.visible == nil {
		return nil, nil
	}
	card := c.visible.card
	d := c.displayLocked()
	return &card, &d
}

// Settings returns the settings in use.
func (c *Controller) Settings() settings.Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settings
}

// Status returns the current state.
func (c *Controller) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.statusLocked()
}

func (c *Controller) statusLocked() Status {
	st := Status{Schedule: c.sched.Status(), CardVisible: c.visible != nil, DevMode: c.settings.DevMode}
	// A new day lifts the daily limit, and the reason is told for the last
	// attempt only, so it does not outlive the day.
	if y, m, d := c.clock.Now().Date(); c.noCard != NoCardNone {
		if y2, m2, d2 := c.noCardAt.Date(); y == y2 && m == m2 && d == d2 {
			st.NoCard = c.noCard
		}
	}
	return st
}

// setNoCardLocked remembers why a card could not be shown (NoCardNone
// clears it).
func (c *Controller) setNoCardLocked(r NoCardReason) {
	c.noCard, c.noCardAt = r, c.clock.Now()
}

// CheckCard tells whether a card could be shown now with the current
// settings, ignoring the schedule and a pause: NoCardNone, NoCardDailyLimit
// or NoCardTooFew. Nothing is shown or recorded.
func (c *Controller) CheckCard(ctx context.Context) (NoCardReason, error) {
	err := c.quiz.Check(ctx)
	if err == nil {
		return NoCardNone, nil
	}
	if r := noCardReason(err); r != NoCardNone {
		return r, nil
	}
	return NoCardNone, fmt.Errorf("check card: %w", err)
}

// ApplySettings switches to new settings. The schedule is planned anew only
// if a schedule setting changed.
func (c *Controller) ApplySettings(s settings.Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	cfg, err := scheduler.ConfigFromSettings(s)
	if err != nil {
		return fmt.Errorf("schedule settings: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	oldCfg, _ := scheduler.ConfigFromSettings(c.settings)
	oldCfg = c.blocks.apply(oldCfg)
	cfg = c.blocks.apply(cfg)
	c.settings = s
	c.quiz.SetConfig(quiz.ConfigFromSettings(s))
	// The reason may no longer hold (filters, limit); the next attempt
	// tells anew.
	c.setNoCardLocked(NoCardNone)
	if !oldCfg.Equal(cfg) {
		c.sched.SetConfig(cfg, c.clock.Now())
		c.log.Info("schedule changed", "status", fmtStatus(c.sched.Status()))
	}
	c.changedLocked()
	return nil
}

// Now returns the controller's current time (the injected clock).
func (c *Controller) Now() time.Time { return c.clock.Now() }

// ImportCalendar parses an ICS calendar, stores its busy intervals for the
// next year and replans cards around them.
func (c *Controller) ImportCalendar(ctx context.Context, r io.Reader) (int, error) {
	events, err := ics.Parse(r)
	if err != nil {
		return 0, fmt.Errorf("parse calendar: %w", err)
	}
	now := c.clock.Now()
	// shortcut: recurring events are expanded one year ahead; re-import to extend.
	intervals, err := ics.Occurrences(events, now, now.AddDate(1, 0, 0))
	if err != nil {
		return 0, fmt.Errorf("expand calendar: %w", err)
	}
	stored := make([]store.CalendarEvent, 0, len(intervals))
	for _, iv := range intervals {
		stored = append(stored, store.CalendarEvent{UID: iv.UID, Title: iv.Summary, Start: iv.Start, End: iv.End})
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calendar == nil {
		return 0, errors.New("calendar storage is not configured")
	}
	if err := c.calendar.ReplaceCalendarEvents(ctx, stored); err != nil {
		return 0, fmt.Errorf("save calendar: %w", err)
	}
	if err := c.reloadBlockingLocked(ctx); err != nil {
		return 0, err
	}
	c.log.Info("calendar imported", "events", len(stored))
	return len(stored), nil
}

// ReloadSchedule rereads calendar events and own blocks, e.g. after one was
// ignored, added or removed, and plans the next card anew if they changed.
func (c *Controller) ReloadSchedule(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calendar == nil {
		return errors.New("calendar storage is not configured")
	}
	return c.reloadBlockingLocked(ctx)
}

func (c *Controller) reloadBlockingLocked(ctx context.Context) error {
	blocks, err := loadBlocking(ctx, c.calendar)
	if err != nil {
		return err
	}
	cfg, err := scheduler.ConfigFromSettings(c.settings)
	if err != nil {
		return fmt.Errorf("schedule settings: %w", err)
	}
	oldCfg := c.blocks.apply(cfg)
	c.blocks = blocks
	if cfg = blocks.apply(cfg); !oldCfg.Equal(cfg) {
		c.sched.SetConfig(cfg, c.clock.Now())
		c.log.Info("schedule changed", "busy", len(blocks.busy), "weekly", len(blocks.weekly),
			"status", fmtStatus(c.sched.Status()))
		c.changedLocked()
		c.kickRun()
	}
	return nil
}

// Timeline splits [from, to) into segments: when cards may appear and, if
// not, why (settings, calendar, own blocks, pause). It also returns the
// current status with the next planned card.
func (c *Controller) Timeline(from, to time.Time) ([]scheduler.Segment, Status, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cfg, err := scheduler.ConfigFromSettings(c.settings)
	if err != nil {
		return nil, Status{}, fmt.Errorf("schedule settings: %w", err)
	}
	st := c.statusLocked()
	var pause scheduler.Interval
	if st.Schedule.State == scheduler.Paused {
		pause = scheduler.Interval{Start: c.clock.Now(), End: st.Schedule.PausedUntil}
	}
	return c.blocks.apply(cfg).Timeline(from, to, pause), st, nil
}

// Tick shows a card when one is due and closes a card nobody reacted to.
func (c *Controller) Tick(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clock.Now()

	if v := c.visible; v != nil {
		if now.Before(c.closeDeadlineLocked(v)) {
			return
		}
		if !v.answered {
			if err := c.quiz.Dismiss(ctx, v.card.ID, true); err != nil {
				v.log.Error("record timeout", "card", v.card.ID, "error", err)
			}
		}
		c.closeLocked(now, ReasonTimeout)
		return
	}
	if c.sched.Tick(now) {
		if err := c.showLocked(ctx, now); err != nil {
			c.log.Warn("scheduled card not shown", "error", err)
		}
	}
	c.changedLocked()
}

// ShowNow shows a card immediately. Only allowed in developer mode. A card
// that is still visible is replaced: unanswered, it counts as dismissed (as
// with Esc). Otherwise the request would be refused silently until the
// visible card timed out, even when it was no longer on screen.
func (c *Controller) ShowNow(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.settings.DevMode {
		c.log.Warn("card on demand refused: developer mode is off")
		return ErrDevModeOff
	}
	if v := c.visible; v != nil {
		c.dismissLocked(ctx, v)
		c.closeLocked(c.clock.Now(), ReasonReplaced)
	}
	if !c.sched.Begin() {
		c.setNoCardLocked(NoCardPaused)
		c.changedLocked()
		return ErrPaused
	}
	err := c.showLocked(ctx, c.clock.Now())
	c.changedLocked()
	return err
}

// showLocked fetches the next card and shows it. The scheduler is already
// Showing; on error it plans the next interval.
func (c *Controller) showLocked(ctx context.Context, now time.Time) error {
	card, err := c.quiz.Next(ctx)
	if err != nil {
		c.sched.CardClosed(now)
		if r := noCardReason(err); r != NoCardNone {
			c.setNoCardLocked(r)
		}
		return fmt.Errorf("next card (%s → %s): %w", c.settings.TargetLang, c.settings.SourceLang, err)
	}
	c.setNoCardLocked(NoCardNone)
	c.cycle++
	log := logging.WithCycle(c.log, c.cycle)
	c.visible = &visibleCard{card: card, shownAt: now, log: log}
	c.view.ShowCard(card, c.displayLocked())
	// No words in the log (idea.md §8.9): the card ID identifies the concept.
	log.Info("card shown", "card", card.ID, "mode", card.Mode, "repeat", card.IsRepeat,
		"hinted", card.Context != nil || slices.ContainsFunc(card.Options, func(o quiz.Option) bool { return o.Hint != "" }),
		"pair", card.Pair.Target+"→"+card.Pair.Source)
	c.kickRun()
	return nil
}

// Answer evaluates the chosen option of the visible card. The card stays
// visible for the feedback until the page calls Close.
func (c *Controller) Answer(ctx context.Context, cardID string, optionID int64) (quiz.AnswerResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.visible
	if v == nil || v.card.ID != cardID || v.answered {
		return quiz.AnswerResult{}, ErrNoVisibleCard
	}
	res, err := c.quiz.Answer(ctx, cardID, optionID)
	if err != nil {
		return quiz.AnswerResult{}, err
	}
	v.answered = true
	v.log.Info("card answered", "card", cardID, "correct", res.Correct)
	c.kickRun() // the close deadline changed
	return res, nil
}

// Hold keeps the answered visible card open for HoldTime from now while
// the user reads its back, instead of closing it after the feedback.
func (c *Controller) Hold(cardID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.visible
	if v == nil || v.card.ID != cardID {
		return ErrNoVisibleCard
	}
	if !v.answered {
		return ErrNotAnswered
	}
	v.heldUntil = c.clock.Now().Add(HoldTime)
	v.log.Info("card held", "card", cardID)
	c.kickRun() // the close deadline changed
	return nil
}

// Close hides the visible card. An unanswered card counts as dismissed.
func (c *Controller) Close(ctx context.Context, cardID, reason string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.visible
	if v == nil || (cardID != "" && v.card.ID != cardID) {
		return ErrNoVisibleCard
	}
	c.dismissLocked(ctx, v)
	c.closeLocked(c.clock.Now(), reason)
	return nil
}

// DropRemovedCard hides the visible card without recording it when one of its
// options no longer exists (all reports whether every given concept still
// exists), e.g. after its deck or term was deleted. Recording it would fail
// on the missing concept, or credit a concept that later reuses the ID.
func (c *Controller) DropRemovedCard(ctx context.Context, all func(ctx context.Context, ids []int64) (bool, error)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.visible
	if v == nil {
		return nil
	}
	ids := make([]int64, 0, len(v.card.Options))
	for _, o := range v.card.Options {
		ids = append(ids, o.ID)
	}
	ok, err := all(ctx, ids)
	if err != nil {
		return fmt.Errorf("check concepts of the visible card: %w", err)
	}
	if ok {
		return nil
	}
	c.quiz.Drop(v.card.ID)
	v.answered = true // nothing left to record
	c.closeLocked(c.clock.Now(), "concept removed")
	return nil
}

func (c *Controller) dismissLocked(ctx context.Context, v *visibleCard) {
	if v.answered {
		return
	}
	if err := c.quiz.Dismiss(ctx, v.card.ID, false); err != nil {
		v.log.Error("record dismissal", "card", v.card.ID, "error", err)
	}
}

func (c *Controller) closeLocked(now time.Time, reason string) {
	v := c.visible
	c.visible = nil
	c.view.HideCard()
	c.sched.CardClosed(now)
	v.log.Info("card closed", "card", v.card.ID, "reason", reason, "answered", v.answered,
		"next", fmtStatus(c.sched.Status()))
	c.changedLocked()
	c.kickRun()
}

// closeDeadlineLocked is when a visible card goes away on its own: after
// the timeout, or for an answered card once the feedback had time (in case
// the page never reports back).
func (c *Controller) closeDeadlineLocked(v *visibleCard) time.Time {
	if !v.heldUntil.IsZero() {
		return v.heldUntil
	}
	d := time.Duration(c.settings.CardTimeoutSeconds) * time.Second
	if v.answered {
		d += time.Duration(c.settings.WrongFeedbackMs)*time.Millisecond + 5*time.Second
	}
	return v.shownAt.Add(d)
}

// Pause stops cards until the given time (zero: until Resume) and closes a
// visible card.
func (c *Controller) Pause(ctx context.Context, until time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.visible
	c.sched.Pause(until)
	if v != nil {
		c.dismissLocked(ctx, v)
		c.closeLocked(c.clock.Now(), ReasonPaused)
	}
	c.log.Info("paused", "until", fmtTime(until))
	if c.pauseStore != nil {
		if err := c.pauseStore.SetPausedUntil(ctx, until, true); err != nil {
			c.log.Warn("persist pause", "error", err)
		}
	}
	c.changedLocked()
	c.kickRun()
}

// Resume ends a pause.
func (c *Controller) Resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sched.Resume(c.clock.Now())
	if c.noCard == NoCardPaused {
		c.setNoCardLocked(NoCardNone)
	}
	c.log.Info("resumed", "status", fmtStatus(c.sched.Status()))
	if c.pauseStore != nil {
		if err := c.pauseStore.SetPausedUntil(context.Background(), time.Time{}, false); err != nil {
			c.log.Warn("clear pause", "error", err)
		}
	}
	c.changedLocked()
	c.kickRun()
}

// Woke restarts the interval after the computer woke from sleep.
func (c *Controller) Woke() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sched.Woke(c.clock.Now())
	c.log.Info("woke from sleep", "status", fmtStatus(c.sched.Status()))
	c.changedLocked()
	c.kickRun()
}

// NextWake returns when Tick has something to do next.
func (c *Controller) NextWake() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v := c.visible; v != nil {
		return c.closeDeadlineLocked(v), true
	}
	return c.sched.NextWake()
}

// Run ticks until ctx ends. It sleeps until the next wake-up (at most
// maxSleep) and starts over early when the state changes.
func (c *Controller) Run(ctx context.Context) {
	for {
		wait := maxSleep
		if t, ok := c.NextWake(); ok {
			wait = max(min(t.Sub(c.clock.Now()), wait), 0)
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-c.kick:
			timer.Stop()
		case <-timer.C:
			c.Tick(ctx)
		}
	}
}

func (c *Controller) kickRun() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

func (c *Controller) changedLocked() {
	if c.onChange != nil {
		go c.onChange(c.statusLocked())
	}
}

func fmtStatus(s scheduler.Status) string {
	switch s.State {
	case scheduler.Waiting:
		return "next card " + fmtTime(s.Due)
	case scheduler.Paused:
		return "paused until " + fmtTime(s.PausedUntil)
	default:
		return s.State.String()
	}
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return "further notice"
	}
	return t.Format("2006-01-02 15:04:05")
}
