package app

import (
	"testing"
	"time"

	"glosspop/internal/quiz"
	"glosspop/internal/store"
)

func TestStatsFrom(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no time zone data:", err)
	}
	deUk := quiz.Pair{Target: "de", Source: "uk"}
	enUk := quiz.Pair{Target: "en", Source: "uk"}
	// 2026-03-29 is the switch to summer time in Berlin (a 23-hour day).
	now := time.Date(2026, 3, 30, 9, 0, 0, 0, berlin)
	at := func(month time.Month, day, hour int) time.Time {
		return time.Date(2026, month, day, hour, 0, 0, 0, berlin)
	}
	ans := func(t time.Time, p quiz.Pair, ok bool) store.AnswerRecord {
		return store.AnswerRecord{At: t, Pair: p, Correct: ok}
	}

	tests := []struct {
		name         string
		answers      []store.AnswerRecord
		streak, best int
	}{
		{"none", nil, 0, 0},
		{"today only", []store.AnswerRecord{ans(at(3, 30, 8), deUk, true)}, 1, 1},
		{"yesterday keeps the streak", []store.AnswerRecord{
			ans(at(3, 28, 23), deUk, true), ans(at(3, 29, 1), deUk, false),
		}, 2, 2},
		{"gap breaks it", []store.AnswerRecord{
			ans(at(3, 20, 12), deUk, true), ans(at(3, 21, 12), deUk, true), ans(at(3, 22, 12), deUk, true),
			ans(at(3, 28, 12), deUk, true),
		}, 0, 3},
		{"every pair counts", []store.AnswerRecord{
			ans(at(3, 29, 12), enUk, true), ans(at(3, 30, 7), deUk, true),
		}, 2, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := statsFrom(tc.answers, deUk, now, 7)
			if st.Streak != tc.streak || st.BestStreak != tc.best {
				t.Errorf("streak = %d, best = %d; want %d, %d", st.Streak, st.BestStreak, tc.streak, tc.best)
			}
		})
	}

	st := statsFrom([]store.AnswerRecord{
		ans(at(3, 20, 12), deUk, true), // older than 7 days
		ans(at(3, 29, 0), deUk, true), ans(at(3, 29, 23), deUk, false), ans(at(3, 29, 12), enUk, true),
		ans(at(3, 30, 8), deUk, true),
	}, deUk, now, 7)
	if len(st.Days) != 7 || st.Days[0].Day != "2026-03-24" || st.Days[6].Day != "2026-03-30" {
		t.Fatalf("days = %+v", st.Days)
	}
	if d := st.Days[5]; d.Day != "2026-03-29" || d.Correct != 1 || d.Wrong != 1 {
		t.Errorf("2026-03-29 = %+v, want 1 correct, 1 wrong (other pair left out)", d)
	}
	if d := st.Days[6]; d.Correct != 1 || d.Wrong != 0 {
		t.Errorf("today = %+v", d)
	}
}

// In Havana the clocks jump from 00:00 to 01:00 on 2026-03-08: that day has
// no midnight, which must neither repeat nor drop a day.
func TestStatsFromMidnightClockChange(t *testing.T) {
	havana, err := time.LoadLocation("America/Havana")
	if err != nil {
		t.Skip("no time zone data:", err)
	}
	pair := quiz.Pair{Target: "de", Source: "uk"}
	at := func(day, hour int) time.Time { return time.Date(2026, 3, day, hour, 30, 0, 0, havana) }
	answers := []store.AnswerRecord{
		{At: at(7, 20), Pair: pair, Correct: true},
		{At: at(8, 10), Pair: pair, Correct: true},
		{At: at(9, 8), Pair: pair, Correct: false},
	}
	st := statsFrom(answers, pair, at(9, 9), 4)
	want := []string{"2026-03-06", "2026-03-07", "2026-03-08", "2026-03-09"}
	for i, d := range st.Days {
		if d.Day != want[i] {
			t.Fatalf("days = %+v, want %v", st.Days, want)
		}
	}
	if st.Days[2].Correct != 1 || st.Days[3].Wrong != 1 || st.Streak != 3 || st.BestStreak != 3 {
		t.Fatalf("stats = %+v, want one answer on 03-08 and 03-09 and a streak of 3", st)
	}
}
