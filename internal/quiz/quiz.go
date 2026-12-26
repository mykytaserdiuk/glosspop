// Package quiz contains the learning logic of GlossPop: which concept is
// asked next, which wrong options are offered, how an answer is evaluated
// and how the failed list evolves. It performs no I/O itself; data access
// goes through the Repository interface, time through Clock.
package quiz

import (
	"context"
	"errors"
	"fmt"
	"time"

	"glosspop/internal/settings"
)

// TagPreposition marks a concept that asks a verb together with its fixed
// preposition ("warten auf (+Akk.)").
const TagPreposition = "praeposition"

// TagHard marks a concept whose translation is unclear without context
// (set by the deck author); such a concept gets hints (idea.md §4 "Hard words").
const TagHard = "schwer"

// TagUnclear marks a concept the user flagged as "Übersetzung unklar" on the
// card. It counts as hard until the user removes the mark.
const TagUnclear = "unklar"

// Mode is a card type.
type Mode string

const (
	// ModeTranslate asks a word in the target language; options are
	// translations in the source language.
	ModeTranslate Mode = "translate"
	// ModeImage asks a word in the target language; options are images.
	ModeImage Mode = "image"
)

// Pair is the active language pair (ISO 639-1 codes).
type Pair struct {
	Target string `json:"target"` // language being learned
	Source string `json:"source"` // language of the translations
}

// Concept is one meaning with its words in the two languages of a pair.
type Concept struct {
	ID          int64
	DeckID      int64
	POS         string   // part of speech, may be empty
	Category    string   // word category; falls back to POS when empty
	CEFRLevel   string   // A1…C2, may be empty
	Tags        []string // free tags, e.g. TagPreposition
	ImagePath   string   // relative to the image folder, may be empty
	TargetTerms []string // primary first; empty if missing in the target language
	SourceTerms []string // primary first; empty if missing in the source language
}

// Stats is the learning progress of a concept for one pair and mode.
type Stats struct {
	Shown        int
	Correct      int
	Wrong        int
	FirstShownAt time.Time // zero if never shown
	LastShownAt  time.Time // zero if never shown
}

// Candidate is a concept together with its progress.
type Candidate struct {
	Concept
	Stats Stats
}

// FailedEntry is a concept in the failed list.
type FailedEntry struct {
	ConceptID     int64
	DueSeq        int64 // due once the answered-card counter reaches this value
	CorrectStreak int
	AddedAt       time.Time
}

// Result is the outcome of a shown card.
type Result string

const (
	ResultCorrect   Result = "correct"
	ResultWrong     Result = "wrong"
	ResultDismissed Result = "dismissed" // closed with Esc
	ResultTimeout   Result = "timeout"   // closed because nobody reacted
)

// Answered reports whether the result counts as an answered card.
func (r Result) Answered() bool { return r == ResultCorrect || r == ResultWrong }

// FailedAction tells the repository what to do with the failed-list entry.
type FailedAction int

const (
	FailedKeep   FailedAction = iota // leave the entry (or its absence) untouched
	FailedUpsert                     // insert or replace the entry with Outcome.Failed
	FailedDelete                     // remove the entry
)

// Outcome is everything the repository has to persist after a card closes.
type Outcome struct {
	ConceptID       int64
	Pair            Pair
	Mode            Mode
	Result          Result
	ChosenConceptID int64 // 0 if no option was chosen
	ShownAt         time.Time
	ClosedAt        time.Time
	// NewAnsweredSeq is the new value of the answered-card counter. Only
	// used when Result.Answered().
	NewAnsweredSeq int64
	FailedAction   FailedAction
	Failed         FailedEntry // used with FailedUpsert
}

// Repository is the data access the quiz needs. It is implemented by
// internal/store.
type Repository interface {
	// Candidates returns every concept with its terms in the pair's two
	// languages and its stats for mode, ordered by concept ID. Concepts may
	// lack terms; the quiz decides what is usable.
	Candidates(ctx context.Context, pair Pair, mode Mode) ([]Candidate, error)
	// FailedEntries returns the failed list for pair and mode.
	FailedEntries(ctx context.Context, pair Pair, mode Mode) ([]FailedEntry, error)
	// AnsweredSeq returns the number of answered cards so far.
	AnsweredSeq(ctx context.Context) (int64, error)
	// NewIntroducedSince counts concepts first shown at or after since.
	NewIntroducedSince(ctx context.Context, pair Pair, mode Mode, since time.Time) (int, error)
	// RecentConceptIDs returns the concepts of the last closed cards for
	// pair, most recent first.
	RecentConceptIDs(ctx context.Context, pair Pair, limit int) ([]int64, error)
	// RecordOutcome persists an outcome atomically.
	RecordOutcome(ctx context.Context, o Outcome) error
	// HintData returns what hints show for the given concepts: the shortest
	// example sentence in the pair's target language, the primary word in
	// hintLang (none when hintLang is empty) and the gloss of the primary
	// word in the source language. Concepts without any are left out.
	HintData(ctx context.Context, ids []int64, pair Pair, hintLang string) (map[int64]HintData, error)
}

// HintData is what a card may show of a concept beyond its words in the pair.
type HintData struct {
	Context string // example sentence in the target language, "" if none
	Bridge  string // primary word in the hint language, "" if none
	Note    string // gloss of the primary source word, "" if none
}

