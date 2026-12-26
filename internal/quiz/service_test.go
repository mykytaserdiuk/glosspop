package quiz

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"testing"
	"time"

	"glosspop/internal/settings"
)

// fakeRepo is an in-memory Repository for one language pair.
type fakeRepo struct {
	concepts  []Concept
	progress  map[progressKey]Stats
	failed    map[progressKey]FailedEntry
	seq       int64
	log       []Outcome
	hints     map[int64]HintData // by concept; Bridge stands for every hint language
	hintLang  string             // hint language of the last HintData call
	hintCalls int                // number of HintData calls
}

type progressKey struct {
	conceptID int64
	mode      Mode
}

func newFakeRepo(concepts ...Concept) *fakeRepo {
	return &fakeRepo{
		concepts: concepts,
		progress: map[progressKey]Stats{},
		failed:   map[progressKey]FailedEntry{},
	}
}

func (r *fakeRepo) Candidates(_ context.Context, _ Pair, mode Mode) ([]Candidate, error) {
	out := make([]Candidate, 0, len(r.concepts))
	for _, c := range r.concepts {
		out = append(out, Candidate{Concept: c, Stats: r.progress[progressKey{c.ID, mode}]})
	}
	return out, nil
}

func (r *fakeRepo) FailedEntries(_ context.Context, _ Pair, mode Mode) ([]FailedEntry, error) {
	var out []FailedEntry
	for k, f := range r.failed {
		if k.mode == mode {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DueSeq < out[j].DueSeq })
	return out, nil
}

func (r *fakeRepo) AnsweredSeq(context.Context) (int64, error) { return r.seq, nil }

func (r *fakeRepo) NewIntroducedSince(_ context.Context, _ Pair, mode Mode, since time.Time) (int, error) {
	n := 0
	for k, s := range r.progress {
		if k.mode == mode && !s.FirstShownAt.Before(since) {
			n++
		}
	}
	return n, nil
}

func (r *fakeRepo) RecentConceptIDs(_ context.Context, _ Pair, limit int) ([]int64, error) {
	var out []int64
	for i := len(r.log) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, r.log[i].ConceptID)
	}
	return out, nil
}

func (r *fakeRepo) RecordOutcome(_ context.Context, o Outcome) error {
	k := progressKey{o.ConceptID, o.Mode}
	s := r.progress[k]
	s.Shown++
	if s.FirstShownAt.IsZero() {
		s.FirstShownAt = o.ShownAt
	}
	s.LastShownAt = o.ShownAt
	switch o.Result {
	case ResultCorrect:
		s.Correct++
	case ResultWrong:
		s.Wrong++
	}
	r.progress[k] = s
	if o.Result.Answered() {
		r.seq = o.NewAnsweredSeq
	}
	switch o.FailedAction {
	case FailedUpsert:
		r.failed[k] = o.Failed
	case FailedDelete:
		delete(r.failed, k)
	}
	r.log = append(r.log, o)
	return nil
}

