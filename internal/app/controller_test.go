package app

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"glosspop/internal/quiz"
	"glosspop/internal/scheduler"
	"glosspop/internal/settings"
	"glosspop/internal/store"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Set(t time.Time)     { c.mu.Lock(); c.t = t; c.mu.Unlock() }
func (c *fakeClock) Add(d time.Duration) { c.Set(c.Now().Add(d)) }

// fakeQuiz hands out numbered cards; option 1 is always correct.
type fakeQuiz struct {
	n         int
	noCard    bool
	noCardErr error // returned instead of quiz.ErrNoCard when set
	answered  []string
	dismissed map[string]bool // card → timeout
	cfg       quiz.Config
}

func (q *fakeQuiz) Next(context.Context) (quiz.Card, error) {
	if q.noCard {
		return quiz.Card{}, q.noCardError()
	}
	q.n++
	return quiz.Card{ID: fmt.Sprint(q.n), Prompt: fmt.Sprint("word ", q.n)}, nil
}

func (q *fakeQuiz) Answer(_ context.Context, id string, opt int64) (quiz.AnswerResult, error) {
	q.answered = append(q.answered, id)
	return quiz.AnswerResult{Correct: opt == 1, CorrectOptionID: 1}, nil
}

func (q *fakeQuiz) Dismiss(_ context.Context, id string, timeout bool) error {
	if q.dismissed == nil {
		q.dismissed = map[string]bool{}
	}
	q.dismissed[id] = timeout
	return nil
}

func (q *fakeQuiz) noCardError() error {
	if q.noCardErr != nil {
		return q.noCardErr
	}
	return quiz.ErrNoCard
}

func (q *fakeQuiz) Check(context.Context) error {
	if q.noCard {
		return q.noCardError()
	}
	return nil
}

func (q *fakeQuiz) Drop(string)               {}
func (q *fakeQuiz) SetConfig(cfg quiz.Config) { q.cfg = cfg }

type fakeView struct {
	shown   []quiz.Card
	display Display
	hidden  int
}

func (v *fakeView) ShowCard(c quiz.Card, d Display) { v.shown = append(v.shown, c); v.display = d }
func (v *fakeView) HideCard()                       { v.hidden++ }

type fakeCalendar struct {
	events   []store.CalendarEvent
	replaced []store.CalendarEvent
	blocks   []store.ScheduleBlock
}

func (c *fakeCalendar) ScheduleBlocks(context.Context) ([]store.ScheduleBlock, error) {
	return c.blocks, nil
}

func (c *fakeCalendar) CalendarEvents(context.Context) ([]store.CalendarEvent, error) {
	return c.events, nil
}

func (c *fakeCalendar) ReplaceCalendarEvents(_ context.Context, events []store.CalendarEvent) error {
	c.events = events
	c.replaced = events
	return nil
}

type fixture struct {
	c     *Controller
	clock *fakeClock
	quiz  *fakeQuiz
	view  *fakeView
	cal   *fakeCalendar
}

func newFixture(t *testing.T, mod func(*settings.Settings)) fixture {
	t.Helper()
	s := settings.Default()
	s.QuietFrom, s.QuietTo = "", ""
	if mod != nil {
		mod(&s)
	}
	f := fixture{
		clock: &fakeClock{t: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)},
		quiz:  &fakeQuiz{},
		view:  &fakeView{},
		cal:   &fakeCalendar{},
	}
	c, err := New(Options{Quiz: f.quiz, View: f.view, Clock: f.clock, Rand: rand.New(rand.NewPCG(1, 2)), Settings: s, Calendar: f.cal})
	if err != nil {
		t.Fatal(err)
	}
	f.c = c
	return f
}

// tickAtDue moves the clock to the next planned wake-up and ticks.
func (f fixture) tickAtDue(t *testing.T) {
	t.Helper()
	due, ok := f.c.NextWake()
	if !ok {
		t.Fatal("nothing planned")
	}
	f.clock.Set(due)
	f.c.Tick(context.Background())
}

