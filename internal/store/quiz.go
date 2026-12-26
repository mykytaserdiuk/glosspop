package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"glosspop/internal/quiz"
)

var _ quiz.Repository = (*Store)(nil)

const (
	metaAnsweredSeq = "answered_seq"
	metaPausedUntil = "paused_until"
)

// Candidates implements quiz.Repository.
func (s *Store) Candidates(ctx context.Context, pair quiz.Pair, mode quiz.Mode) ([]quiz.Candidate, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.deck_id, COALESCE(c.pos, ''), COALESCE(c.image_path, ''),
		       COALESCE(NULLIF(c.category, ''), COALESCE(c.pos, ''), ''),
		       COALESCE(c.cefr_level, ''), COALESCE(c.tags, ''),
		       COALESCE(p.times_shown, 0), COALESCE(p.times_correct, 0), COALESCE(p.times_wrong, 0),
		       p.first_shown_at, p.last_shown_at
		FROM concepts c
		LEFT JOIN progress p
		  ON p.concept_id = c.id AND p.target_lang = ? AND p.source_lang = ? AND p.mode = ?
		ORDER BY c.id`, pair.Target, pair.Source, string(mode))
	if err != nil {
		return nil, fmt.Errorf("query concepts: %w", err)
	}
	var out []quiz.Candidate
	index := map[int64]int{}
	for rows.Next() {
		var c quiz.Candidate
		var first, last sql.NullInt64
		var tags string
		if err := rows.Scan(&c.ID, &c.DeckID, &c.POS, &c.ImagePath, &c.Category, &c.CEFRLevel, &tags,
			&c.Stats.Shown, &c.Stats.Correct, &c.Stats.Wrong, &first, &last); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan concept: %w", err)
		}
		if tags != "" {
			c.Tags = strings.Split(tags, "|")
		}
		c.Stats.FirstShownAt = timeFromNull(first)
		c.Stats.LastShownAt = timeFromNull(last)
		index[c.ID] = len(out)
		out = append(out, c)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query concepts: %w", err)
	}

	terms, err := s.db.QueryContext(ctx, `
		SELECT concept_id, lang, text FROM terms
		WHERE lang IN (?, ?)
		ORDER BY concept_id, is_primary DESC, id`, pair.Target, pair.Source)
	if err != nil {
		return nil, fmt.Errorf("query terms: %w", err)
	}
	for terms.Next() {
		var id int64
		var lang, text string
		if err := terms.Scan(&id, &lang, &text); err != nil {
			terms.Close()
			return nil, fmt.Errorf("scan term: %w", err)
		}
		i, ok := index[id]
		if !ok {
			continue
		}
		if lang == pair.Target {
			out[i].TargetTerms = append(out[i].TargetTerms, text)
		} else {
			out[i].SourceTerms = append(out[i].SourceTerms, text)
		}
	}
	if err := errors.Join(terms.Err(), terms.Close()); err != nil {
		return nil, fmt.Errorf("query terms: %w", err)
	}
	return out, nil
}

// HintData implements quiz.Repository: per concept the shortest example
// sentence in the target language, the main word in hintLang and the gloss
// of the main word in the source language.
func (s *Store) HintData(ctx context.Context, ids []int64, pair quiz.Pair, hintLang string) (map[int64]quiz.HintData, error) {
	out := make(map[int64]quiz.HintData, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{pair.Target, hintLang, pair.Source}
	marks := make([]string, len(ids))
	for i, id := range ids {
		marks[i] = "?"
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id,
		  COALESCE((SELECT text FROM examples WHERE concept_id = c.id AND lang = ?
		            ORDER BY length(text), position LIMIT 1), ''),
		  COALESCE((SELECT text FROM terms WHERE concept_id = c.id AND lang = ?
		            ORDER BY is_primary DESC, id LIMIT 1), ''),
		  COALESCE((SELECT note FROM terms WHERE concept_id = c.id AND lang = ?
		            ORDER BY is_primary DESC, id LIMIT 1), '')
		FROM concepts c WHERE c.id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("query hint data: %w", err)
	}
	for rows.Next() {
		var id int64
		var h quiz.HintData
		if err := rows.Scan(&id, &h.Context, &h.Bridge, &h.Note); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan hint data: %w", err)
		}
		if h != (quiz.HintData{}) {
			out[id] = h
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query hint data: %w", err)
	}
	return out, nil
}

// Categories lists the distinct non-empty categories of all concepts,
// falling back to part of speech when category is empty.
func (s *Store) Categories(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT cat FROM (
			SELECT COALESCE(NULLIF(category, ''), pos, '') AS cat FROM concepts
		) WHERE cat <> '' ORDER BY cat COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("query categories: %w", err)
	}
	var out []string
	for rows.Next() {
		var cat string
		if err := rows.Scan(&cat); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan category: %w", err)
		}
		out = append(out, cat)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query categories: %w", err)
	}
	return out, nil
}

// PrepositionCategories lists the distinct categories (with the same
// part-of-speech fallback as Categories) of the concepts tagged as verbs with
// a preposition. The settings window uses it to tell whether the category
// filter leaves any of them to ask.
func (s *Store) PrepositionCategories(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT cat FROM (
			SELECT COALESCE(NULLIF(category, ''), pos, '') AS cat FROM concepts
			-- instr, not LIKE: tags match case-sensitively, as in quiz.isPreposition.
			WHERE instr('|' || COALESCE(tags, '') || '|', '|' || ? || '|') > 0
		) WHERE cat <> '' ORDER BY cat COLLATE NOCASE`, quiz.TagPreposition)
	if err != nil {
		return nil, fmt.Errorf("query preposition categories: %w", err)
	}
	var out []string
	for rows.Next() {
		var cat string
		if err := rows.Scan(&cat); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan preposition category: %w", err)
		}
		out = append(out, cat)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query preposition categories: %w", err)
	}
	return out, nil
}

