package store

import (
	"context"
	"errors"
	"fmt"

	"glosspop/internal/quiz"
)

// WordStat counts how often one concept of a pair was shown and answered,
// over all card types. Unanswered cards were closed with Esc or by timeout.
type WordStat struct {
	ID         int64  `json:"id"`
	DeckID     int64  `json:"deckId"`
	Deck       string `json:"deck"`
	Target     string `json:"target"`
	Source     string `json:"source"`
	Shown      int    `json:"shown"`
	Correct    int    `json:"correct"`
	Wrong      int    `json:"wrong"`
	Unanswered int    `json:"unanswered"`
}

// WordStats lists the concepts that have words in both languages of the pair
// with their counts from the progress table, alphabetically by the target
// word. Concepts never shown have zero counts. Counts go with the concept:
// removing a term or a deck removes its statistics (the daily chart and the
// streak read answer_history and are kept).
func (s *Store) WordStats(ctx context.Context, pair quiz.Pair) ([]WordStat, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, d.id, d.name, t.text, src.text,
		  COALESCE(SUM(p.times_shown), 0), COALESCE(SUM(p.times_correct), 0), COALESCE(SUM(p.times_wrong), 0)
		FROM concepts c
		JOIN decks d ON d.id = c.deck_id
		JOIN terms t ON t.id = (SELECT id FROM terms WHERE concept_id = c.id AND lang = ? ORDER BY is_primary DESC, id LIMIT 1)
		JOIN terms src ON src.id = (SELECT id FROM terms WHERE concept_id = c.id AND lang = ? ORDER BY is_primary DESC, id LIMIT 1)
		LEFT JOIN progress p ON p.concept_id = c.id AND p.target_lang = ? AND p.source_lang = ?
		GROUP BY c.id
		ORDER BY t.text COLLATE NOCASE, d.name COLLATE NOCASE, c.id`,
		pair.Target, pair.Source, pair.Target, pair.Source)
	if err != nil {
		return nil, fmt.Errorf("query word stats: %w", err)
	}
	var out []WordStat
	for rows.Next() {
		var w WordStat
		if err := rows.Scan(&w.ID, &w.DeckID, &w.Deck, &w.Target, &w.Source, &w.Shown, &w.Correct, &w.Wrong); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan word stat: %w", err)
		}
		w.Unanswered = max(w.Shown-w.Correct-w.Wrong, 0)
		out = append(out, w)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query word stats: %w", err)
	}
	return out, nil
}