func TestScheduledCardsChange(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	f.c.Tick(ctx)
	if len(f.view.shown) != 0 {
		t.Fatal("card shown before the interval passed")
	}

	f.tickAtDue(t)
	if len(f.view.shown) != 1 {
		t.Fatalf("shown = %d, want 1", len(f.view.shown))
	}
	first := f.view.shown[0]
	if d := f.view.display; d.TimeoutSeconds != 30 || d.Position != settings.PositionTopRight || d.Size != settings.SizeMedium {
		t.Errorf("display = %+v", d)
	}
	if _, err := f.c.Answer(ctx, first.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Answer(ctx, first.ID, 1); !errors.Is(err, ErrNoVisibleCard) {
		t.Errorf("second answer: err = %v, want ErrNoVisibleCard", err)
	}
	if err := f.c.Close(ctx, first.ID, ReasonAnswered); err != nil {
		t.Fatal(err)
	}
	if f.view.hidden != 1 || len(f.quiz.dismissed) != 0 {
		t.Errorf("hidden = %d, dismissed = %v", f.view.hidden, f.quiz.dismissed)
	}

	start := f.clock.Now()
	f.tickAtDue(t)
	if d := f.clock.Now().Sub(start); d < 10*time.Minute || d > 20*time.Minute {
		t.Errorf("second card after %v, want 10–20 min", d)
	}
	if len(f.view.shown) != 2 || f.view.shown[1].ID == first.ID {
		t.Fatalf("want a new card, got %+v", f.view.shown)
	}
}

func TestTimeoutDismisses(t *testing.T) {
	f := newFixture(t, nil)
	f.tickAtDue(t)
	id := f.view.shown[0].ID

	f.clock.Add(29 * time.Second)
	f.c.Tick(context.Background())
	if f.view.hidden != 0 {
		t.Fatal("hidden before the timeout")
	}
	if w, _ := f.c.NextWake(); !w.Equal(f.clock.Now().Add(time.Second)) {
		t.Errorf("NextWake = %v, want the timeout", w)
	}
	f.clock.Add(time.Second)
	f.c.Tick(context.Background())
	if f.view.hidden != 1 || !f.quiz.dismissed[id] {
		t.Fatalf("hidden = %d, dismissed = %v; want hidden by timeout", f.view.hidden, f.quiz.dismissed)
	}
	if f.c.Status().CardVisible {
		t.Error("card still visible")
	}
}

func TestEscDismisses(t *testing.T) {
	f := newFixture(t, nil)
	f.tickAtDue(t)
	id := f.view.shown[0].ID
	if err := f.c.Close(context.Background(), id, ReasonEsc); err != nil {
		t.Fatal(err)
	}
	if timeout, ok := f.quiz.dismissed[id]; !ok || timeout {
		t.Errorf("dismissed = %v, want dismissed without timeout", f.quiz.dismissed)
	}
	if err := f.c.Close(context.Background(), id, ReasonEsc); !errors.Is(err, ErrNoVisibleCard) {
		t.Errorf("closing twice: err = %v", err)
	}
}

func TestShowNowNeedsDevMode(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	if err := f.c.ShowNow(ctx); !errors.Is(err, ErrDevModeOff) {
		t.Fatalf("ShowNow without dev mode: err = %v, want ErrDevModeOff", err)
	}
	if len(f.view.shown) != 0 {
		t.Fatal("card shown without dev mode")
	}

	s := f.c.Settings()
	s.DevMode, s.CardSound = true, true
	if err := f.c.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	if err := f.c.ShowNow(ctx); err != nil {
		t.Fatalf("ShowNow in dev mode: %v", err)
	}
	if len(f.view.shown) != 1 || !f.view.display.DevMode || !f.view.display.Sound {
		t.Fatalf("shown = %d, display = %+v", len(f.view.shown), f.view.display)
	}
}

// ShowNow while an unanswered card is still on screen (or thought to be)
// replaces it: the old card counts as dismissed and a new one is shown.
func TestShowNowReplacesVisibleCard(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, func(s *settings.Settings) { s.DevMode = true })
	if err := f.c.ShowNow(ctx); err != nil {
		t.Fatal(err)
	}
	first := f.view.shown[0].ID

	f.clock.Add(10 * time.Second) // not answered, still before the timeout
	if err := f.c.ShowNow(ctx); err != nil {
		t.Fatalf("second ShowNow: %v", err)
	}
	if len(f.view.shown) != 2 || f.view.hidden != 1 {
		t.Fatalf("shown = %d, hidden = %d; want the old card hidden and a new one shown", len(f.view.shown), f.view.hidden)
	}
	if timeout, ok := f.quiz.dismissed[first]; !ok || timeout {
		t.Errorf("dismissed = %v, want the first card dismissed without timeout", f.quiz.dismissed)
	}
	second := f.view.shown[1].ID
	if card, _ := f.c.VisibleCard(); card == nil || card.ID != second {
		t.Fatalf("visible card = %v, want %s", card, second)
	}

	// The new card gets its own full timeout.
	if w, _ := f.c.NextWake(); !w.Equal(f.clock.Now().Add(30 * time.Second)) {
		t.Errorf("NextWake = %v, want the timeout of the new card", w)
	}

	// An answered card is replaced without recording anything else.
	if _, err := f.c.Answer(ctx, second, 1); err != nil {
		t.Fatal(err)
	}
	if err := f.c.ShowNow(ctx); err != nil {
		t.Fatalf("ShowNow after an answer: %v", err)
	}
	if _, ok := f.quiz.dismissed[second]; ok {
		t.Error("answered card recorded as dismissed")
	}
	if len(f.view.shown) != 3 {
		t.Errorf("shown = %d, want 3", len(f.view.shown))
	}
}

