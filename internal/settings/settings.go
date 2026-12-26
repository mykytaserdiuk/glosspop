// Package settings defines the user-configurable options of GlossPop
// together with their defaults and validation rules. It has no I/O;
// persistence lives in internal/store.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// CardModes selects which card types are shown.
type CardModes string

const (
	ModesTranslate CardModes = "translate"
	ModesImage     CardModes = "image"
	ModesMix       CardModes = "mix"
)

// Card positions on screen.
const (
	PositionTopRight    = "top-right"
	PositionTopLeft     = "top-left"
	PositionBottomRight = "bottom-right"
	PositionBottomLeft  = "bottom-left"
	PositionCenter      = "center"
)

// Card sizes.
const (
	SizeSmall  = "small"
	SizeMedium = "medium"
	SizeLarge  = "large"
)

// Hints for hard words (idea.md §4 "Hard words").
const (
	HintsOff    = "off"    // no hints, no explanation after the answer
	HintsHard   = "hard"   // hints only for hard words; explanation after every answer (ExplainAnswers)
	HintsAlways = "always" // hints on every card
)

// Themes.
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// Settings holds every user-configurable option. The JSON names are the keys
// stored in the settings table: renaming a tag is a breaking change and needs
// a migration.
type Settings struct {
	// Language pair (ISO 639-1).
	TargetLang string `json:"target_lang"`
	SourceLang string `json:"source_lang"`

	// Schedule.
	IntervalMinMinutes int    `json:"interval_min_minutes"`
	IntervalMaxMinutes int    `json:"interval_max_minutes"`
	QuietFrom          string `json:"quiet_from"` // "HH:MM"; empty together with QuietTo = no quiet hours
	QuietTo            string `json:"quiet_to"`
	ActiveWeekdays     []int  `json:"active_weekdays"` // time.Weekday values, 0 = Sunday
	CardTimeoutSeconds int    `json:"card_timeout_seconds"`

	// Learning.
	Modes              CardModes `json:"modes"`
	ImageSharePercent  int       `json:"image_share_percent"` // only used with ModesMix
	OptionsCount       int       `json:"options_count"`
	RetryAfter         int       `json:"retry_after"`           // X: answered cards until a failed card returns
	RetryStreakToClear int       `json:"retry_streak_to_clear"` // correct answers in a row to leave the failed list
	NewPerDay          int       `json:"new_per_day"`
	CategoryFilter     []string  `json:"category_filter"` // nil/empty = all categories
	CEFRLevels         []string  `json:"cefr_levels"`     // nil/empty = all levels
	// PrepositionSharePercent is the share of cards that ask a verb with a
	// preposition (tag "praeposition") while both kinds of words can be
	// asked; due failed cards come first regardless.
	PrepositionSharePercent int `json:"preposition_share_percent"`
	// Hints selects when a card shows a context sentence and a bridge
	// language under the options: off, hard (hard words only) or always.
	Hints string `json:"hints"`
	// HintLang is the bridge language shown under every option (ISO 639-1),
	// empty for none. It is skipped while it is one of the pair's languages.
	HintLang string `json:"hint_lang"`
	// ExplainAnswers adds the explanation after the answer while hints are
	// on: the right option's other translations, what a wrong choice means
	// and the block "Bedeutung" on the back of the card. On by default.
	ExplainAnswers bool `json:"explain_answers"`

	// Card appearance.
	CardPosition    string `json:"card_position"`
	CardSize        string `json:"card_size"`
	Theme           string `json:"theme"`
	WrongFeedbackMs int    `json:"wrong_feedback_ms"`
	// CardSound plays a short system sound when a card appears.
	CardSound bool `json:"card_sound"`

	// System.
	Autostart bool `json:"autostart"`
	// HideOnBlur hides the settings window when the user switches to another
	// app. On by default.
	HideOnBlur bool `json:"hide_on_blur"`
	// UpdateCheck lets the app ask the release feed for a newer version at
	// start and once a day. Off by default: the app works fully offline.
	UpdateCheck bool `json:"update_check"`
	// VerbLookup lets the settings window look up a verb's prepositions and
	// translations on www.verben.de when adding words. Off by default: the
	// app works fully offline.
	VerbLookup bool `json:"verb_lookup"`
	// CardStealFocus makes the card window take keyboard focus when it
	// appears. Off by default so the user can keep typing. Only visible
	// in the settings window when DevMode is on.
	CardStealFocus bool `json:"card_steal_focus"`
	// DevMode adds developer items to the menu bar menu, e.g. "show a card
	// now". Without it cards only appear on the schedule.
	DevMode bool `json:"dev_mode"`
	// LogLevel controls the file log verbosity: debug, info, warn, error.
	LogLevel string `json:"log_level"`
}