func (r *fakeRepo) HintData(_ context.Context, ids []int64, _ Pair, hintLang string) (map[int64]HintData, error) {
	r.hintLang = hintLang
	r.hintCalls++
	out := map[int64]HintData{}
	for _, id := range ids {
		if h, ok := r.hints[id]; ok {
			if hintLang == "" {
				h.Bridge = ""
			}
			out[id] = h
		}
	}
	return out, nil
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time { return c.t }

var animals = []Concept{
	{ID: 1, DeckID: 1, POS: "noun", TargetTerms: []string{"der Hund"}, SourceTerms: []string{"собака", "пес"}},
	{ID: 2, DeckID: 1, POS: "noun", TargetTerms: []string{"die Katze"}, SourceTerms: []string{"кішка"}},
	{ID: 3, DeckID: 1, POS: "noun", TargetTerms: []string{"das Pferd"}, SourceTerms: []string{"кінь"}},
	{ID: 4, DeckID: 1, POS: "noun", TargetTerms: []string{"der Vogel"}, SourceTerms: []string{"птах"}},
	{ID: 5, DeckID: 1, POS: "noun", TargetTerms: []string{"der Fisch"}, SourceTerms: []string{"риба"}},
	{ID: 6, DeckID: 1, POS: "noun", TargetTerms: []string{"die Kuh"}, SourceTerms: []string{"корова"}},
	{ID: 7, DeckID: 1, POS: "noun", TargetTerms: []string{"die Maus"}, SourceTerms: []string{"миша"}},
	{ID: 8, DeckID: 1, POS: "noun", TargetTerms: []string{"die Biene"}, SourceTerms: []string{"бджола"}},
}

func conceptIDByPrompt(t *testing.T, prompt string) int64 {
	t.Helper()
	for _, c := range animals {
		if c.TargetTerms[0] == prompt {
			return c.ID
		}
	}
	t.Fatalf("unknown prompt %q", prompt)
	return 0
}

func wrongOption(t *testing.T, card Card) int64 {
	t.Helper()
	right := conceptIDByPrompt(t, card.Prompt)
	for _, o := range card.Options {
		if o.ID != right {
			return o.ID
		}
	}
	t.Fatalf("card %v has no wrong option", card)
	return 0
}

func newTestService(t *testing.T, cfg Config, concepts ...Concept) (*Service, *fakeRepo, *fakeClock) {
	t.Helper()
	repo := newFakeRepo(concepts...)
	clock := &fakeClock{t: testNow}
	return NewService(repo, clock, newRNG(42), cfg), repo, clock
}

func serviceCfg() Config {
	cfg := testCfg()
	cfg.NewPerDay = 100
	cfg.RecentBuffer = DefaultRecentBuffer
	return cfg
}

func TestServiceCardShape(t *testing.T) {
	svc, _, _ := newTestService(t, serviceCfg(), animals...)
	card, err := svc.Next(context.Background())
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if len(card.Options) != 4 {
		t.Fatalf("card has %d options, want 4", len(card.Options))
	}
	right := conceptIDByPrompt(t, card.Prompt)
	ids := map[int64]bool{}
	texts := map[string]bool{}
	for _, o := range card.Options {
		ids[o.ID] = true
		texts[o.Text] = true
	}
	if len(ids) != 4 || len(texts) != 4 || !ids[right] {
		t.Fatalf("options %v: want 4 distinct options including concept %d", card.Options, right)
	}
	if card.Mode != ModeTranslate || card.IsRepeat || card.Pair != (Pair{Target: "de", Source: "uk"}) {
		t.Fatalf("unexpected card metadata: %+v", card)
	}
}

func TestServiceWrongAnswerReturnsAfterX(t *testing.T) {
	ctx := context.Background()
	cfg := serviceCfg()
	cfg.RetryAfter = 3
	svc, repo, clock := newTestService(t, cfg, animals...)

	card, err := svc.Next(ctx)
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	failedID := conceptIDByPrompt(t, card.Prompt)
	res, err := svc.Answer(ctx, card.ID, wrongOption(t, card))
	if err != nil {
		t.Fatalf("Answer() error = %v", err)
	}
	if res.Correct || res.CorrectOptionID != failedID || res.CorrectText == "" {
		t.Fatalf("Answer(wrong) = %+v, want incorrect with the right answer %d", res, failedID)
	}

	// The next X answered cards must not repeat the failed concept.
	for i := range cfg.RetryAfter {
		clock.t = clock.t.Add(time.Minute)
		c, err := svc.Next(ctx)
		if err != nil {
			t.Fatalf("Next() #%d error = %v", i, err)
		}
		id := conceptIDByPrompt(t, c.Prompt)
		if id == failedID {
			t.Fatalf("failed concept came back after %d cards, want %d", i, cfg.RetryAfter)
		}
		if _, err := svc.Answer(ctx, c.ID, id); err != nil {
			t.Fatalf("Answer() error = %v", err)
		}
	}

	c, err := svc.Next(ctx)
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if got := conceptIDByPrompt(t, c.Prompt); got != failedID || !c.IsRepeat {
		t.Fatalf("after %d cards got concept %d (repeat %v), want %d as repeat", cfg.RetryAfter, got, c.IsRepeat, failedID)
	}
	if res, err := svc.Answer(ctx, c.ID, failedID); err != nil || !res.Correct {
		t.Fatalf("Answer(correct) = %+v, %v", res, err)
	}
	if len(repo.failed) != 0 {
		t.Fatalf("failed list = %v, want empty after a correct repeat", repo.failed)
	}
}

func TestServiceDismissDoesNotCount(t *testing.T) {
	ctx := context.Background()
	cfg := serviceCfg()
	cfg.RetryAfter = 2
	svc, repo, _ := newTestService(t, cfg, animals...)

	card, _ := svc.Next(ctx)
	failedID := conceptIDByPrompt(t, card.Prompt)
	if _, err := svc.Answer(ctx, card.ID, wrongOption(t, card)); err != nil {
		t.Fatalf("Answer() error = %v", err)
	}

	for i := range 5 {
		c, err := svc.Next(ctx)
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}
		if conceptIDByPrompt(t, c.Prompt) == failedID {
			t.Fatalf("dismissal #%d: failed concept shown although no card was answered", i)
		}
		if err := svc.Dismiss(ctx, c.ID, i%2 == 0); err != nil {
			t.Fatalf("Dismiss() error = %v", err)
		}
	}
	if repo.seq != 1 {
		t.Fatalf("answered counter = %d, want 1 (dismissals do not count)", repo.seq)
	}
	results := map[Result]int{}
	for _, o := range repo.log {
		results[o.Result]++
	}
	if results[ResultDismissed] != 2 || results[ResultTimeout] != 3 {
		t.Fatalf("logged results = %v, want 2 dismissed and 3 timeout", results)
	}
}