// After an unanswered card timed out, ShowNow shows the next one.
func TestShowNowAfterTimeout(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, func(s *settings.Settings) { s.DevMode = true })
	if err := f.c.ShowNow(ctx); err != nil {
		t.Fatal(err)
	}
	f.clock.Add(30 * time.Second)
	f.c.Tick(ctx)
	if f.c.Status().CardVisible {
		t.Fatal("card still visible after the timeout")
	}
	if err := f.c.ShowNow(ctx); err != nil {
		t.Fatalf("ShowNow after the timeout: %v", err)
	}
	if len(f.view.shown) != 2 {
		t.Errorf("shown = %d, want 2", len(f.view.shown))
	}
}

func TestPauseClosesAndBlocks(t *testing.T) {
	f := newFixture(t, func(s *settings.Settings) { s.DevMode = true })
	ctx := context.Background()
	f.tickAtDue(t)
	id := f.view.shown[0].ID

	f.c.Pause(ctx, time.Time{})
	if f.view.hidden != 1 || f.quiz.dismissed[id] {
		t.Fatalf("hidden = %d, dismissed = %v; want closed without timeout", f.view.hidden, f.quiz.dismissed)
	}
	if err := f.c.ShowNow(ctx); !errors.Is(err, ErrPaused) {
		t.Errorf("ShowNow while paused: err = %v, want ErrPaused", err)
	}
	f.clock.Add(48 * time.Hour)
	f.c.Tick(ctx)
	if len(f.view.shown) != 1 {
		t.Fatal("card shown during pause")
	}

	f.c.Resume()
	f.tickAtDue(t)
	if len(f.view.shown) != 2 {
		t.Fatal("no card after resume")
	}
}

func TestNoCardPlansNextInterval(t *testing.T) {
	f := newFixture(t, nil)
	f.quiz.noCard = true
	f.tickAtDue(t)
	if len(f.view.shown) != 0 || f.c.Status().CardVisible {
		t.Fatal("card shown without words")
	}
	if _, ok := f.c.NextWake(); !ok {
		t.Fatal("no next interval planned")
	}
}

