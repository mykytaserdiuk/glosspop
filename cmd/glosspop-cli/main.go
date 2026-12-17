// Command glosspop-cli is a developer tool: it imports decks, plays cards in
// the terminal and changes settings, all without the GUI. It uses the same
// packages and database as the desktop app.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"time"

	"glosspop/internal/importer"
	"glosspop/internal/quiz"
	"glosspop/internal/settings"
	"glosspop/internal/store"
)

const usage = `glosspop-cli – GlossPop ohne Oberfläche testen

Aufruf:
  glosspop-cli [-db PFAD] <Befehl> [Argumente]

Befehle:
  import [-deck NAME] DATEI.csv   Deck importieren oder aktualisieren
  quiz [-n ANZAHL] [-seed N]      Karten im Terminal spielen (Standard: 10 Karten)
  stats                           Übersicht und Fehlerliste für das aktive Sprachpaar
  settings                        Alle Einstellungen anzeigen
  settings set SCHLÜSSEL WERT     Eine Einstellung ändern, z. B. settings set target_lang en

Flags stehen vor den Argumenten. Ohne -db wird die echte Datenbank verwendet:
  %s
`

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	defaultPath, err := store.DefaultPath()
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("glosspop-cli", flag.ContinueOnError)
	fs.SetOutput(out)
	dbPath := fs.String("db", defaultPath, "Pfad zur Datenbank")
	fs.Usage = func() { fmt.Fprintf(out, usage, defaultPath) }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return errors.New("kein Befehl angegeben")
	}

	cmd, rest := fs.Arg(0), fs.Args()[1:]
	var handler func(context.Context, *store.Store, []string, io.Reader, io.Writer) error
	switch cmd {
	case "import":
		handler = cmdImport
	case "quiz":
		handler = cmdQuiz
	case "stats":
		handler = cmdStats
	case "settings":
		handler = cmdSettings
	default:
		fs.Usage()
		return fmt.Errorf("unbekannter Befehl %q", cmd)
	}

	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	return handler(ctx, st, rest, in, out)
}

func cmdImport(ctx context.Context, st *store.Store, args []string, _ io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(out)
	name := fs.String("deck", "", "Deckname (Standard: Dateiname ohne Endung)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("import erwartet genau eine Datei")
	}
	d, err := importer.ParseFile(fs.Arg(0))
	if err != nil {
		return err
	}
	if *name != "" {
		d.Name = *name
	}
	res, err := st.ImportDeck(ctx, d, time.Now())
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Deck %q: %d neu, %d aktualisiert (Sprachen: %s)\n",
		d.Name, res.Created, res.Updated, strings.Join(d.Languages, ", "))
	return nil
}

func cmdQuiz(ctx context.Context, st *store.Store, args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("quiz", flag.ContinueOnError)
	fs.SetOutput(out)
	n := fs.Int("n", 10, "Anzahl Karten")
	seed := fs.Uint64("seed", 0, "Zufalls-Seed für reproduzierbare Läufe (0 = zufällig)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unerwartete Argumente: %v", fs.Args())
	}

	s, err := st.LoadSettings(ctx)
	if err != nil {
		return err
	}
	cfg := quiz.ConfigFromSettings(s)
	if *seed == 0 {
		*seed = uint64(time.Now().UnixNano())
	}
	svc := quiz.NewService(st, quiz.SystemClock{}, rand.New(rand.NewPCG(*seed, *seed^0x9e3779b97f4a7c15)), cfg)
	sc := bufio.NewScanner(in)

	var correct, wrong, skipped int
	for i := 1; i <= *n; i++ {
		card, err := svc.Next(ctx)
		if errors.Is(err, quiz.ErrNoCard) {
			fmt.Fprintf(out, "Keine Karte verfügbar für %s. Zuerst ein Deck importieren "+
				"(glosspop-cli import assets/decks/basics.csv) oder das Sprachpaar prüfen (glosspop-cli stats).\n",
				pairLabel(cfg.Pair))
			break
		}
		if err != nil {
			return err
		}
		printCard(out, i, *n, card)

		choice, quit, err := readChoice(sc, out, len(card.Options))
		if err != nil {
			return err
		}
		if choice == 0 {
			if err := svc.Dismiss(ctx, card.ID, false); err != nil {
				return err
			}
			skipped++
			fmt.Fprintln(out, "  – übersprungen (wie Esc)")
			if quit {
				break
			}
			continue
		}
		res, err := svc.Answer(ctx, card.ID, card.Options[choice-1].ID)
		if err != nil {
			return err
		}
		if res.Correct {
			correct++
			fmt.Fprintln(out, "  ✓ richtig")
		} else {
			wrong++
			fmt.Fprintf(out, "  ✗ falsch – richtig ist: %s\n", optionLabel(card, res.CorrectOptionID))
		}
	}
	fmt.Fprintf(out, "\nErgebnis: %d richtig, %d falsch, %d übersprungen\n", correct, wrong, skipped)
	return nil
}

