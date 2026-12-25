package app

import (
	"time"

	"glosspop/internal/quiz"
	"glosspop/internal/store"
)

// statsDays is how many days the daily chart of the settings window shows.
const statsDays = 14

// DayStats counts the cards of one calendar day: answered (correct or wrong)
// and closed without an answer (Esc or timeout).
type DayStats struct {
	Day        string `json:"day"` // YYYY-MM-DD in local time
	Correct    int    `json:"correct"`
	Wrong      int    `json:"wrong"`
	Unanswered int    `json:"unanswered"` // dismissed or timed out; not part of the streak
}

// Stats is the daily history of a pair and the streaks over all pairs.
type Stats struct {
	Days       []DayStats `json:"days"`       // the last n days, oldest first, for the pair
	Streak     int        `json:"streak"`     // days in a row with an answer, ending today or yesterday
	BestStreak int        `json:"bestStreak"` // longest such run ever
}

func dayKey(t time.Time) string { return t.Format(time.DateOnly) }

// noon is 12:00 on t's day. Days are counted from noon: in some zones
// (America/Havana, America/Santiago) midnight does not exist on the day the
// clocks change, and time.Date would fall back to 23:00 of the day before.
func noon(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, t.Location())
}

// statsFrom builds the per-day counts of the last n days (including today)
// for pair, and the streaks from the answers of every pair. Unanswered cards
// only fill the per-day counts: closing a card is no answer (idea.md §5.2),
// so it neither starts nor extends a streak. A streak still counts when
// today has no answer yet, so it does not drop to zero in the morning. Days
// follow now's location.
func statsFrom(answers []store.AnswerRecord, unanswered []store.UnansweredRecord, pair quiz.Pair, now time.Time, n int) Stats {
	loc := now.Location()
	today := noon(now)
	st := Stats{Days: make([]DayStats, n)}
	index := map[string]int{}
	for i := range n {
		key := dayKey(today.AddDate(0, 0, i-n+1))
		st.Days[i].Day = key
		index[key] = i
	}

	active := map[string]bool{}
	for _, a := range answers {
		key := dayKey(a.At.In(loc))
		active[key] = true
		if i, ok := index[key]; ok && a.Pair == pair {
			if a.Correct {
				st.Days[i].Correct++
			} else {
				st.Days[i].Wrong++
			}
		}
	}

	for _, u := range unanswered {
		if i, ok := index[dayKey(u.At.In(loc))]; ok && u.Pair == pair {
			st.Days[i].Unanswered++
		}
	}

	day := today
	if !active[dayKey(day)] {
		day = day.AddDate(0, 0, -1)
	}
	for active[dayKey(day)] {
		st.Streak++
		day = day.AddDate(0, 0, -1)
	}

	// Runs of consecutive days: only a day without a predecessor starts one.
	for key := range active {
		d, _ := time.ParseInLocation(time.DateOnly, key, loc)
		d = noon(d)
		if active[dayKey(d.AddDate(0, 0, -1))] {
			continue
		}
		run := 0
		for active[dayKey(d)] {
			run++
			d = d.AddDate(0, 0, 1)
		}
		st.BestStreak = max(st.BestStreak, run)
	}
	return st
}