func TestNoCardReason(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, func(s *settings.Settings) { s.DevMode = true })
	f.quiz.noCard, f.quiz.noCardErr = true, quiz.ErrDailyLimit

	f.tickAtDue(t)
	if got := f.c.Status().NoCard; got != NoCardDailyLimit {
		t.Fatalf("NoCard after scheduled attempt = %q, want %q", got, NoCardDailyLimit)
	}
	f.quiz.noCardErr = quiz.ErrTooFewConcepts
	if err := f.c.ShowNow(ctx); !errors.Is(err, quiz.ErrNoCard) {
		t.Fatalf("ShowNow() = %v, want ErrNoCard", err)
	}
	if got := f.c.Status().NoCard; got != NoCardTooFew {
		t.Fatalf("NoCard after ShowNow = %q, want %q", got, NoCardTooFew)
	}

	// The reason belongs to the day it was found.
	f.clock.Add(24 * time.Hour)
	if got := f.c.Status().NoCard; got != NoCardNone {
		t.Fatalf("NoCard on the next day = %q, want none", got)
	}

	// Changed settings clear it; so does a card that is shown.
	_ = f.c.ShowNow(ctx)
	if err := f.c.ApplySettings(f.c.Settings()); err != nil {
		t.Fatal(err)
	}
	if got := f.c.Status().NoCard; got != NoCardNone {
		t.Fatalf("NoCard after ApplySettings = %q, want none", got)
	}
	_ = f.c.ShowNow(ctx)
	f.quiz.noCard = false
	if err := f.c.ShowNow(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.c.Status().NoCard; got != NoCardNone {
		t.Fatalf("NoCard after a shown card = %q, want none", got)
	}

	// Paused: ShowNow is refused and says so until Resume.
	f.c.Pause(ctx, time.Time{})
	if err := f.c.ShowNow(ctx); !errors.Is(err, ErrPaused) {
		t.Fatalf("ShowNow() while paused = %v, want ErrPaused", err)
	}
	if got := f.c.Status().NoCard; got != NoCardPaused {
		t.Fatalf("NoCard while paused = %q, want %q", got, NoCardPaused)
	}
	f.c.Resume()
	if got := f.c.Status().NoCard; got != NoCardNone {
		t.Fatalf("NoCard after Resume = %q, want none", got)
	}
}

func TestCheckCard(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		noCard bool
		err    error
		want   NoCardReason
	}{
		{want: NoCardNone},
		{noCard: true, err: quiz.ErrDailyLimit, want: NoCardDailyLimit},
		{noCard: true, err: quiz.ErrTooFewConcepts, want: NoCardTooFew},
		{noCard: true, want: NoCardTooFew}, // plain ErrNoCard
	}
	for _, tt := range tests {
		f := newFixture(t, nil)
		f.quiz.noCard, f.quiz.noCardErr = tt.noCard, tt.err
		got, err := f.c.CheckCard(ctx)
		if err != nil || got != tt.want {
			t.Errorf("CheckCard() with %v = %q, %v; want %q", tt.err, got, err, tt.want)
		}
		if len(f.view.shown) != 0 || f.c.Status().NoCard != NoCardNone {
			t.Errorf("CheckCard() with %v showed a card or set the status", tt.err)
		}
	}
	f := newFixture(t, nil)
	f.quiz.noCard, f.quiz.noCardErr = true, errors.New("disk on fire")
	if _, err := f.c.CheckCard(ctx); err == nil {
		t.Error("CheckCard() hid a repository error")
	}
}

func TestApplySettings(t *testing.T) {
	f := newFixture(t, nil)
	s := f.c.Settings()
	s.IntervalMinMinutes, s.IntervalMaxMinutes = 1, 1
	s.TargetLang = "en"
	if err := f.c.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	if w, _ := f.c.NextWake(); !w.Equal(f.clock.Now().Add(time.Minute)) {
		t.Errorf("NextWake = %v, want in 1 min", w)
	}
	if f.quiz.cfg.Pair.Target != "en" {
		t.Errorf("quiz pair = %+v, want target en", f.quiz.cfg.Pair)
	}

	bad := s
	bad.OptionsCount = 99
	if err := f.c.ApplySettings(bad); err == nil {
		t.Fatal("invalid settings accepted")
	}
	if f.c.Settings().OptionsCount != s.OptionsCount {
		t.Error("invalid settings applied")
	}
}

type fakePauseStore struct {
	until  time.Time
	paused bool
}

