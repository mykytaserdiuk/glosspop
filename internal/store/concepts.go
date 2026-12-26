package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"glosspop/internal/quiz"
)

var (
	// ErrConceptNotFound means no concept has the given ID.
	ErrConceptNotFound = errors.New("store: concept not found")
	// ErrConceptExists means the deck already has a concept with that main word.
	ErrConceptExists = errors.New("store: the deck already has this word")
)

// Concept is one concept with its words in every language.
type Concept struct {
	ID        int64               `json:"id"`
	DeckID    int64               `json:"deckId"`
	Deck      string              `json:"deck"`
	Terms     map[string][]string `json:"terms"` // lang → words, primary first
	POS       string              `json:"pos"`
	Category  string              `json:"category"`
	CEFRLevel string              `json:"cefrLevel"`
	Examples  []Example           `json:"examples"` // every language, ordered by language and position
	// Notes are the glosses of the main words by language (only set ones).
	Notes map[string]string `json:"notes"`
	// Unclear is the user's mark "Übersetzung unklar" (tag quiz.TagUnclear).
	Unclear bool `json:"unclear"`
}

// ConceptInput is what the settings window can change about a concept.
// Only the languages in Terms are replaced; the others are kept.
type ConceptInput struct {
	Terms     map[string][]string // lang → words, primary first; none empty
	POS       string
	Category  string
	CEFRLevel string
	// ExampleLang, when set, replaces the example sentences in that language
	// with Examples (none: remove them). Sentences in other languages stay.
	ExampleLang string
	Examples    []Example
	// Notes, when not nil, set the gloss of the main word per language
	// (empty removes it); languages not in it keep theirs.
	Notes map[string]string
}

// Concept returns a concept with all its words.
func (s *Store) Concept(ctx context.Context, id int64) (Concept, error) {
	c := Concept{ID: id, Terms: map[string][]string{}, Notes: map[string]string{}}
	var tags string
	err := s.db.QueryRowContext(ctx, `
		SELECT c.deck_id, d.name, COALESCE(c.pos, ''), COALESCE(c.category, ''), COALESCE(c.cefr_level, ''),
		       COALESCE(c.tags, '')
		FROM concepts c JOIN decks d ON d.id = c.deck_id WHERE c.id = ?`, id).
		Scan(&c.DeckID, &c.Deck, &c.POS, &c.Category, &c.CEFRLevel, &tags)
	if errors.Is(err, sql.ErrNoRows) {
		return Concept{}, ErrConceptNotFound
	}
	if err != nil {
		return Concept{}, fmt.Errorf("load concept %d: %w", id, err)
	}
	c.Unclear = hasTag(tags, quiz.TagUnclear)
	rows, err := s.db.QueryContext(ctx, `
		SELECT lang, text, COALESCE(note, '') FROM terms WHERE concept_id = ? ORDER BY lang, is_primary DESC, id`, id)
	if err != nil {
		return Concept{}, fmt.Errorf("load words of concept %d: %w", id, err)
	}
	for rows.Next() {
		var lang, text, note string
		if err := rows.Scan(&lang, &text, &note); err != nil {
			rows.Close()
			return Concept{}, fmt.Errorf("scan word: %w", err)
		}
		if len(c.Terms[lang]) == 0 && note != "" {
			c.Notes[lang] = note
		}
		c.Terms[lang] = append(c.Terms[lang], text)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return Concept{}, fmt.Errorf("load words of concept %d: %w", id, err)
	}
	if c.Examples, err = loadExamples(ctx, s.db, id, ""); err != nil {
		return Concept{}, fmt.Errorf("load examples of concept %d: %w", id, err)
	}
	return c, nil
}

