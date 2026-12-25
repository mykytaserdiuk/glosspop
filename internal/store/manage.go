package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"glosspop/internal/quiz"
)

// MetaStarterSeeded is set once the starter decks were imported (or the
// database already had words), so deleting every deck does not bring them back.
const MetaStarterSeeded = "starter_seeded"

// ErrDeckNotFound means no deck has the given ID.
var ErrDeckNotFound = errors.New("store: deck not found")

// Deck is one deck with its number of concepts.
type Deck struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Concepts int    `json:"concepts"`
}

// Decks lists all decks alphabetically.
func (s *Store) Decks(ctx context.Context) ([]Deck, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.name, (SELECT COUNT(*) FROM concepts c WHERE c.deck_id = d.id)
		FROM decks d ORDER BY d.name COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("query decks: %w", err)
	}
	var out []Deck
	for rows.Next() {
		var d Deck
		if err := rows.Scan(&d.ID, &d.Name, &d.Concepts); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan deck: %w", err)
		}
		out = append(out, d)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query decks: %w", err)
	}
	return out, nil
}

// FirstDeckCreatedAt returns when the oldest existing deck was created;
// ok is false without decks.
func (s *Store) FirstDeckCreatedAt(ctx context.Context) (t time.Time, ok bool, err error) {
	var unix sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT MIN(created_at) FROM decks`).Scan(&unix); err != nil {
		return time.Time{}, false, fmt.Errorf("query first deck: %w", err)
	}
	if !unix.Valid {
		return time.Time{}, false, nil
	}
	return time.Unix(unix.Int64, 0), true, nil
}

// ConceptsExist reports whether every given concept still exists.
func (s *Store) ConceptsExist(ctx context.Context, ids []int64) (bool, error) {
	for _, id := range ids {
		var one int
		err := s.db.QueryRowContext(ctx, `SELECT 1 FROM concepts WHERE id = ?`, id).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("check concept %d: %w", id, err)
		}
	}
	return true, nil
}

// DeleteDeck removes a deck with its concepts, words, progress, failed-list
// entries and answer log (foreign keys cascade). It returns the deleted deck.
func (s *Store) DeleteDeck(ctx context.Context, id int64) (Deck, error) {
	var d Deck
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `
			SELECT d.id, d.name, (SELECT COUNT(*) FROM concepts c WHERE c.deck_id = d.id)
			FROM decks d WHERE d.id = ?`, id).Scan(&d.ID, &d.Name, &d.Concepts)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrDeckNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM decks WHERE id = ?`, id)
		return err
	})
	if err != nil {
		return Deck{}, fmt.Errorf("delete deck %d: %w", id, err)
	}
	return d, nil
}

// Backup writes a consistent copy of the whole database to dest (VACUUM
// INTO, so changes still in the WAL are included). An existing file at dest
// is replaced only once the copy is complete.
func (s *Store) Backup(ctx context.Context, dest string) error {
	if s.isOwnFile(dest) {
		return errors.New("backup: choose a file other than the database itself")
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".glosspop-backup-*.db")
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	tmpPath := tmp.Name()
	tmp.Close()
	os.Remove(tmpPath) // VACUUM INTO refuses an existing file
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, tmpPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("backup: %w", err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}

// isOwnFile reports whether path is the open database or one of its WAL
// files. It compares the files themselves, so another spelling (case on
// APFS, a relative path, a symlink) is caught too.
func (s *Store) isOwnFile(path string) bool {
	dest, err := os.Stat(path)
	if err != nil {
		return false // does not exist yet, so it cannot be ours
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if own, err := os.Stat(s.path + suffix); err == nil && os.SameFile(own, dest) {
			return true
		}
	}
	return false
}

// PairCounts returns, for every ordered language pair, how many concepts have
// words in both languages. Keys look like "de:uk" (target:source).
func (s *Store) PairCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.lang, b.lang, COUNT(DISTINCT a.concept_id)
		FROM terms a JOIN terms b ON b.concept_id = a.concept_id AND b.lang <> a.lang
		GROUP BY a.lang, b.lang`)
	if err != nil {
		return nil, fmt.Errorf("count pairs: %w", err)
	}
	out := map[string]int{}
	for rows.Next() {
		var target, source string
		var n int
		if err := rows.Scan(&target, &source, &n); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan pair count: %w", err)
		}
		out[target+":"+source] = n
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("count pairs: %w", err)
	}
	return out, nil
}

// AnswerRecord is one answered card (correct or wrong) from the answer log.
type AnswerRecord struct {
	At      time.Time
	Pair    quiz.Pair
	Correct bool
}

// Answers lists the answered cards shown at or after since, oldest first.
// Dismissed and timed-out cards are left out. It reads answer_history, which
// keeps answers of removed decks and terms, so the streak does not shrink.
func (s *Store) Answers(ctx context.Context, since time.Time) ([]AnswerRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT shown_at, target_lang, source_lang, correct FROM answer_history
		WHERE shown_at >= ?
		ORDER BY shown_at, id`, since.Unix())
	if err != nil {
		return nil, fmt.Errorf("query answers: %w", err)
	}
	var out []AnswerRecord
	for rows.Next() {
		var a AnswerRecord
		var at int64
		if err := rows.Scan(&at, &a.Pair.Target, &a.Pair.Source, &a.Correct); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan answer: %w", err)
		}
		a.At = time.Unix(at, 0)
		out = append(out, a)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query answers: %w", err)
	}
	return out, nil
}