func (s *fakePauseStore) GetPausedUntil(context.Context) (time.Time, bool, error) {
	return s.until, s.paused, nil
}

func (s *fakePauseStore) SetPausedUntil(_ context.Context, until time.Time, paused bool) error {
	s.until, s.paused = until, paused
	return nil
}

func TestPausePersistedAcrossRestart(t *testing.T) {
	s := settings.Default()
	s.QuietFrom, s.QuietTo = "", ""
	clock := &fakeClock{t: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)}
	ps := &fakePauseStore{}

	c1, err := New(Options{
		Quiz: &fakeQuiz{}, View: &fakeView{}, Clock: clock,
		Rand: rand.New(rand.NewPCG(1, 2)), Settings: s, PauseStore: ps,
	})
	if err != nil {
		t.Fatal(err)
	}
	pauseUntil := clock.Now().Add(time.Hour)
	c1.Pause(context.Background(), pauseUntil)

	if !ps.paused {
		t.Fatal("pause not persisted")
	}
	if !ps.until.Equal(pauseUntil) {
		t.Fatalf("persisted until = %v, want %v", ps.until, pauseUntil)
	}

	c2, err := New(Options{
		Quiz: &fakeQuiz{}, View: &fakeView{}, Clock: clock,
		Rand: rand.New(rand.NewPCG(3, 4)), Settings: s, PauseStore: ps,
	})
	if err != nil {
		t.Fatal(err)
	}
	st := c2.Status()
	if st.Schedule.State.String() != "paused" {
		t.Fatalf("state after restart = %s, want paused", st.Schedule.State)
	}

	c2.Resume()
	if ps.paused {
		t.Fatal("pause not cleared on resume")
	}
}

func TestExpiredPauseClearedOnStart(t *testing.T) {
	s := settings.Default()
	s.QuietFrom, s.QuietTo = "", ""
	clock := &fakeClock{t: time.Date(2026, 12, 21, 14, 0, 0, 0, time.UTC)}
	ps := &fakePauseStore{
		paused: true,
		until:  time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC),
	}

	c, err := New(Options{
		Quiz: &fakeQuiz{}, View: &fakeView{}, Clock: clock,
		Rand: rand.New(rand.NewPCG(1, 2)), Settings: s, PauseStore: ps,
	})
	if err != nil {
		t.Fatal(err)
	}
	st := c.Status()
	if st.Schedule.State.String() == "paused" {
		t.Fatal("expired pause should not be restored")
	}
	if ps.paused {
		t.Fatal("expired pause not cleared in store")
	}
}

func TestWokeRestartsInterval(t *testing.T) {
	f := newFixture(t, nil)
	f.clock.Add(5 * time.Hour)
	f.c.Woke()
	w, _ := f.c.NextWake()
	if d := w.Sub(f.clock.Now()); d < 10*time.Minute || d > 20*time.Minute {
		t.Errorf("next card in %v after waking, want 10–20 min", d)
	}
}

func TestImportCalendarBlocksScheduledCard(t *testing.T) {
	f := newFixture(t, nil) // plans a card around 12:10–12:20
	cal := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n" +
		"DTSTART:20261221T120000Z\r\nDTEND:20261221T130000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	n, err := f.c.ImportCalendar(context.Background(), strings.NewReader(cal))
	if err != nil {
		t.Fatalf("ImportCalendar() error = %v", err)
	}
	if n != 1 || len(f.cal.events) != 1 {
		t.Fatalf("imported %d events, stored %+v; want 1", n, f.cal.events)
	}
	w, ok := f.c.NextWake()
	if !ok {
		t.Fatal("nothing planned after import")
	}
	start := time.Date(2026, 12, 21, 13, 10, 0, 0, time.UTC)
	end := time.Date(2026, 12, 21, 13, 20, 0, 0, time.UTC)
	if w.Before(start) || w.After(end) {
		t.Errorf("next card = %v, want %v–%v after the event", w, start, end)
	}

	if _, err := f.c.ImportCalendar(context.Background(), strings.NewReader("broken")); err == nil {
		t.Fatal("invalid ICS accepted")
	}
	if len(f.cal.events) != 1 {
		t.Fatal("invalid import changed stored events")
	}
}

