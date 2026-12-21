package app

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"glosspop/internal/quiz"
	"glosspop/internal/settings"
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
	answered  []string
	dismissed map[string]bool // card → timeout
	cfg       quiz.Config
}

func (q *fakeQuiz) Next(context.Context) (quiz.Card, error) {
	if q.noCard {
		return quiz.Card{}, quiz.ErrNoCard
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

func (q *fakeQuiz) SetConfig(cfg quiz.Config) { q.cfg = cfg }

type fakeView struct {
	shown   []quiz.Card
	display Display
	hidden  int
}

func (v *fakeView) ShowCard(c quiz.Card, d Display) { v.shown = append(v.shown, c); v.display = d }
func (v *fakeView) HideCard()                       { v.hidden++ }

type fixture struct {
	c     *Controller
	clock *fakeClock
	quiz  *fakeQuiz
	view  *fakeView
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
	}
	c, err := New(Options{Quiz: f.quiz, View: f.view, Clock: f.clock, Rand: rand.New(rand.NewPCG(1, 2)), Settings: s})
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
	if err := f.c.ShowNow(ctx); !errors.Is(err, ErrCardVisible) {
		t.Errorf("second ShowNow: err = %v, want ErrCardVisible", err)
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
