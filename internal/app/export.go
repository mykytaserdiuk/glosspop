package app

import (
	"bufio"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"

	"glosspop/internal/quiz"
	"glosspop/internal/store"
)

// ExportWordStats writes the word statistics of the active pair as CSV to w,
// only the words that were shown at least once, and returns how many rows it
// wrote. The header names the two languages by their codes, as the importer
// does (idea.md §8.6).
func (a *API) ExportWordStats(ctx context.Context, w io.Writer) (int, error) {
	s := a.Ctrl.Settings()
	pair := quiz.Pair{Target: s.TargetLang, Source: s.SourceLang}
	words, err := a.Store.WordStats(ctx, pair)
	if err != nil {
		return 0, fmt.Errorf("export word stats: %w", err)
	}
	return writeWordStatsCSV(w, pair, words)
}

// writeWordStatsCSV writes one row per word with a non-zero shown count, in
// the order of words. It starts with a UTF-8 byte order mark so spreadsheet
// apps read umlauts correctly; the importer skips it.
func writeWordStatsCSV(w io.Writer, pair quiz.Pair, words []store.WordStat) (int, error) {
	bw := bufio.NewWriter(w)
	if _, err := bw.WriteString("\uFEFF"); err != nil {
		return 0, fmt.Errorf("write word stats: %w", err)
	}
	cw := csv.NewWriter(bw)
	if err := cw.Write([]string{pair.Target, pair.Source, "deck", "shown", "correct", "wrong", "unanswered"}); err != nil {
		return 0, fmt.Errorf("write word stats: %w", err)
	}
	n := 0
	for _, s := range words {
		if s.Shown == 0 {
			continue
		}
		row := []string{s.Target, s.Source, s.Deck,
			strconv.Itoa(s.Shown), strconv.Itoa(s.Correct), strconv.Itoa(s.Wrong), strconv.Itoa(s.Unanswered)}
		if err := cw.Write(row); err != nil {
			return n, fmt.Errorf("write word stats: %w", err)
		}
		n++
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return n, fmt.Errorf("write word stats: %w", err)
	}
	if err := bw.Flush(); err != nil {
		return n, fmt.Errorf("write word stats: %w", err)
	}
	return n, nil
}