func TestNewLoadsCalendarEvents(t *testing.T) {
	s := settings.Default()
	s.QuietFrom, s.QuietTo = "", ""
	c, err := New(Options{
		Quiz: &fakeQuiz{}, View: &fakeView{},
		Clock:    &fakeClock{t: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)},
		Rand:     rand.New(rand.NewPCG(1, 2)),
		Settings: s,
		Calendar: &fakeCalendar{events: []store.CalendarEvent{{
			Start: time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC),
			End:   time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC),
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w, ok := c.NextWake()
	if !ok {
		t.Fatal("nothing planned")
	}
	if w.Before(time.Date(2026, 12, 21, 13, 10, 0, 0, time.UTC)) || w.After(time.Date(2026, 12, 21, 13, 20, 0, 0, time.UTC)) {
		t.Errorf("next card = %v, want 13:10–13:20 after stored event", w)
	}
}

func TestReloadScheduleAppliesIgnoresAndBlocks(t *testing.T) {
	f := newFixture(t, nil) // Monday 12:00 UTC, no quiet hours
	ctx := context.Background()
	utc := func(h, m int) time.Time { return time.Date(2026, 12, 21, h, m, 0, 0, time.UTC) }
	f.cal.events = []store.CalendarEvent{{UID: "a", Title: "Meeting", Start: utc(12, 0), End: utc(13, 0)}}
	steps := []struct {
		name     string
		mod      func()
		from, to time.Time
	}{
		{"calendar event blocks", func() {}, utc(13, 10), utc(13, 20)},
		{"ignored event no longer blocks", func() { f.cal.events[0].Ignored = true }, utc(12, 10), utc(12, 20)},
		{"weekly block on Monday", func() {
			f.cal.blocks = []store.ScheduleBlock{{Weekdays: []time.Weekday{time.Monday}, FromMin: 12 * 60, ToMin: 14 * 60}}
		}, utc(14, 10), utc(14, 20)},
		{"one-off block after it", func() {
			f.cal.blocks = append(f.cal.blocks, store.ScheduleBlock{Start: utc(14, 0), End: utc(15, 0)})
		}, utc(15, 10), utc(15, 20)},
	}
	for _, st := range steps {
		st.mod()
		if err := f.c.ReloadSchedule(ctx); err != nil {
			t.Fatalf("%s: %v", st.name, err)
		}
		w, ok := f.c.NextWake()
		if !ok || w.Before(st.from) || w.After(st.to) {
			t.Errorf("%s: next card = %v, want %v–%v", st.name, w, st.from, st.to)
		}
	}

	segs, status, err := f.c.Timeline(utc(11, 0), utc(16, 0))
	if err != nil {
		t.Fatal(err)
	}
	want := []scheduler.Segment{
		{Start: utc(11, 0), End: utc(12, 0), Kind: scheduler.KindFree},
		{Start: utc(12, 0), End: utc(15, 0), Kind: scheduler.KindBlock},
		{Start: utc(15, 0), End: utc(16, 0), Kind: scheduler.KindFree},
	}
	if !slices.EqualFunc(segs, want, func(a, b scheduler.Segment) bool {
		return a.Start.Equal(b.Start) && a.End.Equal(b.End) && a.Kind == b.Kind
	}) {
		t.Errorf("Timeline() = %+v, want %+v", segs, want)
	}
	if status.Schedule.State != scheduler.Waiting {
		t.Errorf("status = %v, want waiting", status.Schedule.State)
	}

	// A pause covers everything from now until it ends.
	f.c.Pause(ctx, utc(15, 30))
	segs, status, _ = f.c.Timeline(utc(11, 0), utc(16, 0))
	if status.Schedule.State != scheduler.Paused || len(segs) != 3 || segs[1].Kind != scheduler.KindPaused ||
		!segs[1].Start.Equal(utc(12, 0)) || !segs[1].End.Equal(utc(15, 30)) {
		t.Errorf("paused Timeline() = %+v, status %v", segs, status.Schedule.State)
	}
}
