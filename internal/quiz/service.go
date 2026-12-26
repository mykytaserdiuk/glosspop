package quiz

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"glosspop/internal/settings"
)

// Service builds cards and evaluates answers. At most one card is open at
// a time; asking for a new card discards an unanswered one without
// recording it. Service is safe for concurrent use.
type Service struct {
	repo  Repository
	clock Clock

	mu      sync.Mutex
	rng     *rand.Rand
	cfg     Config
	nextID  int64
	current *openCard
}

type openCard struct {
	card        Card
	conceptID   int64
	correctText string
	shownAt     time.Time
	// explain is what the answer adds when card.Explain is set; meanings
	// maps each wrong option to its word in the target language.
	explain  AnswerResult
	meanings map[int64]string
}

// NewService creates a quiz service.
func NewService(repo Repository, clock Clock, rng *rand.Rand, cfg Config) *Service {
	return &Service{repo: repo, clock: clock, rng: rng, cfg: cfg}
}

// SetConfig replaces the learning parameters, e.g. after the user changed
// the language pair. An open card stays answerable.
func (s *Service) SetConfig(cfg Config) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg = cfg
}

// Next builds the next card. If nothing can be asked it returns an error
// that is an ErrNoCard: ErrDailyLimit or ErrTooFewConcepts where they apply.
func (s *Service) Next(ctx context.Context) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	open, err := s.buildAny(ctx)
	if err != nil {
		if errors.Is(err, ErrNoCard) {
			s.current = nil
		}
		return Card{}, err
	}
	s.nextID++
	open.card.ID = fmt.Sprintf("card-%d", s.nextID)
	s.current = &open
	return open.card, nil
}

// Check reports whether Next could build a card now, with the same errors,
// without opening one: an open card stays answerable.
func (s *Service) Check(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.buildAny(ctx)
	return err
}

// buildAny tries the modes in turn. Without a card it gives the reason that
// helps the user most: the daily limit before too few concepts.
func (s *Service) buildAny(ctx context.Context) (openCard, error) {
	now := s.clock.Now()
	reason := ErrNoCard
	for _, mode := range modeOrder(s.cfg, s.rng) {
		open, err := s.build(ctx, mode, now)
		switch {
		case err == nil:
			return open, nil
		case errors.Is(err, ErrDailyLimit):
			reason = ErrDailyLimit
		case errors.Is(err, ErrTooFewConcepts):
			if !errors.Is(reason, ErrDailyLimit) {
				reason = ErrTooFewConcepts
			}
		case errors.Is(err, ErrNoCard):
		default:
			return openCard{}, err
		}
	}
	return openCard{}, reason
}

func (s *Service) build(ctx context.Context, mode Mode, now time.Time) (openCard, error) {
	cfg := s.cfg
	all, err := s.repo.Candidates(ctx, cfg.Pair, mode)
	if err != nil {
		return openCard{}, fmt.Errorf("load candidates: %w", err)
	}
	cands := slices.DeleteFunc(all, func(c Candidate) bool {
		return !eligible(c.Concept, mode) ||
			(len(cfg.CategoryFilter) > 0 && !slices.Contains(cfg.CategoryFilter, c.Category)) ||
			levelAboveAny(c.CEFRLevel, cfg.CEFRLevels)
	})
	if len(cands) < 2 {
		return openCard{}, ErrTooFewConcepts
	}
	failed, err := s.repo.FailedEntries(ctx, cfg.Pair, mode)
	if err != nil {
		return openCard{}, fmt.Errorf("load failed list: %w", err)
	}
	seq, err := s.repo.AnsweredSeq(ctx)
	if err != nil {
		return openCard{}, fmt.Errorf("load answered counter: %w", err)
	}
	newToday, err := s.repo.NewIntroducedSince(ctx, cfg.Pair, mode, startOfDay(now))
	if err != nil {
		return openCard{}, fmt.Errorf("count new concepts: %w", err)
	}
	recent, err := s.repo.RecentConceptIDs(ctx, cfg.Pair, max(cfg.RecentBuffer, cfg.RetryAfter, 1))
	if err != nil {
		return openCard{}, fmt.Errorf("load recent concepts: %w", err)
	}

	sel, ok := selectNext(selectInput{
		Candidates:  cands,
		Failed:      failed,
		AnsweredSeq: seq,
		NewToday:    newToday,
		Recent:      recent,
		Cfg:         cfg,
		Now:         now,
	}, s.rng)
	if !ok {
		// With at least two candidates something is always left unless the
		// remaining concepts are new and the daily limit holds them back.
		if newToday >= cfg.NewPerDay {
			return openCard{}, ErrDailyLimit
		}
		return openCard{}, ErrNoCard
	}
	target := sel.Candidate
	distractors := pickDistractors(target, cands, mode, cfg.OptionsCount-1, s.rng)
	if len(distractors) == 0 {
		return openCard{}, ErrTooFewConcepts
	}

	opts := make([]Option, 0, len(distractors)+1)
	opts = append(opts, toOption(target.Concept, mode))
	for _, d := range distractors {
		opts = append(opts, toOption(d.Concept, mode))
	}
	s.rng.Shuffle(len(opts), func(i, j int) { opts[i], opts[j] = opts[j], opts[i] })

	correct := toOption(target.Concept, mode)
	open := openCard{
		card: Card{
			Mode:     mode,
			Pair:     cfg.Pair,
			Prompt:   target.TargetTerms[0],
			Options:  opts,
			IsRepeat: sel.IsRepeat,
		},
		conceptID:   target.ID,
		correctText: correct.Text,
		shownAt:     now,
	}
	if mode == ModeTranslate && cfg.Hints != "" && cfg.Hints != settings.HintsOff {
		inFailed := slices.ContainsFunc(failed, func(f FailedEntry) bool { return f.ConceptID == target.ID })
		hinted := HintsFor(target, inFailed, cfg.Hints)
		if hinted || cfg.ExplainAnswers {
			if err := s.addHints(ctx, &open, target, distractors, hinted); err != nil {
				return openCard{}, err
			}
		}
	}
	return open, nil
}