// Default returns the settings used on first start.
func Default() Settings {
	return Settings{
		TargetLang: "de",
		SourceLang: "uk",

		IntervalMinMinutes: 10,
		IntervalMaxMinutes: 20,
		QuietFrom:          "22:00",
		QuietTo:            "08:00",
		ActiveWeekdays:     []int{0, 1, 2, 3, 4, 5, 6},
		CardTimeoutSeconds: 30,

		Modes:              ModesTranslate,
		ImageSharePercent:  30,
		OptionsCount:       4,
		RetryAfter:         5,
		RetryStreakToClear: 1,
		NewPerDay:          10,
		CategoryFilter:     nil,
		CEFRLevels:         nil,

		PrepositionSharePercent: 30,
		// TODO(open-question #10): default "hard" and bridge language English until decided.
		Hints:    HintsHard,
		HintLang: "en",

		ExplainAnswers: true,

		CardPosition:    PositionTopRight,
		CardSize:        SizeMedium,
		Theme:           ThemeSystem,
		WrongFeedbackMs: 2000,
		CardSound:       false,

		Autostart:   false,
		HideOnBlur:  true,
		UpdateCheck: false,
		VerbLookup:  false,
		DevMode:     false,
		LogLevel:    "info",
	}
}

var langCode = regexp.MustCompile(`^[a-z]{2}$`)

// ValidLangCode reports whether code looks like a lower-case ISO 639-1 code.
func ValidLangCode(code string) bool { return langCode.MatchString(code) }

// CEFRLevels are the CEFR language levels from easiest to hardest.
var CEFRLevels = []string{"A1", "A2", "B1", "B2", "C1", "C2"}

// ValidCEFRLevel reports whether level is one of A1…C2.
func ValidCEFRLevel(level string) bool { return slices.Contains(CEFRLevels, level) }

// posAliases maps long part-of-speech names to the short ones the app uses
// (the settings window offers noun, verb, adj, adv, phrase).
var posAliases = map[string]string{"adjective": "adj", "adverb": "adv"}

// CanonicalPOS returns the part of speech in the app's short, lower-case
// form, so "Adjective" and "adj" end up as one category.
func CanonicalPOS(pos string) string {
	pos = strings.ToLower(strings.TrimSpace(pos))
	if short, ok := posAliases[pos]; ok {
		return short
	}
	return pos
}