// Clock returns the current time. It is injected so tests are deterministic.
type Clock interface {
	Now() time.Time
}

// SystemClock is the real clock.
type SystemClock struct{}

// Now returns time.Now().
func (SystemClock) Now() time.Time { return time.Now() }

// Config are the learning parameters of the quiz.
type Config struct {
	Pair               Pair
	Modes              settings.CardModes
	ImageSharePercent  int
	OptionsCount       int
	RetryAfter         int
	RetryStreakToClear int
	NewPerDay          int
	CategoryFilter     []string // nil/empty = all categories
	CEFRLevels         []string // nil/empty = all levels
	// PrepositionSharePercent is the chance (0–100) that a new or known card
	// is a verb with a preposition, while both kinds are available.
	PrepositionSharePercent int
	// RecentBuffer is how many of the last concepts are avoided when
	// picking the next one (failed cards that are due only avoid the very
	// last one).
	RecentBuffer int
	// Hints is settings.HintsOff, HintsHard or HintsAlways; HintLang is the
	// bridge language under the options ("" for none).
	Hints    string
	HintLang string
	// ExplainAnswers adds the explanation after the answer (Card.Explain)
	// while Hints is not off.
	ExplainAnswers bool
}

// DefaultRecentBuffer is the size of the recent-concept buffer. With 5 the
// few known words of a young deck came back after only six cards; 15 spreads
// them out, and the fallback in pickFrom still finds a card in small decks.
const DefaultRecentBuffer = 15

// ConfigFromSettings derives the quiz configuration from user settings.
func ConfigFromSettings(s settings.Settings) Config {
	return Config{
		Pair:                    Pair{Target: s.TargetLang, Source: s.SourceLang},
		Modes:                   s.Modes,
		ImageSharePercent:       s.ImageSharePercent,
		OptionsCount:            s.OptionsCount,
		RetryAfter:              s.RetryAfter,
		RetryStreakToClear:      s.RetryStreakToClear,
		NewPerDay:               s.NewPerDay,
		CategoryFilter:          s.CategoryFilter,
		CEFRLevels:              s.CEFRLevels,
		PrepositionSharePercent: s.PrepositionSharePercent,
		RecentBuffer:            DefaultRecentBuffer,
		Hints:                   s.Hints,
		HintLang:                s.HintLang,
		ExplainAnswers:          s.ExplainAnswers,
	}
}

// Card is what the UI shows. It deliberately does not reveal which option
// is correct.
type Card struct {
	ID       string   `json:"id"`
	Mode     Mode     `json:"mode"`
	Pair     Pair     `json:"pair"`
	Prompt   string   `json:"prompt"`
	Options  []Option `json:"options"`
	IsRepeat bool     `json:"isRepeat"` // the concept comes from the failed list
	// Context shows the asked word in a sentence of the target language
	// (a hint for a hard word); nil without one. It never gives the
	// answer away: it holds no word of the source language.
	Context *Context `json:"context,omitempty"`
	// Explain says that the answer will explain the words (all translations,
	// the meaning of a wrong choice), so the card keeps room for it.
	Explain bool `json:"explain,omitempty"`
}

// Context is a sentence split around the asked word, so the card can
// highlight it. Word is empty when the word was not found in the sentence.
type Context struct {
	Before string `json:"before"`
	Word   string `json:"word"`
	After  string `json:"after"`
}

// Option is one answer choice. ID is the concept ID of the option.
type Option struct {
	ID    int64  `json:"id"`
	Text  string `json:"text,omitempty"`
	Image string `json:"image,omitempty"`
	// Hint is the option's word in the bridge language. Either every option
	// of a card has one or none has, so that no option stands out.
	Hint string `json:"hint,omitempty"`
}

// AnswerResult is returned after the user picked an option.
type AnswerResult struct {
	Correct         bool   `json:"correct"`
	CorrectOptionID int64  `json:"correctOptionId"`
	CorrectText     string `json:"correctText,omitempty"`
	// The explanation (only when Card.Explain was set): every translation of
	// the asked word (primary first), its gloss, its word in the bridge
	// language and, after a wrong answer, what the chosen option means in
	// the target language.
	CorrectTerms  []string `json:"correctTerms,omitempty"`
	CorrectNote   string   `json:"correctNote,omitempty"`
	CorrectHint   string   `json:"correctHint,omitempty"`
	ChosenMeaning string   `json:"chosenMeaning,omitempty"`
}

var (
	// ErrNoCard means no card can be built right now (too few concepts for
	// the pair, or the daily limit for new words is reached and nothing
	// else is available).
	ErrNoCard = errors.New("quiz: no card available")
	// ErrTooFewConcepts is an ErrNoCard: the language pair together with the
	// level and category filters leaves too few concepts for a card.
	ErrTooFewConcepts = fmt.Errorf("%w: too few concepts for the pair and filters", ErrNoCard)
	// ErrDailyLimit is an ErrNoCard: concepts are available, but the ones
	// left are new and the daily limit for new words is reached.
	ErrDailyLimit = fmt.Errorf("%w: daily limit for new words reached", ErrNoCard)
	// ErrUnknownCard means the card is not the one currently open.
	ErrUnknownCard = errors.New("quiz: unknown or already closed card")
	// ErrUnknownOption means the option does not belong to the card.
	ErrUnknownOption = errors.New("quiz: option does not belong to the card")
)
