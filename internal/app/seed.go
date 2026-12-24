package app

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"glosspop/internal/importer"
	"glosspop/internal/quiz"
	"glosspop/internal/store"
)

// SeedStarterDecks imports every */*.csv in decks once per database, if it
// has no words yet, so a fresh install shows cards right away. A database
// whose decks were all removed stays empty. It returns the number of
// imported concepts.
func SeedStarterDecks(ctx context.Context, st *store.Store, decks fs.FS, now time.Time) (int, error) {
	seeded, err := st.MetaFlag(ctx, store.MetaStarterSeeded)
	if err != nil || seeded {
		return 0, err
	}
	sum, err := st.Summary(ctx, quiz.Pair{})
	if err != nil {
		return 0, err
	}
	if sum.Concepts > 0 {
		return 0, st.SetMetaFlag(ctx, store.MetaStarterSeeded)
	}
	files, err := fs.Glob(decks, "*/*.csv")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, name := range files {
		f, err := decks.Open(name)
		if err != nil {
			return n, err
		}
		d, err := importer.Parse(f, strings.TrimSuffix(path.Base(name), ".csv"))
		f.Close()
		if err != nil {
			return n, fmt.Errorf("starter deck %s: %w", name, err)
		}
		res, err := st.ImportDeck(ctx, d, now)
		if err != nil {
			return n, err
		}
		n += res.Created
	}
	return n, st.SetMetaFlag(ctx, store.MetaStarterSeeded)
}