// FailedEntries implements quiz.Repository.
func (s *Store) FailedEntries(ctx context.Context, pair quiz.Pair, mode quiz.Mode) ([]quiz.FailedEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT concept_id, due_seq, correct_streak, added_at FROM failed_queue
		WHERE target_lang = ? AND source_lang = ? AND mode = ?
		ORDER BY due_seq, added_at, concept_id`, pair.Target, pair.Source, string(mode))
	if err != nil {
		return nil, fmt.Errorf("query failed list: %w", err)
	}
	var out []quiz.FailedEntry
	for rows.Next() {
		var f quiz.FailedEntry
		var added int64
		if err := rows.Scan(&f.ConceptID, &f.DueSeq, &f.CorrectStreak, &added); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan failed entry: %w", err)
		}
		f.AddedAt = time.Unix(added, 0)
		out = append(out, f)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query failed list: %w", err)
	}
	return out, nil
}

// AnsweredSeq implements quiz.Repository.
func (s *Store) AnsweredSeq(ctx context.Context) (int64, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, metaAnsweredSeq).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", metaAnsweredSeq, err)
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s %q: %w", metaAnsweredSeq, v, err)
	}
	return n, nil
}

// NewIntroducedSince implements quiz.Repository.
func (s *Store) NewIntroducedSince(ctx context.Context, pair quiz.Pair, mode quiz.Mode, since time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM progress
		WHERE target_lang = ? AND source_lang = ? AND mode = ? AND first_shown_at >= ?`,
		pair.Target, pair.Source, string(mode), since.Unix()).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count new concepts: %w", err)
	}
	return n, nil
}

