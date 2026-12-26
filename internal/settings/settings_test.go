package settings

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestDefaultIsValid(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatalf("Default().Validate() = %v, want nil", err)
	}
}

// The app must work fully offline unless the user opts in.
func TestDefaultMakesNoNetworkRequests(t *testing.T) {
	if Default().UpdateCheck {
		t.Fatal("Default().UpdateCheck = true, want false (update check is opt-in)")
	}
	if Default().VerbLookup {
		t.Fatal("Default().VerbLookup = true, want false (verb lookup is opt-in)")
	}
}

// Cards may only be called up by hand in developer mode.
func TestDefaultDevModeOff(t *testing.T) {
	if Default().DevMode {
		t.Fatal("Default().DevMode = true, want false")
	}
}

// Hard words get hints by default, with English as bridge language; no
// hint language at all is a valid choice.
func TestHintsDefaultsAndNone(t *testing.T) {
	d := Default()
	if d.Hints != HintsHard || d.HintLang != "en" {
		t.Fatalf("Default hints = %q/%q, want %q/en", d.Hints, d.HintLang, HintsHard)
	}
	if err := d.Set("hint_lang", ""); err != nil {
		t.Fatalf("Set(hint_lang, \"\") = %v, want nil", err)
	}
	if err := d.Set("hints", HintsAlways); err != nil || d.Hints != HintsAlways {
		t.Fatalf("Set(hints, always) = %v, Hints = %q", err, d.Hints)
	}
}

// The explanation after the answer is on by default and can be switched off
// on its own; a database saved before the key existed keeps it on.
func TestExplainAnswers(t *testing.T) {
	d := Default()
	if !d.ExplainAnswers {
		t.Fatal("Default().ExplainAnswers = false, want true")
	}
	if err := d.Set("explain_answers", "false"); err != nil || d.ExplainAnswers {
		t.Fatalf("Set(explain_answers, false) = %v, ExplainAnswers = %v", err, d.ExplainAnswers)
	}
	old, err := FromMap(Default(), map[string]json.RawMessage{"hints": json.RawMessage(`"hard"`)})
	if err != nil || !old.ExplainAnswers {
		t.Fatalf("FromMap without explain_answers = %v, ExplainAnswers = %v", err, old.ExplainAnswers)
	}
}

func TestDefaultHideOnBlur(t *testing.T) {
	if !Default().HideOnBlur {
		t.Fatal("Default().HideOnBlur = false, want true")
	}
}