func TestServiceAnswerErrors(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newTestService(t, serviceCfg(), animals...)

	if _, err := svc.Answer(ctx, "card-0", 1); !errors.Is(err, ErrUnknownCard) {
		t.Fatalf("Answer() without card = %v, want ErrUnknownCard", err)
	}
	card, _ := svc.Next(ctx)
	if _, err := svc.Answer(ctx, card.ID, 999); !errors.Is(err, ErrUnknownOption) {
		t.Fatalf("Answer(foreign option) = %v, want ErrUnknownOption", err)
	}
	if _, err := svc.Answer(ctx, card.ID, card.Options[0].ID); err != nil {
		t.Fatalf("Answer() error = %v", err)
	}
	if _, err := svc.Answer(ctx, card.ID, card.Options[0].ID); !errors.Is(err, ErrUnknownCard) {
		t.Fatalf("second Answer() = %v, want ErrUnknownCard", err)
	}
	if err := svc.Dismiss(ctx, card.ID, false); !errors.Is(err, ErrUnknownCard) {
		t.Fatalf("Dismiss() after answer = %v, want ErrUnknownCard", err)
	}

	// A new card replaces an unanswered one.
	first, _ := svc.Next(ctx)
	second, _ := svc.Next(ctx)
	if _, err := svc.Answer(ctx, first.ID, first.Options[0].ID); !errors.Is(err, ErrUnknownCard) {
		t.Fatalf("Answer(replaced card) = %v, want ErrUnknownCard", err)
	}
	if _, err := svc.Answer(ctx, second.ID, second.Options[0].ID); err != nil {
		t.Fatalf("Answer(current card) error = %v", err)
	}
}

// TestServiceRecentBuffer checks that a concept answered correctly does not
// come back within the next DefaultRecentBuffer cards when the deck is large
// enough to avoid it.
func TestServiceRecentBuffer(t *testing.T) {
	if DefaultRecentBuffer < 15 {
		t.Fatalf("DefaultRecentBuffer = %d, want at least 15", DefaultRecentBuffer)
	}
	if got := ConfigFromSettings(settings.Default()).RecentBuffer; got != DefaultRecentBuffer {
		t.Fatalf("ConfigFromSettings().RecentBuffer = %d, want %d", got, DefaultRecentBuffer)
	}

	ctx := context.Background()
	concepts := make([]Concept, 25)
	byPrompt := make(map[string]int64, len(concepts))
	for i := range concepts {
		id := int64(i + 1)
		concepts[i] = Concept{
			ID: id, DeckID: 1, POS: "noun",
			TargetTerms: []string{fmt.Sprintf("Wort %d", id)},
			SourceTerms: []string{fmt.Sprintf("слово %d", id)},
		}
		byPrompt[concepts[i].TargetTerms[0]] = id
	}
	svc, _, clock := newTestService(t, serviceCfg(), concepts...)

	lastSeen := make(map[int64]int)
	for n := range 100 {
		clock.t = clock.t.Add(time.Minute)
		card, err := svc.Next(ctx)
		if err != nil {
			t.Fatalf("Next() #%d error = %v", n, err)
		}
		id := byPrompt[card.Prompt]
		if prev, ok := lastSeen[id]; ok && n-prev <= DefaultRecentBuffer {
			t.Fatalf("concept %d came back after %d cards, want more than %d", id, n-prev, DefaultRecentBuffer)
		}
		lastSeen[id] = n
		if _, err := svc.Answer(ctx, card.ID, id); err != nil {
			t.Fatalf("Answer() #%d error = %v", n, err)
		}
	}
}