// RecentConceptIDs implements quiz.Repository.
func (s *Store) RecentConceptIDs(ctx context.Context, pair quiz.Pair, limit int) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT concept_id FROM answer_log
		WHERE target_lang = ? AND source_lang = ?
		ORDER BY id DESC LIMIT ?`, pair.Target, pair.Source, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent concepts: %w", err)
	}
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan recent concept: %w", err)
		}
		out = append(out, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query recent concepts: %w", err)
	}
	return out, nil
}

// RecordOutcome implements quiz.Repository.
func (s *Store) RecordOutcome(ctx context.Context, o quiz.Outcome) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		correct, wrong := 0, 0
		switch o.Result {
		case quiz.ResultCorrect:
			correct = 1
		case quiz.ResultWrong:
			wrong = 1
		}
		shownAt := o.ShownAt.Unix()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO progress (concept_id, target_lang, source_lang, mode,
			                      times_shown, times_correct, times_wrong, first_shown_at, last_shown_at)
			VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?)
			ON CONFLICT (concept_id, target_lang, source_lang, mode) DO UPDATE SET
			  times_shown    = times_shown + 1,
			  times_correct  = times_correct + excluded.times_correct,
			  times_wrong    = times_wrong + excluded.times_wrong,
			  first_shown_at = COALESCE(first_shown_at, excluded.first_shown_at),
			  last_shown_at  = excluded.last_shown_at`,
			o.ConceptID, o.Pair.Target, o.Pair.Source, string(o.Mode),
			correct, wrong, shownAt, shownAt); err != nil {
			return fmt.Errorf("update progress: %w", err)
		}

		if o.Result.Answered() {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO meta (key, value) VALUES (?, ?)
				ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
				metaAnsweredSeq, strconv.FormatInt(o.NewAnsweredSeq, 10)); err != nil {
				return fmt.Errorf("update %s: %w", metaAnsweredSeq, err)
			}
		}

		switch o.FailedAction {
		case quiz.FailedUpsert:
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO failed_queue (concept_id, target_lang, source_lang, mode, due_seq, correct_streak, added_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (concept_id, target_lang, source_lang, mode) DO UPDATE SET
				  due_seq        = excluded.due_seq,
				  correct_streak = excluded.correct_streak,
				  added_at       = excluded.added_at`,
				o.ConceptID, o.Pair.Target, o.Pair.Source, string(o.Mode),
				o.Failed.DueSeq, o.Failed.CorrectStreak, o.Failed.AddedAt.Unix()); err != nil {
				return fmt.Errorf("update failed list: %w", err)
			}
		case quiz.FailedDelete:
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM failed_queue
				WHERE concept_id = ? AND target_lang = ? AND source_lang = ? AND mode = ?`,
				o.ConceptID, o.Pair.Target, o.Pair.Source, string(o.Mode)); err != nil {
				return fmt.Errorf("remove from failed list: %w", err)
			}
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO answer_log (concept_id, target_lang, source_lang, mode, result,
			                        chosen_concept_id, response_ms, shown_at)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, 0), ?, ?)`,
			o.ConceptID, o.Pair.Target, o.Pair.Source, string(o.Mode), string(o.Result),
			o.ChosenConceptID, o.ClosedAt.Sub(o.ShownAt).Milliseconds(), shownAt); err != nil {
			return fmt.Errorf("write answer log: %w", err)
		}
		if o.Result.Answered() {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO answer_history (target_lang, source_lang, correct, shown_at) VALUES (?, ?, ?, ?)`,
				o.Pair.Target, o.Pair.Source, o.Result == quiz.ResultCorrect, shownAt); err != nil {
				return fmt.Errorf("write answer history: %w", err)
			}
		} else {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO unanswered_history (target_lang, source_lang, result, shown_at) VALUES (?, ?, ?, ?)`,
				o.Pair.Target, o.Pair.Source, string(o.Result), shownAt); err != nil {
				return fmt.Errorf("write unanswered history: %w", err)
			}
		}
		return nil
	})
}

// Summary is an overview for one language pair.
type Summary struct {
	Decks     int
	Concepts  int
	Ready     int // concepts with words in both languages of the pair
	Answered  int64
	Correct   int
	Wrong     int
	Failed    int
	FailedDue int
}

// Summary returns counts for the pair (all card types together).
func (s *Store) Summary(ctx context.Context, pair quiz.Pair) (Summary, error) {
	var sum Summary
	var err error
	if sum.Answered, err = s.AnsweredSeq(ctx); err != nil {
		return Summary{}, err
	}
	queries := []struct {
		dest  []any
		query string
		args  []any
	}{
		{[]any{&sum.Decks}, `SELECT COUNT(*) FROM decks`, nil},
		{[]any{&sum.Concepts}, `SELECT COUNT(*) FROM concepts`, nil},
		{[]any{&sum.Ready}, `
			SELECT COUNT(*) FROM concepts c
			WHERE EXISTS (SELECT 1 FROM terms t WHERE t.concept_id = c.id AND t.lang = ?)
			  AND EXISTS (SELECT 1 FROM terms t WHERE t.concept_id = c.id AND t.lang = ?)`,
			[]any{pair.Target, pair.Source}},
		{[]any{&sum.Correct, &sum.Wrong}, `
			SELECT COALESCE(SUM(times_correct), 0), COALESCE(SUM(times_wrong), 0)
			FROM progress WHERE target_lang = ? AND source_lang = ?`,
			[]any{pair.Target, pair.Source}},
		{[]any{&sum.Failed, &sum.FailedDue}, `
			SELECT COUNT(*), COALESCE(SUM(due_seq <= ?), 0)
			FROM failed_queue WHERE target_lang = ? AND source_lang = ?`,
			[]any{sum.Answered, pair.Target, pair.Source}},
	}
	for _, q := range queries {
		if err := s.db.QueryRowContext(ctx, q.query, q.args...).Scan(q.dest...); err != nil {
			return Summary{}, fmt.Errorf("summary: %w", err)
		}
	}
	return sum, nil
}

// FailedWord is one entry of the failed list in readable form.
type FailedWord struct {
	Target string
	Source string
	Mode   quiz.Mode
	DueIn  int64 // answered cards until it is due; <= 0 means due now
}

// FailedWords lists the failed list of a pair, soonest due first.
func (s *Store) FailedWords(ctx context.Context, pair quiz.Pair) ([]FailedWord, error) {
	seq, err := s.AnsweredSeq(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT
		  COALESCE((SELECT text FROM terms WHERE concept_id = f.concept_id AND lang = f.target_lang ORDER BY is_primary DESC, id LIMIT 1), '?'),
		  COALESCE((SELECT text FROM terms WHERE concept_id = f.concept_id AND lang = f.source_lang ORDER BY is_primary DESC, id LIMIT 1), '?'),
		  f.mode, f.due_seq
		FROM failed_queue f
		WHERE f.target_lang = ? AND f.source_lang = ?
		ORDER BY f.due_seq, f.added_at`, pair.Target, pair.Source)
	if err != nil {
		return nil, fmt.Errorf("query failed words: %w", err)
	}
	var out []FailedWord
	for rows.Next() {
		var w FailedWord
		var mode string
		var due int64
		if err := rows.Scan(&w.Target, &w.Source, &mode, &due); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan failed word: %w", err)
		}
		w.Mode = quiz.Mode(mode)
		w.DueIn = due - seq
		out = append(out, w)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query failed words: %w", err)
	}
	return out, nil
}