// canonicalCategories rewrites long part-of-speech names in a category
// filter (saved before the starter decks used "adj") and drops duplicates.
func canonicalCategories(cats []string) []string {
	if cats == nil {
		return nil
	}
	out := make([]string, 0, len(cats))
	for _, c := range cats {
		if short, ok := posAliases[c]; ok {
			c = short
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// Validate checks every field and returns all problems at once.
func (s Settings) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if !ValidLangCode(s.TargetLang) {
		add("target_lang %q is not an ISO 639-1 code", s.TargetLang)
	}
	if !ValidLangCode(s.SourceLang) {
		add("source_lang %q is not an ISO 639-1 code", s.SourceLang)
	}
	if s.TargetLang == s.SourceLang {
		add("target_lang and source_lang must differ (both %q)", s.TargetLang)
	}

	if s.IntervalMinMinutes < 1 || s.IntervalMinMinutes > 24*60 {
		add("interval_min_minutes must be between 1 and 1440, got %d", s.IntervalMinMinutes)
	}
	if s.IntervalMaxMinutes < s.IntervalMinMinutes || s.IntervalMaxMinutes > 24*60 {
		add("interval_max_minutes must be between interval_min_minutes and 1440, got %d", s.IntervalMaxMinutes)
	}
	if (s.QuietFrom == "") != (s.QuietTo == "") {
		add("quiet_from and quiet_to must both be set or both be empty")
	} else if s.QuietFrom != "" {
		if _, err := ParseClock(s.QuietFrom); err != nil {
			add("quiet_from: %w", err)
		}
		if _, err := ParseClock(s.QuietTo); err != nil {
			add("quiet_to: %w", err)
		}
	}
	if len(s.ActiveWeekdays) == 0 {
		add("active_weekdays must contain at least one day")
	}
	seen := map[int]bool{}
	for _, d := range s.ActiveWeekdays {
		if d < 0 || d > 6 {
			add("active_weekdays: %d is not a weekday (0 = Sunday … 6 = Saturday)", d)
		}
		if seen[d] {
			add("active_weekdays: %d appears twice", d)
		}
		seen[d] = true
	}
	if s.CardTimeoutSeconds < 5 || s.CardTimeoutSeconds > 600 {
		add("card_timeout_seconds must be between 5 and 600, got %d", s.CardTimeoutSeconds)
	}

	if !slices.Contains([]CardModes{ModesTranslate, ModesImage, ModesMix}, s.Modes) {
		add("modes must be translate, image or mix, got %q", s.Modes)
	}
	if s.ImageSharePercent < 0 || s.ImageSharePercent > 100 {
		add("image_share_percent must be between 0 and 100, got %d", s.ImageSharePercent)
	}
	if s.PrepositionSharePercent < 0 || s.PrepositionSharePercent > 100 {
		add("preposition_share_percent must be between 0 and 100, got %d", s.PrepositionSharePercent)
	}
	if s.OptionsCount < 2 || s.OptionsCount > 6 {
		add("options_count must be between 2 and 6, got %d", s.OptionsCount)
	}
	if s.RetryAfter < 1 || s.RetryAfter > 100 {
		add("retry_after must be between 1 and 100, got %d", s.RetryAfter)
	}
	if s.RetryStreakToClear < 1 || s.RetryStreakToClear > 10 {
		add("retry_streak_to_clear must be between 1 and 10, got %d", s.RetryStreakToClear)
	}
	if s.NewPerDay < 0 || s.NewPerDay > 1000 {
		add("new_per_day must be between 0 and 1000, got %d", s.NewPerDay)
	}
	if !slices.Contains([]string{HintsOff, HintsHard, HintsAlways}, s.Hints) {
		add("hints must be off, hard or always, got %q", s.Hints)
	}
	if s.HintLang != "" && !ValidLangCode(s.HintLang) {
		add("hint_lang %q is not an ISO 639-1 code (empty for none)", s.HintLang)
	}
	for _, l := range s.CEFRLevels {
		if !ValidCEFRLevel(l) {
			add("cefr_levels: %q is not one of %s", l, strings.Join(CEFRLevels, ", "))
		}
	}

	positions := []string{PositionTopRight, PositionTopLeft, PositionBottomRight, PositionBottomLeft, PositionCenter}
	if !slices.Contains(positions, s.CardPosition) {
		add("card_position must be one of %s, got %q", strings.Join(positions, ", "), s.CardPosition)
	}
	if !slices.Contains([]string{SizeSmall, SizeMedium, SizeLarge}, s.CardSize) {
		add("card_size must be small, medium or large, got %q", s.CardSize)
	}
	if !slices.Contains([]string{ThemeSystem, ThemeLight, ThemeDark}, s.Theme) {
		add("theme must be system, light or dark, got %q", s.Theme)
	}
	if s.WrongFeedbackMs < 0 || s.WrongFeedbackMs > 10000 {
		add("wrong_feedback_ms must be between 0 and 10000, got %d", s.WrongFeedbackMs)
	}

	validLevels := []string{"debug", "info", "warn", "error"}
	if !slices.Contains(validLevels, s.LogLevel) {
		add("log_level must be one of %s, got %q", strings.Join(validLevels, ", "), s.LogLevel)
	}

	return errors.Join(errs...)
}

var clockPattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)

// ParseClock parses "HH:MM" (24h) and returns minutes since midnight.
func ParseClock(v string) (int, error) {
	m := clockPattern.FindStringSubmatch(v)
	if m == nil {
		return 0, fmt.Errorf("%q is not a valid time of day (HH:MM)", v)
	}
	h := int(m[1][0]-'0')*10 + int(m[1][1]-'0')
	mi := int(m[2][0]-'0')*10 + int(m[2][1]-'0')
	return h*60 + mi, nil
}

// ToMap returns the settings as key → JSON value, the shape stored in the
// settings table.
func (s Settings) ToMap() (map[string]json.RawMessage, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("encode settings: %w", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("split settings: %w", err)
	}
	return m, nil
}

// FromMap overlays the given key → JSON values onto base. Unknown keys are
// ignored so that older databases keep working after a setting is removed.
// base is never modified.
func FromMap(base Settings, m map[string]json.RawMessage) (Settings, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return base, fmt.Errorf("encode settings map: %w", err)
	}
	out := base.clone()
	if err := json.Unmarshal(raw, &out); err != nil {
		return base, fmt.Errorf("decode settings: %w", err)
	}
	out.CategoryFilter = canonicalCategories(out.CategoryFilter)
	return out, nil
}

// Keys returns all setting keys in alphabetical order.
func Keys() []string {
	m, err := Default().ToMap()
	if err != nil {
		panic(err) // Default() always encodes; a failure is a programming error.
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Set changes one setting by key. value is parsed as JSON when possible
// (numbers, booleans, arrays) and otherwise taken as a plain string. The
// result is validated; on error s is left unchanged.
func (s *Settings) Set(key, value string) error {
	if !slices.Contains(Keys(), key) {
		return fmt.Errorf("unknown setting %q (known: %s)", key, strings.Join(Keys(), ", "))
	}
	raw := json.RawMessage(value)
	if !json.Valid(raw) {
		quoted, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode value for %s: %w", key, err)
		}
		raw = quoted
	}
	doc, err := json.Marshal(map[string]json.RawMessage{key: raw})
	if err != nil {
		return fmt.Errorf("encode %s: %w", key, err)
	}
	next := s.clone()
	if err := json.NewDecoder(bytes.NewReader(doc)).Decode(&next); err != nil {
		return fmt.Errorf("set %s: %w", key, err)
	}
	if err := next.Validate(); err != nil {
		return err
	}
	*s = next
	return nil
}

// clone returns a deep copy. encoding/json reuses the backing array of
// slices when decoding, so decoding into a shallow copy would modify the
// original.
func (s Settings) clone() Settings {
	out := s
	out.ActiveWeekdays = slices.Clone(s.ActiveWeekdays)
	out.CategoryFilter = slices.Clone(s.CategoryFilter)
	out.CEFRLevels = slices.Clone(s.CEFRLevels)
	return out
}
