# GlossPop

Vocabulary cards that pop up in between: GlossPop runs in the background (on macOS in the menu bar, on Windows in
the notification area of the taskbar)
and shows a small card with a word in the target language every few minutes. You pick the
correct translation or the correct image. Wrong answers go into a failed list and are repeated after
a few cards. **Esc** closes the card without grading it.

Go, SQLite, fully offline, no telemetry. macOS and Windows; Linux later.

## Demo

A short tour of what you see while learning German with English translations. The app's own interface is in
German; the screenshots below are from the real windows, rendered against a throwaway database with the starter decks.

### 1. A card pops up

Every 10 to 20 minutes (random within the range you set) a small card slides in at the top right of the screen.
It shows a German word and four English options. Answer with a click or the keys **1**–**4**; **Esc** closes the
card without grading, and after 30 seconds it closes by itself. A thin bar at the top shows the time left.

| Question | Correct answer |
|---|---|
| <img src="docs/screenshots/card-question.png" width="380" alt="Card with the word 'die Auswirkung' and four options"> | <img src="docs/screenshots/card-correct.png" width="380" alt="The option 'impact' marked green after a correct answer"> |

### 2. Wrong answers come back

A wrong answer turns red and the correct one green. The word goes into the failed list and comes back after a few
cards (default: 5) until you get it right. Verbs with a fixed preposition are learned together with their case,
here `warten auf (+Akk.)` → *to wait for*. The card follows the light or dark appearance of the system.

<p align="center">
  <img src="docs/screenshots/card-wrong-dark.png" width="380" alt="Dark card: 'to turn to' marked red, 'to wait for' marked green">
</p>

### 3. Example sentences on the back

After an answer, a **?** button (or the key `?`) turns the card over to example sentences with their level and
translation. While the back is shown the card stays open; Esc turns it back.

<p align="center">
  <img src="docs/screenshots/card-examples.png" width="380" alt="Back of the card: example sentence for 'die Herausforderung' with its English translation">
</p>

### 4. Plan when cards may appear

The settings window (menu → **"Einstellungen …"**) has a week plan: green times are free for cards, quiet hours are
hatched, your own blocks (here a weekday "Focus time" and a one-off "Workshop") and events from an imported ICS
calendar are skipped. The blue dot marks the next card.

<p align="center">
  <img src="docs/screenshots/settings-schedule.png" width="720" alt="Week plan with free times, quiet hours and own blocks">
</p>

### 5. Manage your words

**Wörter** lists every term with a search, adds words and verbs with prepositions, imports CSV files and shows
the failed list. A click on a term opens it for editing, including its example sentences.

| Terms and failed list | Editing a term |
|---|---|
| <img src="docs/screenshots/settings-words.png" width="420" alt="Term table with German words and English translations, failed list below"> | <img src="docs/screenshots/settings-term.png" width="420" alt="Term sheet for 'die Herausforderung' with an example sentence"> |

### 6. See your progress

**Statistik** counts answered, correct and wrong cards, the words in the failed list and your streak, and draws
the last 14 days (correct / wrong / not answered). The demo database has only one day of answers.

<p align="center">
  <img src="docs/screenshots/settings-statistics.png" width="720" alt="Statistics: 67 answered, 42 correct, streak and a 14-day chart">
</p>

### 7. Try it without a GUI

The CLI asks the same cards in the terminal. Always use a throwaway database:

```bash
make cli
bin/glosspop-cli -db /tmp/gp.db import assets/decks/basics.csv
bin/glosspop-cli -db /tmp/gp.db settings set source_lang en
bin/glosspop-cli -db /tmp/gp.db quiz -n 3
```

```text
[1/3] DE → EN

    der Hund

  1) dog
  2) country
  3) wind
  4) medicine
Antwort [1-4], Enter = Esc, q = Ende:   ✓ richtig

[2/3] DE → EN

    die Katze

  1) hotel
  2) cat
  3) room
  4) snow
Antwort [1-4], Enter = Esc, q = Ende:   ✓ richtig

[3/3] DE → EN

    das Pferd

  1) head
  2) horse
  3) dress
  4) fridge
Antwort [1-4], Enter = Esc, q = Ende:   – übersprungen (wie Esc)

Ergebnis: 2 richtig, 0 falsch, 1 übersprungen
```

## Status