// ClearFailed empties the failed list of a pair (all card types) and returns
// how many words were removed: a word that failed in several card types counts
// once. Progress and the answer log are kept.
func (s *Store) ClearFailed(ctx context.Context, pair quiz.Pair) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("clear failed list: %w", err)
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT concept_id) FROM failed_queue WHERE target_lang = ? AND source_lang = ?`,
		pair.Target, pair.Source).Scan(&n); err != nil {
		return 0, fmt.Errorf("count failed list: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM failed_queue WHERE target_lang = ? AND source_lang = ?`, pair.Target, pair.Source); err != nil {
		return 0, fmt.Errorf("clear failed list: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("clear failed list: %w", err)
	}
	return n, nil
}

// Word is one concept of a pair in readable form.
type Word struct {
	ID     int64  `json:"id"`
	Target string `json:"target"`
	Source string `json:"source"`
	POS    string `json:"pos"`
	Failed bool   `json:"failed"` // in the failed list of the pair
	// Unclear is the user's mark "Übersetzung unklar" (tag quiz.TagUnclear).
	Unclear bool `json:"unclear"`
}

// Words lists the concepts that have words in both languages of the pair,
// alphabetically by the target word.
func (s *Store) Words(ctx context.Context, pair quiz.Pair) ([]Word, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, t.text, src.text, COALESCE(c.pos, ''),
		  EXISTS (SELECT 1 FROM failed_queue f
		          WHERE f.concept_id = c.id AND f.target_lang = ? AND f.source_lang = ?),
		  -- instr, not LIKE: tags match case-sensitively, as in quiz.HintsFor.
		  instr('|' || COALESCE(c.tags, '') || '|', '|' || ? || '|') > 0
		FROM concepts c
		JOIN terms t ON t.id = (SELECT id FROM terms WHERE concept_id = c.id AND lang = ? ORDER BY is_primary DESC, id LIMIT 1)
		JOIN terms src ON src.id = (SELECT id FROM terms WHERE concept_id = c.id AND lang = ? ORDER BY is_primary DESC, id LIMIT 1)
		ORDER BY t.text COLLATE NOCASE`,
		pair.Target, pair.Source, quiz.TagUnclear, pair.Target, pair.Source)
	if err != nil {
		return nil, fmt.Errorf("query words: %w", err)
	}
	var out []Word
	for rows.Next() {
		var w Word
		if err := rows.Scan(&w.ID, &w.Target, &w.Source, &w.POS, &w.Failed, &w.Unclear); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan word: %w", err)
		}
		out = append(out, w)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query words: %w", err)
	}
	return out, nil
}

// GetPausedUntil returns the persisted pause deadline. A zero time means not
// paused; a Unix epoch of -1 encodes "paused indefinitely".
func (s *Store) GetPausedUntil(ctx context.Context) (until time.Time, paused bool, err error) {
	var v string
	err = s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, metaPausedUntil).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("read %s: %w", metaPausedUntil, err)
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("parse %s %q: %w", metaPausedUntil, v, err)
	}
	if n == 0 {
		return time.Time{}, false, nil
	}
	if n == -1 {
		return time.Time{}, true, nil
	}
	return time.Unix(n, 0), true, nil
}

// SetPausedUntil persists the pause state. A zero until with paused=false
// clears the pause; a zero until with paused=true means paused indefinitely.
func (s *Store) SetPausedUntil(ctx context.Context, until time.Time, paused bool) error {
	if !paused {
		_, err := s.db.ExecContext(ctx, `DELETE FROM meta WHERE key = ?`, metaPausedUntil)
		if err != nil {
			return fmt.Errorf("clear %s: %w", metaPausedUntil, err)
		}
		return nil
	}
	var v int64
	if until.IsZero() {
		v = -1
	} else {
		v = until.Unix()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		metaPausedUntil, strconv.FormatInt(v, 10))
	if err != nil {
		return fmt.Errorf("set %s: %w", metaPausedUntil, err)
	}
	return nil
}