// addHints prepares the explanation after the answer (with ExplainAnswers)
// and, for a hard word (hinted), the context sentence and the bridge language
// under the options.
func (s *Service) addHints(ctx context.Context, open *openCard, target Candidate, distractors []Candidate, hinted bool) error {
	cfg := s.cfg
	ids := make([]int64, 0, len(open.card.Options))
	for _, o := range open.card.Options {
		ids = append(ids, o.ID)
	}
	lang := bridgeLang(cfg)
	data, err := s.repo.HintData(ctx, ids, cfg.Pair, lang)
	if err != nil {
		return fmt.Errorf("load hints: %w", err)
	}
	own := data[target.ID]
	if cfg.ExplainAnswers {
		open.card.Explain = true
		open.explain = AnswerResult{
			CorrectTerms: slices.Clone(target.SourceTerms),
			CorrectNote:  own.Note,
			CorrectHint:  own.Bridge,
		}
		open.meanings = make(map[int64]string, len(distractors))
		for _, d := range distractors {
			open.meanings[d.ID] = d.TargetTerms[0]
		}
	}
	if !hinted {
		return nil
	}
	if own.Context != "" {
		c := SplitContext(own.Context, target.TargetTerms[0])
		open.card.Context = &c
	}
	addBridge(open.card.Options, data)
	return nil
}

func levelAboveAny(level string, allowed []string) bool {
	if len(allowed) == 0 || level == "" {
		return false
	}
	return !slices.Contains(allowed, level)
}

func toOption(c Concept, mode Mode) Option {
	if mode == ModeImage {
		return Option{ID: c.ID, Image: c.ImagePath}
	}
	return Option{ID: c.ID, Text: c.SourceTerms[0]}
}

// Answer evaluates the chosen option of the open card and records it.
func (s *Service) Answer(ctx context.Context, cardID string, optionID int64) (AnswerResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	open, err := s.open(cardID)
	if err != nil {
		return AnswerResult{}, err
	}
	if !slices.ContainsFunc(open.card.Options, func(o Option) bool { return o.ID == optionID }) {
		return AnswerResult{}, ErrUnknownOption
	}

	now := s.clock.Now()
	correct := optionID == open.conceptID
	pair, mode := open.card.Pair, open.card.Mode

	seq, err := s.repo.AnsweredSeq(ctx)
	if err != nil {
		return AnswerResult{}, fmt.Errorf("load answered counter: %w", err)
	}
	failed, err := s.repo.FailedEntries(ctx, pair, mode)
	if err != nil {
		return AnswerResult{}, fmt.Errorf("load failed list: %w", err)
	}
	var cur *FailedEntry
	if i := slices.IndexFunc(failed, func(f FailedEntry) bool { return f.ConceptID == open.conceptID }); i >= 0 {
		cur = &failed[i]
	}

	newSeq := seq + 1
	action, entry := nextFailed(cur, open.conceptID, correct, newSeq, now, s.cfg)
	result := ResultWrong
	if correct {
		result = ResultCorrect
	}
	if err := s.repo.RecordOutcome(ctx, Outcome{
		ConceptID:       open.conceptID,
		Pair:            pair,
		Mode:            mode,
		Result:          result,
		ChosenConceptID: optionID,
		ShownAt:         open.shownAt,
		ClosedAt:        now,
		NewAnsweredSeq:  newSeq,
		FailedAction:    action,
		Failed:          entry,
	}); err != nil {
		// The card stays open so the answer can be retried.
		return AnswerResult{}, fmt.Errorf("record answer: %w", err)
	}

	s.current = nil
	res := AnswerResult{
		Correct:         correct,
		CorrectOptionID: open.conceptID,
		CorrectText:     open.correctText,
	}
	if open.card.Explain {
		res.CorrectTerms = open.explain.CorrectTerms
		res.CorrectNote = open.explain.CorrectNote
		res.CorrectHint = open.explain.CorrectHint
		if !correct {
			res.ChosenMeaning = open.meanings[optionID]
		}
	}
	return res, nil
}

// Dismiss closes the open card without an answer (Esc or timeout). It does
// not count as answered and does not change the failed list.
func (s *Service) Dismiss(ctx context.Context, cardID string, timeout bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	open, err := s.open(cardID)
	if err != nil {
		return err
	}
	result := ResultDismissed
	if timeout {
		result = ResultTimeout
	}
	if err := s.repo.RecordOutcome(ctx, Outcome{
		ConceptID:    open.conceptID,
		Pair:         open.card.Pair,
		Mode:         open.card.Mode,
		Result:       result,
		ShownAt:      open.shownAt,
		ClosedAt:     s.clock.Now(),
		FailedAction: FailedKeep,
	}); err != nil {
		return fmt.Errorf("record dismissal: %w", err)
	}
	s.current = nil
	return nil
}

// Drop forgets the open card without recording anything, e.g. because its
// concept was deleted and an outcome could not be stored any more.
func (s *Service) Drop(cardID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil && s.current.card.ID == cardID {
		s.current = nil
	}
}

func (s *Service) open(cardID string) (*openCard, error) {
	if s.current == nil || s.current.card.ID != cardID {
		return nil, ErrUnknownCard
	}
	return s.current, nil
}
