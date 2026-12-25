package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"time"

	"glosspop/internal/importer"
	"glosspop/internal/quiz"
	"glosspop/internal/store"
)

// metaStarterDecks records the starter decks a database knows, as JSON
// {"<deck name>": "<SHA-256 of the CSV file>"}. A hash of "" means the
// version is unknown (the deck was seeded before versions were recorded).
const metaStarterDecks = "starter_decks"

// legacyStarterDecks were imported by app versions that did not record
// versions yet, each from the time it was added to the app on. In such a
// database a missing one was removed by the user, unless the database was
// seeded before the deck existed: then it never got it.
var legacyStarterDecks = []struct {
	name  string
	since time.Time
}{
	{"basics", time.Time{}},
	{"prepositions", time.Date(2026, 12, 21, 20, 11, 58, 0, time.UTC)},
}

// missedLegacyDeck reports whether a database seeded at seededAt (the
// creation of its oldest deck) predates the legacy deck name, so a missing
// deck of that name was never imported rather than removed. Without any deck
// the seeding time is unknown and the deck counts as removed.
func missedLegacyDeck(name string, seededAt time.Time, haveDecks bool) bool {
	if !haveDecks {
		return false
	}
	for _, d := range legacyStarterDecks {
		if d.name == name {
			return seededAt.Before(d.since)
		}
	}
	return false
}

// SeedStarterDecks imports the starter decks (*/*.csv in decks) and keeps
// them current:
//
//   - A fresh database gets every starter deck. A database that already had
//     words before its first start gets none of the current ones.
//   - A starter deck added in a later app version is imported once. That
//     includes a legacy deck (see legacyStarterDecks) that a database seeded
//     before the deck existed never got.
//   - A starter deck whose file changed is imported again if the deck still
//     exists: new words are added, changed words updated, learning progress
//     kept. A deck the user removed stays removed, so removing every deck
//     leaves the database empty.
//
// It returns the number of newly created concepts.
func SeedStarterDecks(ctx context.Context, st *store.Store, decks fs.FS, now time.Time) (int, error) {
	files, err := fs.Glob(decks, "*/*.csv")
	if err != nil {
		return 0, err
	}
	known, skipCurrent, err := starterVersions(ctx, st)
	if err != nil {
		return 0, err
	}
	present, err := deckNames(ctx, st)
	if err != nil {
		return 0, err
	}
	seededAt, haveDecks, err := st.FirstDeckCreatedAt(ctx)
	if err != nil {
		return 0, err
	}

	n := 0
	for _, file := range files {
		raw, err := fs.ReadFile(decks, file)
		if err != nil {
			return n, err
		}
		name := strings.TrimSuffix(path.Base(file), ".csv")
		sum := sha256.Sum256(raw)
		hash := hex.EncodeToString(sum[:])
		if skipCurrent {
			known[name] = hash
			continue
		}
		old, isKnown := known[name]
		// A legacy deck the database never got is imported like one added later.
		missed := isKnown && old == "" && !present[name] && missedLegacyDeck(name, seededAt, haveDecks)
		if isKnown && !missed && (old == hash || !present[name]) {
			continue
		}
		d, err := importer.Parse(bytes.NewReader(raw), name)
		if err != nil {
			return n, fmt.Errorf("starter deck %s: %w", file, err)
		}
		if isKnown {
			if _, err := st.RenameImportKeys(ctx, name, annotationRenames(d)); err != nil {
				return n, err
			}
		}
		res, err := st.ImportDeck(ctx, d, now)
		if err != nil {
			return n, err
		}
		n += res.Created
		known[name] = hash
	}

	enc, err := json.Marshal(known)
	if err != nil {
		return n, fmt.Errorf("encode starter deck versions: %w", err)
	}
	if err := st.SetMetaValue(ctx, metaStarterDecks, string(enc)); err != nil {
		return n, err
	}
	return n, st.SetMetaFlag(ctx, store.MetaStarterSeeded)
}

// starterVersions loads the recorded starter deck versions. Without a
// record it derives them: a database seeded by an older app version knows
// the legacy decks, a fresh one knows none. skipCurrent is true for a
// database that had its own words before its first start: the current
// starter decks are then recorded without importing them.
func starterVersions(ctx context.Context, st *store.Store) (known map[string]string, skipCurrent bool, err error) {
	raw, ok, err := st.MetaValue(ctx, metaStarterDecks)
	if err != nil {
		return nil, false, err
	}
	known = map[string]string{}
	if ok {
		if err := json.Unmarshal([]byte(raw), &known); err != nil {
			return nil, false, fmt.Errorf("decode starter deck versions: %w", err)
		}
		return known, false, nil
	}
	seeded, err := st.MetaFlag(ctx, store.MetaStarterSeeded)
	if err != nil {
		return nil, false, err
	}
	if seeded {
		for _, d := range legacyStarterDecks {
			known[d.name] = ""
		}
		return known, false, nil
	}
	sum, err := st.Summary(ctx, quiz.Pair{})
	if err != nil {
		return nil, false, err
	}
	return known, sum.Concepts > 0, nil
}

func deckNames(ctx context.Context, st *store.Store) (map[string]bool, error) {
	ds, err := st.Decks(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(ds))
	for _, d := range ds {
		out[d.Name] = true
	}
	return out, nil
}

// grammarNote is a trailing grammar notation such as " (+Akk.)".
var grammarNote = regexp.MustCompile(`^(.+?) \(\+[^)]*\)$`)

// annotationRenames maps the old import key of entries that gained a
// grammar notation ("de:warten auf") to the new one ("de:warten auf
// (+Akk.)"). An old key that two entries would claim is left out.
func annotationRenames(d importer.Deck) map[string]string {
	out := map[string]string{}
	claimed := map[string]int{}
	for _, e := range d.Entries {
		lang, word, ok := strings.Cut(e.Key, ":")
		if !ok {
			continue
		}
		if m := grammarNote.FindStringSubmatch(word); m != nil {
			old := lang + ":" + m[1]
			out[old] = e.Key
			claimed[old]++
		}
	}
	for old, c := range claimed {
		if c > 1 {
			delete(out, old)
		}
	}
	return out
}