func TestValidateRejects(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Settings)
		want   string
	}{
		{"bad target lang", func(s *Settings) { s.TargetLang = "deu" }, "target_lang"},
		{"same langs", func(s *Settings) { s.SourceLang = s.TargetLang }, "must differ"},
		{"interval max below min", func(s *Settings) { s.IntervalMaxMinutes = 5 }, "interval_max_minutes"},
		{"zero interval", func(s *Settings) { s.IntervalMinMinutes = 0 }, "interval_min_minutes"},
		{"only quiet_from", func(s *Settings) { s.QuietTo = "" }, "both be set"},
		{"bad quiet time", func(s *Settings) { s.QuietFrom = "25:00" }, "quiet_from"},
		{"no weekdays", func(s *Settings) { s.ActiveWeekdays = nil }, "at least one day"},
		{"weekday out of range", func(s *Settings) { s.ActiveWeekdays = []int{7} }, "not a weekday"},
		{"duplicate weekday", func(s *Settings) { s.ActiveWeekdays = []int{1, 1} }, "appears twice"},
		{"unknown modes", func(s *Settings) { s.Modes = "audio" }, "modes"},
		{"one option", func(s *Settings) { s.OptionsCount = 1 }, "options_count"},
		{"retry zero", func(s *Settings) { s.RetryAfter = 0 }, "retry_after"},
		{"streak zero", func(s *Settings) { s.RetryStreakToClear = 0 }, "retry_streak_to_clear"},
		{"negative new per day", func(s *Settings) { s.NewPerDay = -1 }, "new_per_day"},
		{"unknown position", func(s *Settings) { s.CardPosition = "middle" }, "card_position"},
		{"unknown size", func(s *Settings) { s.CardSize = "huge" }, "card_size"},
		{"unknown hints", func(s *Settings) { s.Hints = "sometimes" }, "hints"},
		{"bad hint lang", func(s *Settings) { s.HintLang = "EN" }, "hint_lang"},
		{"unknown theme", func(s *Settings) { s.Theme = "blue" }, "theme"},
		{"unknown cefr level", func(s *Settings) { s.CEFRLevels = []string{"D1"} }, "cefr_levels"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Default()
			tt.mutate(&s)
			err := s.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, want error containing %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate() = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestParseClock(t *testing.T) {
	tests := []struct {
		in      string
		want    int
		wantErr bool
	}{
		{"00:00", 0, false},
		{"08:30", 510, false},
		{"23:59", 1439, false},
		{"24:00", 0, true},
		{"-1:00", 0, true},
		{"8:30", 0, true},
		{"08:60", 0, true},
		{"", 0, true},
	}
	for _, tt := range tests {
		got, err := ParseClock(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseClock(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseClock(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestSet(t *testing.T) {
	s := Default()
	steps := []struct{ key, value string }{
		{"retry_after", "7"},
		{"target_lang", "en"},
		{"active_weekdays", "[1,2,3]"},
		{"autostart", "true"},
		{"quiet_from", "21:30"},
		{"update_check", "true"},
		{"dev_mode", "true"},
		{"card_size", "large"},
		{"card_sound", "true"},
		{"category_filter", `["Tiere"]`},
		{"cefr_levels", `["B1"]`},
	}
	for _, st := range steps {
		if err := s.Set(st.key, st.value); err != nil {
			t.Fatalf("Set(%q, %q) = %v", st.key, st.value, err)
		}
	}
	if s.RetryAfter != 7 || s.TargetLang != "en" || !s.Autostart || s.QuietFrom != "21:30" || !s.UpdateCheck || !s.DevMode || s.CardSize != SizeLarge || !s.CardSound || !slices.Equal(s.CategoryFilter, []string{"Tiere"}) || !slices.Equal(s.CEFRLevels, []string{"B1"}) {
		t.Fatalf("unexpected settings after Set: %+v", s)
	}
	if !slices.Equal(s.ActiveWeekdays, []int{1, 2, 3}) {
		t.Fatalf("ActiveWeekdays = %v, want [1 2 3]", s.ActiveWeekdays)
	}
}

func TestSetRejectsAndKeepsOldValue(t *testing.T) {
	tests := []struct{ key, value string }{
		{"no_such_key", "1"},
		{"options_count", "9"},    // fails validation
		{"retry_after", "abc"},    // wrong type
		{"target_lang", "uk"},     // equals source_lang
		{"active_weekdays", "[]"}, // empty
	}
	for _, tt := range tests {
		s := Default()
		if err := s.Set(tt.key, tt.value); err == nil {
			t.Errorf("Set(%q, %q) = nil, want error", tt.key, tt.value)
		}
		if !slices.Equal(s.ActiveWeekdays, Default().ActiveWeekdays) || s.OptionsCount != 4 || s.TargetLang != "de" {
			t.Errorf("Set(%q, %q) changed settings despite error: %+v", tt.key, tt.value, s)
		}
	}
}

func TestFromMapOverlaysAndDoesNotMutateBase(t *testing.T) {
	base := Default()
	m := map[string]json.RawMessage{
		"retry_after":     json.RawMessage(`9`),
		"active_weekdays": json.RawMessage(`[1]`),
		"removed_setting": json.RawMessage(`"ignored"`),
	}
	got, err := FromMap(base, m)
	if err != nil {
		t.Fatalf("FromMap() error = %v", err)
	}
	if got.RetryAfter != 9 || !slices.Equal(got.ActiveWeekdays, []int{1}) {
		t.Fatalf("FromMap() = %+v, want retry_after 9 and weekdays [1]", got)
	}
	if got.OptionsCount != base.OptionsCount {
		t.Fatalf("FromMap() changed an unset key: options_count = %d", got.OptionsCount)
	}
	if !slices.Equal(base.ActiveWeekdays, Default().ActiveWeekdays) {
		t.Fatalf("FromMap() mutated base.ActiveWeekdays to %v", base.ActiveWeekdays)
	}
}

func TestToMapRoundTrip(t *testing.T) {
	m, err := Default().ToMap()
	if err != nil {
		t.Fatalf("ToMap() error = %v", err)
	}
	if len(m) != len(Keys()) {
		t.Fatalf("ToMap() has %d keys, Keys() has %d", len(m), len(Keys()))
	}
	got, err := FromMap(Settings{}, m)
	if err != nil {
		t.Fatalf("FromMap() error = %v", err)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("round-tripped settings invalid: %v", err)
	}
}

func TestCanonicalPOS(t *testing.T) {
	tests := []struct{ in, want string }{
		{"adj", "adj"},
		{"adjective", "adj"},
		{" Adjective ", "adj"},
		{"adverb", "adv"},
		{"NOUN", "noun"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := CanonicalPOS(tt.in); got != tt.want {
			t.Errorf("CanonicalPOS(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// A category filter saved while the starter decks used "adjective" keeps
// matching the adjectives, which are "adj" now.
func TestFromMapCanonicalCategoryFilter(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{"long name", `["adjective","verb"]`, []string{"adj", "verb"}},
		{"both names", `["adj","adjective","adverb"]`, []string{"adj", "adv"}},
		{"free category", `["Tiere"]`, []string{"Tiere"}},
		{"none", `null`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := FromMap(Default(), map[string]json.RawMessage{"category_filter": json.RawMessage(tt.raw)})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(s.CategoryFilter, tt.want) {
				t.Errorf("CategoryFilter = %q, want %q", s.CategoryFilter, tt.want)
			}
		})
	}
}