// UnansweredRecord is one card closed without an answer (Esc or timeout).
type UnansweredRecord struct {
	At     time.Time
	Pair   quiz.Pair
	Result quiz.Result // quiz.ResultDismissed or quiz.ResultTimeout
}

// Unanswered lists the cards closed without an answer that were shown at or
// after since, oldest first. Like Answers it reads a history without a link
// to the concept (unanswered_history), so removed decks still count. These
// cards never count as answered and never count towards the streak.
func (s *Store) Unanswered(ctx context.Context, since time.Time) ([]UnansweredRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT shown_at, target_lang, source_lang, result FROM unanswered_history
		WHERE shown_at >= ?
		ORDER BY shown_at, id`, since.Unix())
	if err != nil {
		return nil, fmt.Errorf("query unanswered cards: %w", err)
	}
	var out []UnansweredRecord
	for rows.Next() {
		var u UnansweredRecord
		var at int64
		var result string
		if err := rows.Scan(&at, &u.Pair.Target, &u.Pair.Source, &result); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan unanswered card: %w", err)
		}
		u.At = time.Unix(at, 0)
		u.Result = quiz.Result(result)
		out = append(out, u)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("query unanswered cards: %w", err)
	}
	return out, nil
}

// MetaFlag reports whether the flag key is set in the meta table.
func (s *Store) MetaFlag(ctx context.Context, key string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM meta WHERE key = ?`, key).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", key, err)
	}
	return n > 0, nil
}

// MetaValue returns the value of key in the meta table, or "" and false if
// it is not set.
func (s *Store) MetaValue(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", key, err)
	}
	return v, true, nil
}

// SetMetaValue stores value under key in the meta table.
func (s *Store) SetMetaValue(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO meta (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("set %s: %w", key, err)
	}
	return nil
}

// RenameImportKeys gives concepts of the deck called deckName a new import
// key (old → new), so a reimport of a file whose main words changed updates
// them instead of adding duplicates. A pair is skipped when the old key is
// missing or the new key is already taken. It returns the number of renamed
// concepts; a missing deck renames nothing.
func (s *Store) RenameImportKeys(ctx context.Context, deckName string, renames map[string]string) (int, error) {
	n := 0
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var deckID int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM decks WHERE name = ?`, deckName).Scan(&deckID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find deck: %w", err)
		}
		for old, nu := range renames {
			res, err := tx.ExecContext(ctx, `
				UPDATE concepts SET import_key = ?
				WHERE deck_id = ? AND import_key = ?
				  AND NOT EXISTS (SELECT 1 FROM concepts WHERE deck_id = ? AND import_key = ?)`,
				nu, deckID, old, deckID, nu)
			if err != nil {
				return fmt.Errorf("rename %q: %w", old, err)
			}
			k, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("rename %q: %w", old, err)
			}
			n += int(k)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("rename import keys in deck %q: %w", deckName, err)
	}
	return n, nil
}

// SetMetaFlag sets the flag key in the meta table.
func (s *Store) SetMetaFlag(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO meta (key, value) VALUES (?, '1')
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key)
	if err != nil {
		return fmt.Errorf("set %s: %w", key, err)
	}
	return nil
}
