package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(context.Background(), args, strings.NewReader(stdin), &out)
	return out.String(), err
}

func TestCLI(t *testing.T) {
	db := filepath.Join(t.TempDir(), "cli.db")
	deck := filepath.Join("..", "..", "assets", "decks", "basics.csv")

	out, err := runCLI(t, "", "-db", db, "quiz", "-n", "1")
	if err != nil || !strings.Contains(out, "Keine Karte verfügbar") {
		t.Fatalf("quiz on empty database: %v\n%s", err, out)
	}

	out, err = runCLI(t, "", "-db", db, "import", deck)
	if err != nil || !strings.Contains(out, `Deck "basics": 300 neu, 0 aktualisiert`) {
		t.Fatalf("import: %v\n%s", err, out)
	}
	out, err = runCLI(t, "", "-db", db, "import", deck)
	if err != nil || !strings.Contains(out, "0 neu, 300 aktualisiert") {
		t.Fatalf("second import: %v\n%s", err, out)
	}

	// Answer 1, skip, invalid input then 2, quit.
	out, err = runCLI(t, "1\n\nabc\n2\nq\n", "-db", db, "quiz", "-n", "10", "-seed", "1")
	if err != nil {
		t.Fatalf("quiz: %v\n%s", err, out)
	}
	for _, want := range []string{"[1/10] DE → UK", "übersprungen", "Bitte eine Zahl von 1 bis 4", "Ergebnis:"} {
		if !strings.Contains(out, want) {
			t.Errorf("quiz output lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "2 übersprungen") {
		t.Errorf("quiz should count Enter and q as skipped:\n%s", out)
	}

	out, err = runCLI(t, "", "-db", db, "stats")
	if err != nil || !strings.Contains(out, "Begriffe: 300 (davon 300 für dieses Paar nutzbar)") {
		t.Fatalf("stats: %v\n%s", err, out)
	}

	if out, err = runCLI(t, "", "-db", db, "settings", "set", "target_lang", "en"); err != nil {
		t.Fatalf("settings set: %v\n%s", err, out)
	}
	out, err = runCLI(t, "", "-db", db, "settings")
	if err != nil || !strings.Contains(out, `target_lang              "en"`) {
		t.Fatalf("settings: %v\n%s", err, out)
	}
	if _, err := runCLI(t, "", "-db", db, "settings", "set", "options_count", "9"); err == nil {
		t.Fatal("settings set with an invalid value succeeded")
	}

	if _, err := runCLI(t, "", "-db", db, "nope"); err == nil {
		t.Fatal("unknown command succeeded")
	}
}