func printCard(out io.Writer, i, n int, card quiz.Card) {
	repeat := ""
	if card.IsRepeat {
		repeat = " · Wiederholung"
	}
	fmt.Fprintf(out, "\n[%d/%d] %s%s\n\n    %s\n\n", i, n, pairLabel(card.Pair), repeat, card.Prompt)
	for j, o := range card.Options {
		fmt.Fprintf(out, "  %d) %s\n", j+1, optionLabel(card, o.ID))
	}
}

func optionLabel(card quiz.Card, id int64) string {
	for _, o := range card.Options {
		if o.ID != id {
			continue
		}
		if o.Text != "" {
			return o.Text
		}
		return "[Bild] " + o.Image
	}
	return "?"
}

// readChoice returns the chosen option (1-based) or 0 for "dismiss". quit is
// true when the user typed q or the input ended.
func readChoice(sc *bufio.Scanner, out io.Writer, n int) (choice int, quit bool, err error) {
	for {
		fmt.Fprintf(out, "Antwort [1-%d], Enter = Esc, q = Ende: ", n)
		if !sc.Scan() {
			fmt.Fprintln(out)
			return 0, true, sc.Err()
		}
		line := strings.TrimSpace(sc.Text())
		switch strings.ToLower(line) {
		case "":
			return 0, false, nil
		case "q":
			return 0, true, nil
		}
		if k, err := strconv.Atoi(line); err == nil && k >= 1 && k <= n {
			return k, false, nil
		}
		fmt.Fprintf(out, "  Bitte eine Zahl von 1 bis %d eingeben.\n", n)
	}
}

func cmdStats(ctx context.Context, st *store.Store, args []string, _ io.Reader, out io.Writer) error {
	if len(args) != 0 {
		return fmt.Errorf("unerwartete Argumente: %v", args)
	}
	s, err := st.LoadSettings(ctx)
	if err != nil {
		return err
	}
	pair := quiz.Pair{Target: s.TargetLang, Source: s.SourceLang}
	sum, err := st.Summary(ctx, pair)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Datenbank:    %s\n", st.Path())
	fmt.Fprintf(out, "Sprachpaar:   %s\n", pairLabel(pair))
	fmt.Fprintf(out, "Decks:        %d, Begriffe: %d (davon %d für dieses Paar nutzbar)\n", sum.Decks, sum.Concepts, sum.Ready)
	fmt.Fprintf(out, "Antworten:    %d richtig, %d falsch (dieses Paar); %d beantwortet insgesamt\n", sum.Correct, sum.Wrong, sum.Answered)
	fmt.Fprintf(out, "Fehlerliste:  %d Begriffe, davon %d fällig\n", sum.Failed, sum.FailedDue)

	words, err := st.FailedWords(ctx, pair)
	if err != nil {
		return err
	}
	for _, w := range words {
		due := "jetzt fällig"
		if w.DueIn > 0 {
			due = fmt.Sprintf("fällig in %d Karten", w.DueIn)
		}
		fmt.Fprintf(out, "  - %s → %s (%s, %s)\n", w.Target, w.Source, w.Mode, due)
	}
	return nil
}

func cmdSettings(ctx context.Context, st *store.Store, args []string, _ io.Reader, out io.Writer) error {
	s, err := st.LoadSettings(ctx)
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0:
		m, err := s.ToMap()
		if err != nil {
			return err
		}
		for _, k := range settings.Keys() {
			fmt.Fprintf(out, "%-24s %s\n", k, m[k])
		}
		return nil
	case len(args) == 3 && args[0] == "set":
		if err := s.Set(args[1], args[2]); err != nil {
			return err
		}
		if err := st.SaveSettings(ctx, s); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s gespeichert.\n", args[1])
		return nil
	default:
		return errors.New("Aufruf: settings | settings set SCHLÜSSEL WERT")
	}
}

func pairLabel(p quiz.Pair) string {
	return strings.ToUpper(p.Target) + " → " + strings.ToUpper(p.Source)
}