// CreateConcept adds a concept to the deck with the given name (created if
// needed). Its import key is "<keyLang>:<main word>", as in a CSV file whose
// first column is keyLang, so importing such a file later updates it.
func (s *Store) CreateConcept(ctx context.Context, deck, keyLang string, in ConceptInput, now time.Time) (int64, error) {
	words := in.Terms[keyLang]
	if len(words) == 0 {
		return 0, fmt.Errorf("create concept: no %s word", keyLang)
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO decks (name, created_at) VALUES (?, ?) ON CONFLICT (name) DO NOTHING`, deck, now.Unix()); err != nil {
			return fmt.Errorf("create deck: %w", err)
		}
		var deckID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM decks WHERE name = ?`, deck).Scan(&deckID); err != nil {
			return fmt.Errorf("find deck: %w", err)
		}
		key := keyLang + ":" + words[0]
		if err := checkKeyFree(ctx, tx, deckID, key, 0); err != nil {
			return err
		}
		// The import key may be in another language (a CSV deck, or a word
		// added while learning the other way round): compare main words too.
		if err := checkWordFree(ctx, tx, deckID, keyLang, words[0]); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO concepts (deck_id, import_key, pos, category, cefr_level, created_at)
			VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?)`,
			deckID, key, in.POS, in.Category, in.CEFRLevel, now.Unix())
		if err != nil {
			return fmt.Errorf("insert concept: %w", err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return fmt.Errorf("insert concept: %w", err)
		}
		if err := replaceTerms(ctx, tx, id, sortedLangs(in.Terms), in.Terms); err != nil {
			return err
		}
		if err := setNotes(ctx, tx, id, in.Notes); err != nil {
			return err
		}
		return in.saveExamples(ctx, tx, id)
	})
	if err != nil {
		return 0, fmt.Errorf("create concept: %w", err)
	}
	return id, nil
}

// UpdateConcept replaces the words of the languages in the input and sets
// part of speech, category and level. Learning progress is kept. When the
// main word of the import key's language changes, the key follows it, so
// re-importing the corrected CSV file still updates this concept.
func (s *Store) UpdateConcept(ctx context.Context, id int64, in ConceptInput) error {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var deckID int64
		var key string
		err := tx.QueryRowContext(ctx, `SELECT deck_id, import_key FROM concepts WHERE id = ?`, id).Scan(&deckID, &key)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrConceptNotFound
		}
		if err != nil {
			return err
		}
		if lang, _, ok := strings.Cut(key, ":"); ok && len(in.Terms[lang]) > 0 {
			if next := lang + ":" + in.Terms[lang][0]; next != key {
				if err := checkKeyFree(ctx, tx, deckID, next, id); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE concepts SET import_key = ? WHERE id = ?`, next, id); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE concepts SET pos = NULLIF(?, ''), category = NULLIF(?, ''), cefr_level = NULLIF(?, '')
			WHERE id = ?`, in.POS, in.Category, in.CEFRLevel, id); err != nil {
			return err
		}
		if err := replaceTerms(ctx, tx, id, sortedLangs(in.Terms), in.Terms); err != nil {
			return err
		}
		if err := setNotes(ctx, tx, id, in.Notes); err != nil {
			return err
		}
		return in.saveExamples(ctx, tx, id)
	})
	if err != nil {
		return fmt.Errorf("update concept %d: %w", id, err)
	}
	return nil
}

// SetUnclear sets or removes the user's mark "Übersetzung unklar" (tag
// quiz.TagUnclear) and keeps the other tags.
func (s *Store) SetUnclear(ctx context.Context, id int64, unclear bool) error {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var tags string
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(tags, '') FROM concepts WHERE id = ?`, id).Scan(&tags)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrConceptNotFound
		}
		if err != nil {
			return err
		}
		var list []string
		if tags != "" {
			list = strings.Split(tags, "|")
		}
		list = slices.DeleteFunc(list, func(t string) bool { return t == quiz.TagUnclear })
		if unclear {
			list = append(list, quiz.TagUnclear)
		}
		_, err = tx.ExecContext(ctx, `UPDATE concepts SET tags = NULLIF(?, '') WHERE id = ?`, strings.Join(list, "|"), id)
		return err
	})
	if err != nil {
		return fmt.Errorf("mark concept %d unclear: %w", id, err)
	}
	return nil
}

// saveExamples replaces the example sentences when the input sets ExampleLang.
func (in ConceptInput) saveExamples(ctx context.Context, tx *sql.Tx, id int64) error {
	if in.ExampleLang == "" {
		return nil
	}
	return replaceExamples(ctx, tx, id, in.ExampleLang, in.Examples)
}

// DeleteConcept removes a concept with its words and learning data.
func (s *Store) DeleteConcept(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM concepts WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete concept %d: %w", id, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(fmt.Errorf("delete concept %d: %w", id, ErrConceptNotFound), err)
	}
	return nil
}

func checkKeyFree(ctx context.Context, tx *sql.Tx, deckID int64, key string, self int64) error {
	var n int
	err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM concepts WHERE deck_id = ? AND import_key = ? AND id <> ?`, deckID, key, self).Scan(&n)
	if err != nil {
		return err
	}
	if n > 0 {
		_, word, _ := strings.Cut(key, ":")
		return fmt.Errorf("%w: %q", ErrConceptExists, word)
	}
	return nil
}

// checkWordFree fails with ErrConceptExists when a concept of the deck has
// word as its main word in lang.
func checkWordFree(ctx context.Context, tx *sql.Tx, deckID int64, lang, word string) error {
	var n int
	err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM terms t JOIN concepts c ON c.id = t.concept_id
		WHERE c.deck_id = ? AND t.lang = ? AND t.text = ? AND t.is_primary = 1`, deckID, lang, word).Scan(&n)
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: %q", ErrConceptExists, word)
	}
	return nil
}

func sortedLangs(terms map[string][]string) []string {
	langs := make([]string, 0, len(terms))
	for l := range terms {
		langs = append(langs, l)
	}
	slices.Sort(langs)
	return langs
}
