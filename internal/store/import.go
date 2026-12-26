package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"glosspop/internal/importer"
)

// ImportStats reports what an import changed.
type ImportStats struct {
	DeckID  int64
	Created int
	Updated int
}

// ImportDeck stores a parsed deck. Entries are matched by their key within
// the deck, so importing the same file again updates instead of
// duplicating, and learning progress is kept. Words are replaced only for
// the languages present in the file; image, pos, tags, category and cefr_level
// only if the file has those columns. With example columns the sentences of
// an earlier import (source importer.ExampleSource) are replaced; the user's
// own sentences are kept. Concepts missing from the file are kept.
func (s *Store) ImportDeck(ctx context.Context, d importer.Deck, now time.Time) (ImportStats, error) {
	var st ImportStats
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO decks (name, created_at) VALUES (?, ?) ON CONFLICT (name) DO NOTHING`,
			d.Name, now.Unix()); err != nil {
			return fmt.Errorf("create deck: %w", err)
		}
		if err := tx.QueryRowContext(ctx, `SELECT id FROM decks WHERE name = ?`, d.Name).Scan(&st.DeckID); err != nil {
			return fmt.Errorf("find deck: %w", err)
		}
		for _, e := range d.Entries {
			id, created, err := upsertConcept(ctx, tx, st.DeckID, d, e, now)
			if err != nil {
				return fmt.Errorf("line %d: %w", e.Line, err)
			}
			if created {
				st.Created++
			} else {
				st.Updated++
			}
			if err := replaceTerms(ctx, tx, id, d.Languages, e.Terms); err != nil {
				return fmt.Errorf("line %d: %w", e.Line, err)
			}
			if len(d.ExampleLangs) > 0 {
				if err := importExamples(ctx, tx, id, d.ExampleLangs[0], e.Examples); err != nil {
					return fmt.Errorf("line %d: %w", e.Line, err)
				}
			}
		}
		return nil
	})
	if err != nil {
		return ImportStats{}, fmt.Errorf("import deck %q: %w", d.Name, err)
	}
	return st, nil
}

func upsertConcept(ctx context.Context, tx *sql.Tx, deckID int64, d importer.Deck, e importer.Entry, now time.Time) (int64, bool, error) {
	tags := strings.Join(e.Tags, "|")
	var id int64
	err := tx.QueryRowContext(ctx,
		`SELECT id FROM concepts WHERE deck_id = ? AND import_key = ?`, deckID, e.Key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO concepts (deck_id, import_key, image_path, pos, tags, category, cefr_level, created_at)
			 VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?)`,
			deckID, e.Key, e.ImagePath, e.POS, tags, e.Category, e.CEFRLevel, now.Unix())
		if err != nil {
			return 0, false, fmt.Errorf("insert concept: %w", err)
		}
		id, err = res.LastInsertId()
		if err != nil {
			return 0, false, fmt.Errorf("insert concept: %w", err)
		}
		return id, true, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("find concept: %w", err)
	}

	updates := []struct {
		present bool
		column  string
		value   string
	}{
		{d.HasImage, "image_path", e.ImagePath},
		{d.HasPOS, "pos", e.POS},
		{d.HasTags, "tags", tags},
		{d.HasCategory, "category", e.Category},
		{d.HasCEFR, "cefr_level", e.CEFRLevel},
	}
	for _, u := range updates {
		if !u.present {
			continue
		}
		// column comes from the fixed list above, never from input.
		if _, err := tx.ExecContext(ctx,
			`UPDATE concepts SET `+u.column+` = NULLIF(?, '') WHERE id = ?`, u.value, id); err != nil {
			return 0, false, fmt.Errorf("update %s: %w", u.column, err)
		}
	}
	return id, false, nil
}

func replaceTerms(ctx context.Context, tx *sql.Tx, conceptID int64, langs []string, terms map[string][]string) error {
	for _, lang := range langs {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM terms WHERE concept_id = ? AND lang = ?`, conceptID, lang); err != nil {
			return fmt.Errorf("delete %s words: %w", lang, err)
		}
		for i, w := range terms[lang] {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO terms (concept_id, lang, text, is_primary) VALUES (?, ?, ?, ?)`,
				conceptID, lang, w, i == 0); err != nil {
				return fmt.Errorf("insert %s word %d: %w", lang, i+1, err) // no word: errors are logged
			}
		}
	}
	return nil
}

// importExamples replaces the imported sentences of a concept in lang with
// exs. The user's own sentences (any other source) stay first; imported ones
// follow as long as the concept stays within importer.MaxExamples.
func importExamples(ctx context.Context, tx *sql.Tx, conceptID int64, lang string, exs []importer.Example) error {
	old, err := loadExamples(ctx, tx, conceptID, lang)
	if err != nil {
		return fmt.Errorf("load examples: %w", err)
	}
	keep := make([]Example, 0, len(old)+len(exs))
	for _, e := range old {
		if e.Source != importer.ExampleSource {
			keep = append(keep, e)
		}
	}
	for _, e := range exs {
		if len(keep) >= importer.MaxExamples {
			break
		}
		keep = append(keep, Example{
			Lang: lang, Text: e.Text, CEFRLevel: e.CEFRLevel,
			Source: importer.ExampleSource, Translations: e.Translations,
		})
	}
	return replaceExamples(ctx, tx, conceptID, lang, keep)
}