| Part | Status |
|---|---|
| Learning logic, database, CSV import, CLI (M0) | done, with tests |
| Menu bar app (M1): schedule with intervals, quiet hours, weekdays, pause and calendar (ICS), card with Esc and timeout, failed list, autostart | implemented; the manual test in the running app (panel focus) is still open |
| Settings window (M2): languages, schedule with week plan, learning, card, words, statistics, system | complete, no placeholders left |
| Words: three starter decks, CSV import, add and edit terms, verbs with prepositions, example sentences on the card back, optional lookup on verben.de | done |
| Image mode (M3): cards with images instead of words | not started; the `image` column is already imported |
| macOS release (M4): universal DMG, installer script, auto-update | done; releases are built and published locally |
| Windows release: `GlossPop.exe` (x64), installer script, auto-update, autostart | built and released with `make release`; not yet tried on a Windows machine |
| Linux | compiles with stubs, not released |

The app can be downloaded under [Releases](https://github.com/mykytaserdiuk/glosspop/releases) or built yourself
(`go build -o bin/glosspop ./cmd/glosspop`). The learning logic can also be tried out without a GUI via the CLI.

## Installation (macOS)

Runs on Apple Silicon and Intel, macOS 12 or newer. GlossPop appears as **"GP" in the menu bar**, not in the Dock.

### With the installer script (no warning)

GlossPop has no Apple Developer certificate and is not notarized. Double-clicking a copy downloaded in the browser
therefore ends with "GlossPop" not opened. The script `install-macos.sh` works around that:
it copies the app to "Programme" (Applications), removes the browser's quarantine flag and starts GlossPop.

1. Under [Releases](https://github.com/mykytaserdiuk/glosspop/releases) download the DMG
   `GlossPop-VERSION-macos-universal.dmg`, its `.sha256` file (optional, for verification) and `install-macos.sh`.
2. In the terminal (replace `VERSION` with the downloaded version):
   ```bash
   bash ~/Downloads/install-macos.sh ~/Downloads/GlossPop-VERSION-macos-universal.dmg
   ```

Updates work the same way. The script quits a running copy beforehand. With the GitHub CLI installed and signed in
(`gh auth login`) it can also download the latest release itself: `bash install-macos.sh`. Without `gh` that only
works if the repository is public. Then it also works in one step, without downloading anything first:

```bash
curl -fsSL https://github.com/mykytaserdiuk/glosspop/releases/latest/download/install-macos.sh | bash
```

### By hand

1. Under [Releases](https://github.com/mykytaserdiuk/glosspop/releases) download the file
   `GlossPop-VERSION-macos-universal.dmg` and open it with a double-click.
2. In the window, drag `GlossPop` onto the **Programme** (Applications) folder, then eject the volume in Finder.
3. Open GlossPop from "Programme". macOS blocks the first launch; close the message with "Fertig".
4. **Systemeinstellungen → Datenschutz & Sicherheit**, scroll down, choose **"Dennoch öffnen"**.
   Alternatively in the terminal: `xattr -dr com.apple.quarantine /Applications/GlossPop.app`

The same instructions are included as "Falls GlossPop nicht startet.txt" in the DMG.

### Updates

GlossPop updates itself, similar to GoLand: in the menu, **"Nach Updates suchen …"** asks for
a new version and offers it with **"Installieren und neu starten"**. The menu item
**"Automatisch nach Updates suchen"** is off by default. When enabled, GlossPop checks ten seconds after startup
and then once a day. A found update is only displayed ("GP ↑" in the menu bar); it is installed
only after a click. The update replaces the app in place, so GlossPop has to be in a writable folder
(e.g. "Programme") and must not run directly from the DMG.

## Installation (Windows)

Runs on Windows 10 and 11 (x64; on ARM emulated). Needs the Microsoft Edge WebView2 Runtime, which is part of
Windows 11 and usually installed with Edge on Windows 10. GlossPop appears as an **icon in the notification area**
of the taskbar (maybe hidden behind the arrow **^**); a click opens the menu.

`GlossPop.exe` is not code-signed. A copy downloaded in the browser therefore makes SmartScreen warn on the first
start. The script `install-windows.ps1` avoids that: it checks the SHA-256, copies GlossPop to
`%LOCALAPPDATA%\Programs\GlossPop`, adds a Start menu entry and starts it.

1. Under [Releases](https://github.com/mykytaserdiuk/glosspop/releases) download
   `GlossPop-VERSION-windows-amd64.exe`, its `.sha256` file (optional) and `install-windows.ps1`.
2. In PowerShell:
   ```powershell
   powershell -ExecutionPolicy Bypass -File $HOME\Downloads\install-windows.ps1
   ```

If the repository is public, it also works in one step: `irm https://github.com/mykytaserdiuk/glosspop/releases/latest/download/install-windows.ps1 | iex`.
By hand: start the downloaded exe and click **"Weitere Informationen" → "Trotzdem ausführen"** in the SmartScreen
message. Updates work as on macOS (menu → "Nach Updates suchen …"); GlossPop replaces its exe, so it must be in a
folder you can write to (not `C:\Program Files`).

## Requirements

- macOS with Xcode Command Line Tools (`xcode-select --install`)
- Go in the version from [`go.mod`](go.mod)
- `make`

Node/npm and the `wails3` CLI are not needed.

## Quick start

Check tests, `go vet` and formatting:

```bash
make check
```

Build the CLI and practice with the starter deck. **Always point `-db` at a throwaway database.** Without `-db`
the CLI uses the real database under `~/Library/Application Support/GlossPop/`.

```bash
make cli
bin/glosspop-cli -db /tmp/gp.db import assets/decks/basics.csv
bin/glosspop-cli -db /tmp/gp.db quiz -n 5
bin/glosspop-cli -db /tmp/gp.db stats
bin/glosspop-cli -db /tmp/gp.db settings set source_lang en
```

In the quiz you choose with `1`–`n` and Enter. Enter alone skips the card (like Esc), `q` quits.

## Settings window

The settings window is part of the menu bar app (`cmd/glosspop`): open it via the menu entry
**"Einstellungen …"**. It is plain HTML/CSS/JS without a build step (`frontend/settings/`), is served by the app
and saves every change via `/api/settings` into the database. All seven sections (Languages, Schedule,
Learning, Card, Words, Statistics, System) are usable. The window follows the light or dark
appearance of macOS. Schedule shows a week plan with free times, calendar events, own blocks and quiet hours;
Words manages decks and terms (see [Words](#words)); Statistics shows a 14-day chart with correct, wrong and
unanswered cards and the streak; System exports a backup of the database.

## Project structure

```
cmd/glosspop/        Menu bar app (Wails v3): card window, menu, update integration
cmd/glosspop-cli/    CLI: import, quiz, stats, settings
internal/app/        Card flow and HTTP API for the card and the settings window, starter decks
internal/scheduler/  Intervals, quiet hours, weekdays, pause, calendar blocks
internal/ics/        ICS parser for calendar events
internal/platform/   Autostart (LaunchAgent on macOS, Run key on Windows), card sound, show file (stubs on Linux)
internal/quiz/       Learning logic without I/O: card selection, distractors, failed list
internal/store/      SQLite (the only place with SQL), migrations
internal/settings/   Settings with defaults and validation
internal/importer/   CSV/TSV import
internal/i18n/       UI texts from frontend/i18n/<lang>.json
internal/updater/    Self-update: check feed, download, swap app bundle (macOS) or GlossPop.exe (Windows)
internal/verben/     Optional word lookup on www.verben.de (article, prepositions, translations; off by default)
frontend/            HTML/CSS/JS of the windows (settings window, card) and the UI texts (i18n/de.json)
assets/decks/        Starter decks basics, prepositions and advanced (DE/UK/EN)
spike/wails-card/    Wails v3 prototype of the card (own Go module)
scripts/             build-macos-app.sh: build, sign and package GlossPop.app
                     build-windows-exe.sh: cross-compile GlossPop.exe for Windows
                     release.sh: build macOS + Windows, tag and publish the GitHub release
                     install-macos.sh: install/update without the Gatekeeper block
                     install-windows.ps1: install/update on Windows without the SmartScreen warning
.github/workflows/   release-macos.yml: commented out (disabled), releases are local
```

## Words

Words are stored per **concept**: one concept holds the word in several languages (`der Hund` / `dog` / …).
The same deck therefore works for every language pair it has words for. Target and translation language are chosen
in the settings window (Sprachen); progress and failed list are kept per language pair, so switching does not lose
anything.

### Starter decks

On the first start GlossPop imports three starter decks (German / Ukrainian / English) from `assets/decks/`:

| Deck | Content | Level |
|---|---|---|
| `basics` | 300 everyday words: everyday life, animals, food, colours, time, home, travel, body, health, family, work, greetings, … | A1, A2 |
| `prepositions` | 326 verbs with a fixed preposition and case, one card per preposition: `warten auf (+Akk.)` → `to wait for` | A1 to C1 |
| `advanced` | 353 nouns, adjectives, verbs and adverbs | B2, C1 |

Starter decks stay current: when an app version brings new or corrected words, they are added at the next start and
learning progress is kept. A starter deck you removed is not imported again. The levels come partly from the Netzverb
dictionary on [www.verben.de](https://www.verben.de) (CC BY-SA 4.0), otherwise from our own estimate; the translations
are our own.

### Which words come up

- Only concepts with a word in **both languages** of the active pair are asked.
- **Filters** (Lernen → Sprachniveaus, Kategorien): CEFR level (A1 to C2) and category (part of speech or the deck's own category). Words without
  a level always pass the level filter.
- **New words per day** (default 10). New words come in deck order and are mixed with repetitions; known words come
  more often the more often they were wrong and the longer they were not shown.
- **Verbs with a preposition** get their own share (default 30 %), so they neither flood the cards nor disappear.
- **Failed list:** a wrong answer brings the card back after X answered cards (default 5). It leaves the list after
  N correct answers in a row (default 1). Esc and timeout do not count as an answer.
- **Wrong options** come preferably from the same deck and part of speech; synonyms of the correct answer are never
  offered as wrong options.

### Adding and editing words

Everything happens in the settings window under **Wörter**:

- **"Begriff hinzufügen …"** adds a term: the words of both languages (several separated by commas, the first is the
  main word), part of speech, category, level and deck. Without a chosen deck it goes to `Meine Wörter`.
  A click on a row of the word table edits or deletes the term.
- **"Verb hinzufügen …"** adds a verb with its prepositions: type the verb (`warten`, `sich freuen`), tick the
  prepositions with their case and type a translation per card. The cards go to the deck `Meine Verben`; adding the
  same verb again updates it and keeps the progress.
- **"Nachschlagen"** (optional) looks a German word up on www.verben.de and fills in the article (`das Haus`), part of
  speech, level and translations as suggestions; for verbs also the prepositions with case. It is **off by default**
  (System → Wörterbuch → "Wörter auf verben.de nachschlagen"), sends only the typed word and is never needed: without it
  everything is typed by hand and works offline.
- **Example sentences:** the term sheet has a group "Beispielsätze" (sentence, translation, level). "Nachschlagen"
  suggests three sentences from verben.de (German with an English translation). After an answer the card shows a
  **"?"** (key `?`) that turns it over to these sentences; Esc turns it back.
- Decks can be removed and the failed list cleared ("Fehlerliste leeren …"); both ask first.

### Importing from CSV

**"CSV importieren …"** in Wörter (or `glosspop-cli -db … import file.csv`) reads a CSV or TSV file. UTF-8, separator
`,` `;` or tab (detected automatically). One file is one deck, the file name becomes the deck name; importing the same
file again updates the deck instead of duplicating it, and progress is kept.

The first row holds the language codes (ISO 639-1, e.g. `de`, `en`) plus optional columns:

| Column | Content |
|---|---|
| `pos` | part of speech: `noun`, `verb`, `adj`, `adv`, `phrase` (`adjective`/`adverb` are accepted) |
| `tags` | free tags, separated with `\|`; `praeposition` marks a verb with a preposition |
| `category` | category for the filter; without it the part of speech is used |
| `cefr_level` | `A1` to `C2` |
| `image` | path to an image (for the image mode, not used on cards yet) |
| `example_de`, `example_en`, … | example sentences: the first `example_` column holds the sentences, further ones their translations, matched by position and separated with `\|` |
| `example_level` | a level per sentence (`A1` to `C2`, separated with `\|`); empty: the word's `cefr_level` |

Synonyms are separated with `|`, the first word is the main word. Lines starting with `#` are comments:

```csv
# My animals
de,en,pos,tags,cefr_level
der Hund,dog|hound,noun,tiere,A1
warten auf (+Akk.),to wait for,verb,praeposition,A1
```

With example sentences (a cell with a comma needs quotes). Importing again replaces only sentences from an earlier
import; sentences added or edited in the term sheet are kept:

```csv
de,en,cefr_level,example_de,example_en
der Hund,dog,A1,"Der Hund schläft, ich nicht.","The dog is sleeping, I am not."
```

The full format is described in [idea.md §8.6](idea.md).

## More documents

- [idea.md](idea.md): product idea, learning logic, data model, roadmap, open questions
- [TODO.md](TODO.md): concrete next tasks
- [AGENTS.md](AGENTS.md): rules for contributors and coding agents (architecture, conventions, commands)