func TestServiceNoCard(t *testing.T) {
	ctx := context.Background()
	for _, concepts := range [][]Concept{nil, animals[:1]} {
		svc, _, _ := newTestService(t, serviceCfg(), concepts...)
		if _, err := svc.Next(ctx); !errors.Is(err, ErrNoCard) {
			t.Errorf("Next() with %d concepts = %v, want ErrNoCard", len(concepts), err)
		}
	}
}

func TestServiceNoCardReason(t *testing.T) {
	verbs := []Concept{
		{ID: 11, Category: "verb", TargetTerms: []string{"laufen"}, SourceTerms: []string{"бігти"}},
		{ID: 12, Category: "verb", TargetTerms: []string{"warten"}, SourceTerms: []string{"чекати"}},
		{ID: 13, Category: "verb", TargetTerms: []string{"lesen"}, SourceTerms: []string{"читати"}},
	}
	nouns := []Concept{
		{ID: 1, Category: "noun", TargetTerms: []string{"der Hund"}, SourceTerms: []string{"собака"}},
		{ID: 2, Category: "noun", TargetTerms: []string{"die Katze"}, SourceTerms: []string{"кішка"}},
	}
	tests := []struct {
		name     string
		concepts []Concept
		cfg      func(*Config)
		shown    []int64 // concepts first shown today
		want     error
	}{
		{name: "no concepts", want: ErrTooFewConcepts},
		{name: "one concept", concepts: nouns[:1], want: ErrTooFewConcepts},
		{name: "filter leaves one", concepts: append(slices.Clone(nouns), verbs[0]),
			cfg: func(c *Config) { c.CategoryFilter = []string{"verb"} }, want: ErrTooFewConcepts},
		{name: "no new words allowed", concepts: verbs,
			cfg: func(c *Config) { c.NewPerDay = 0 }, want: ErrDailyLimit},
		// The filter leaves only new verbs, and the nouns used up the limit.
		{name: "limit used by other words", concepts: append(slices.Clone(nouns), verbs...),
			cfg:   func(c *Config) { c.NewPerDay = 2; c.CategoryFilter = []string{"verb"} },
			shown: []int64{1, 2}, want: ErrDailyLimit},
		{name: "image mode without images", concepts: verbs,
			cfg: func(c *Config) { c.Modes = settings.ModesImage }, want: ErrTooFewConcepts},
		// Mixed: the daily limit explains more than the missing images.
		{name: "mix prefers daily limit", concepts: verbs,
			cfg: func(c *Config) { c.Modes = settings.ModesMix; c.NewPerDay = 0 }, want: ErrDailyLimit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			cfg := serviceCfg()
			if tt.cfg != nil {
				tt.cfg(&cfg)
			}
			svc, repo, _ := newTestService(t, cfg, tt.concepts...)
			for _, id := range tt.shown {
				repo.progress[progressKey{id, ModeTranslate}] = Stats{Shown: 1, FirstShownAt: testNow, LastShownAt: testNow}
			}
			if err := svc.Check(ctx); !errors.Is(err, tt.want) {
				t.Errorf("Check() = %v, want %v", err, tt.want)
			}
			_, err := svc.Next(ctx)
			if !errors.Is(err, tt.want) || !errors.Is(err, ErrNoCard) {
				t.Errorf("Next() = %v, want %v (an ErrNoCard)", err, tt.want)
			}
		})
	}
}

func TestServiceCheckKeepsOpenCard(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newTestService(t, serviceCfg(), animals...)
	card, err := svc.Next(ctx)
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if err := svc.Check(ctx); err != nil {
		t.Fatalf("Check() = %v, want nil", err)
	}
	if _, err := svc.Answer(ctx, card.ID, card.Options[0].ID); err != nil {
		t.Fatalf("Answer() after Check() error = %v", err)
	}
	next, err := svc.Next(ctx)
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if next.ID == card.ID {
		t.Fatalf("next card ID %q repeats the previous one", next.ID)
	}
}

func TestServiceMixFallsBackToTranslate(t *testing.T) {
	cfg := serviceCfg()
	cfg.Modes = settings.ModesMix
	cfg.ImageSharePercent = 100
	svc, _, _ := newTestService(t, cfg, animals...) // no images
	card, err := svc.Next(context.Background())
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if card.Mode != ModeTranslate {
		t.Fatalf("card mode = %s, want translate fallback without images", card.Mode)
	}
}

