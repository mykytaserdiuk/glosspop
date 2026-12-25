package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// Example is one example sentence of a concept with its translations.
type Example struct {
	Lang         string            `json:"lang"`         // language of Text, e.g. "de"
	Text         string            `json:"text"`         // the sentence
	CEFRLevel    string            `json:"cefrLevel"`    // A1…C2, empty if unknown
	Source       string            `json:"source"`       // where it came from, e.g. "verben.de"; empty: typed by the user
	Translations map[string]string `json:"translations"` // ISO 639-1 code → sentence
}

// Examples returns the example sentences of a concept in lang, in their
// stored order, with their translations.
func (s *Store) Examples(ctx context.Context, conceptID int64, lang string) ([]Example, error) {
	exs, err := loadExamples(ctx, s.db, conceptID, lang)
	if err != nil {
		return nil, fmt.Errorf("load examples of concept %d: %w", conceptID, err)
	}
	return exs, nil
}

// querier is what loadExamples needs from *sql.DB and *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// loadExamples reads the sentences of a concept; lang "" means every language.
func loadExamples(ctx context.Context, q querier, conceptID int64, lang string) ([]Example, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT e.id, e.lang, e.text, COALESCE(e.cefr_level, ''), COALESCE(e.source, ''),
		       COALESCE(t.lang, ''), COALESCE(t.text, '')
		FROM examples e LEFT JOIN example_translations t ON t.example_id = e.id
		WHERE e.concept_id = ? AND (? = '' OR e.lang = ?)
		ORDER BY e.lang, e.position, e.id, t.lang`, conceptID, lang, lang)
	if err != nil {
		return nil, err
	}
	exs := []Example{}
	var last int64
	for rows.Next() {
		var id int64
		var e Example
		var tLang, tText string
		if err := rows.Scan(&id, &e.Lang, &e.Text, &e.CEFRLevel, &e.Source, &tLang, &tText); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan example: %w", err)
		}
		if id != last {
			e.Translations = map[string]string{}
			exs = append(exs, e)
			last = id
		}
		if tLang != "" {
			exs[len(exs)-1].Translations[tLang] = tText
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return exs, nil
}

// replaceExamples replaces the sentences of a concept in lang; sentences in
// other languages are kept.
func replaceExamples(ctx context.Context, tx *sql.Tx, conceptID int64, lang string, exs []Example) error {
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM examples WHERE concept_id = ? AND lang = ?`, conceptID, lang); err != nil {
		return fmt.Errorf("delete examples: %w", err)
	}
	for i, e := range exs {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO examples (concept_id, position, lang, text, cefr_level, source)
			VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''))`,
			conceptID, i, lang, e.Text, e.CEFRLevel, e.Source)
		if err != nil {
			return fmt.Errorf("insert example %d: %w", i+1, err) // no sentence: errors are logged
		}
		id, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("insert example %d: %w", i+1, err)
		}
		langs := make([]string, 0, len(e.Translations))
		for l := range e.Translations {
			langs = append(langs, l)
		}
		slices.Sort(langs)
		for _, l := range langs {
			if l == lang || e.Translations[l] == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO example_translations (example_id, lang, text) VALUES (?, ?, ?)`,
				id, l, e.Translations[l]); err != nil {
				return fmt.Errorf("insert translation of example %d: %w", i+1, err)
			}
		}
	}
	return nil
}