// The daily limit holds while a known word was not shown recently; once all
// known words are in the recent buffer, a new word beats a repetition.
func TestServiceNewPerDay(t *testing.T) {
	tests := []struct {
		name      string
		buffer    int
		wantWords func(n int) bool
		want      string
	}{
		{name: "known words outside the buffer", buffer: 1, wantWords: func(n int) bool { return n == 2 }, want: "exactly 2 (new_per_day)"},
		{name: "known words all recent", buffer: DefaultRecentBuffer, wantWords: func(n int) bool { return n > 2 }, want: "more than 2 (beyond the limit)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			cfg := serviceCfg()
			cfg.NewPerDay = 2
			cfg.RecentBuffer = tt.buffer
			svc, _, clock := newTestService(t, cfg, animals...)

			seen := map[int64]bool{}
			for range 6 {
				clock.t = clock.t.Add(time.Minute)
				c, err := svc.Next(ctx)
				if err != nil {
					t.Fatalf("Next() error = %v", err)
				}
				id := conceptIDByPrompt(t, c.Prompt)
				seen[id] = true
				if _, err := svc.Answer(ctx, c.ID, id); err != nil {
					t.Fatalf("Answer() error = %v", err)
				}
			}
			if !tt.wantWords(len(seen)) {
				t.Fatalf("saw concepts %v on one day, want %s", slices.Sorted(maps.Keys(seen)), tt.want)
			}
		})
	}
}

func TestServiceCategoryFilter(t *testing.T) {
	ctx := context.Background()
	concepts := []Concept{
		{ID: 1, Category: "noun", TargetTerms: []string{"der Hund"}, SourceTerms: []string{"собака"}},
		{ID: 2, Category: "noun", TargetTerms: []string{"die Katze"}, SourceTerms: []string{"кішка"}},
		{ID: 3, Category: "verb", TargetTerms: []string{"laufen"}, SourceTerms: []string{"бігти"}},
	}
	cfg := serviceCfg()
	cfg.CategoryFilter = []string{"verb"}
	svc, _, _ := newTestService(t, cfg, concepts...)
	if _, err := svc.Next(ctx); !errors.Is(err, ErrNoCard) {
		t.Fatalf("Next() with one concept in category = %v, want ErrNoCard", err)
	}

	cfg.CategoryFilter = []string{"noun"}
	svc.SetConfig(cfg)
	for range 4 {
		card, err := svc.Next(ctx)
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}
		if card.Prompt != "der Hund" && card.Prompt != "die Katze" {
			t.Fatalf("prompt %q is not in the selected category", card.Prompt)
		}
		for _, o := range card.Options {
			if o.Text != "собака" && o.Text != "кішка" {
				t.Fatalf("option %q is outside the selected category", o.Text)
			}
		}
		if err := svc.Dismiss(ctx, card.ID, false); err != nil {
			t.Fatalf("Dismiss() error = %v", err)
		}
	}
}

func TestServiceCEFRLevel(t *testing.T) {
	ctx := context.Background()
	concepts := []Concept{
		{ID: 1, CEFRLevel: "A1", TargetTerms: []string{"der Hund"}, SourceTerms: []string{"собака"}},
		{ID: 2, CEFRLevel: "A1", TargetTerms: []string{"die Katze"}, SourceTerms: []string{"кішка"}},
		{ID: 3, CEFRLevel: "A2", TargetTerms: []string{"das Pferd"}, SourceTerms: []string{"кінь"}},
		{ID: 4, CEFRLevel: "B1", TargetTerms: []string{"der Vogel"}, SourceTerms: []string{"птах"}},
		{ID: 5, CEFRLevel: "C1", TargetTerms: []string{"der Fisch"}, SourceTerms: []string{"риба"}},
		{ID: 6, CEFRLevel: "", TargetTerms: []string{"die Kuh"}, SourceTerms: []string{"корова"}},
	}
	cfg := serviceCfg()
	cfg.CEFRLevels = []string{"A1", "A2"}
	svc, _, _ := newTestService(t, cfg, concepts...)
	for range 6 {
		card, err := svc.Next(ctx)
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}
		if card.Prompt == "der Vogel" || card.Prompt == "der Fisch" {
			t.Fatalf("prompt %q is above the selected CEFR level", card.Prompt)
		}
		for _, o := range card.Options {
			if o.Text == "птах" || o.Text == "риба" {
				t.Fatalf("option %q is above the selected CEFR level", o.Text)
			}
		}
		if err := svc.Dismiss(ctx, card.ID, false); err != nil {
			t.Fatalf("Dismiss() error = %v", err)
		}
	}
}
