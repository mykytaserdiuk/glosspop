# AGENTS.md – Notes for coding agents

This document is aimed at AI coding agents (Claude Code, Codex, Cursor, …) and at humans
working on the project. Product idea, learning logic, schema and roadmap are in **[idea.md](idea.md)** –
read it first before interpreting requirements. The concrete open tasks are in
**[TODO.md](TODO.md)**; tick off what is done there.

## The project in one sentence

**GlossPop** is a Go desktop app (macOS first, menu bar) that shows a vocabulary card at intervals; you pick the
correct translation or the correct image, wrong answers go into a failed list and
are repeated after X cards. Data in SQLite, settings in a window of their own.

## Status

- **M0 is implemented:** `settings`, `store` (SQLite + migrations), `importer` (CSV), `quiz` (learning logic),
  `cmd/glosspop-cli` and the Wails prototype in `spike/wails-card/`.
- **M1 is largely implemented** (branch `feature/m1-scheduler`): `cmd/glosspop` (menu bar app),
  `internal/scheduler`, `internal/app` (card flow + HTTP API for card and settings),
  `internal/platform` (autostart), card page `frontend/card/`. The settings window is a real window and saves all
  settings. Open: manual test in the running app (panel focus, idea.md §9, §11 question 6).
- **Dev mode** (`settings.DevMode`, off by default): only with it does the menu offer "show card now";
  `app.Controller.ShowNow` refuses without dev mode (`ErrDevModeOff`). Otherwise cards appear only on schedule.
- **No card** (idea.md §5.1): `quiz.Service.Next` returns `ErrDailyLimit` or `ErrTooFewConcepts` (both wrap
  `ErrNoCard`); `Service.Check` tells the same without opening a card. The controller keeps the reason in
  `Status.NoCard` (tray line under the status), `Controller.CheckCard` feeds `noCard` in the settings view
  (hint in the Learning tab).
- **Auto-update** (idea.md §8.8): `internal/updater`, in the app `cmd/glosspop/update.go`; the toggle
  "check automatically" is the `update_check` setting in the settings window.
- **Add verbs with prepositions** (idea.md §8.10): settings window → Wörter → "Verb hinzufügen …"; one concept per
  preposition (`warten auf (+Akk.)`) in the deck `Meine Verben`. Optional online lookup on www.verben.de
  (`internal/verben`, setting `verb_lookup`, off by default); API `GET /api/verbs/lookup`, `POST /api/verbs`.
  The same setting enables "Nachschlagen" in "Begriff hinzufügen …" for any German word (noun with article,
  adjective, verb): `GET /api/words/lookup?word=…`.
- **Example sentences** (idea.md §4 "Card back", §8.10): migration 0009 (`examples`, `example_translations`),
  `store.Example`, `ConceptInput.ExampleLang`/`Examples`; edited in the term sheet (`examples` in
  `POST/PUT /api/concepts`, absent = keep). They reach the card only with the answer (`examples` in
  `POST /api/card/answer`); "?" turns the card over and calls `POST /api/card/hold` (`Controller.Hold`,
  `app.HoldTime`). The word lookup suggests three sentences from verben.de (`verben.Entry.Examples`,
  `app.PickExamples`). CSV columns `example_<lang>`/`example_level` (idea.md §8.6) import sentences with source
  `import` (`importer.ExampleSource`); importing again replaces only those. Every starter word has one sentence of
  our own (`assets/decks_test.go` checks it). Sentences are user data: never log them.
- **Hard words** (idea.md §4 "Hard words", §11 question 10): setting `hints` (`off`/`hard`/`always`, default
  `hard`), `hint_lang` (bridge language, default `en`, empty for none) and `explain_answers` (explanation after the
  answer, default on). `quiz.HintsFor` decides (tag `schwer` or `unklar`, failed
  list, ≥ 40 % wrong after 3 answers); `quiz.Repository.HintData` loads the context sentence, the bridge word and the
  gloss (`terms.note`, CSV `note_<lang>`, "Erklärung" in the term sheet). The card shows `Card.Context` and
  `Option.Hint`; `POST /api/card/answer` adds `correctTerms`, `correctNote`, `correctHint`, `chosenMeaning`.
  "Übersetzung unklar" on the card back: `PUT /api/concepts/{id}/unclear`; Wörter has the filter "Nur unklare".
- **Week plan** (idea.md §7): Zeitplan → Wochenplan draws `GET /api/schedule/preview` (segments per day from
  `scheduler.Config.Timeline`: free, calendar, block, quiet, weekday, paused). Calendar events can be ignored per
  occurrence or series (`PUT /api/calendar/ignore`), the calendar removed (`DELETE /api/calendar`), own blocks added
  and removed (`POST /api/schedule/blocks`, `DELETE /api/schedule/blocks/{id}`); every change calls
  `Controller.ReloadSchedule`. Event titles and UIDs are user data: never log them.
- The settings window has no placeholders left (M2: CSV import, edit terms, remove deck, clear failed list, backup,
  daily statistics with correct / wrong / not answered per day, streak, and statistics per deck and per word). To try it in a normal browser, serve `frontend.FS` with `app.API.Middleware` from a
  small local `main` against a throwaway database.
- Destructive buttons ask first with the `<dialog id="confirm-dialog">` sheet (`confirmSheet()` in `settings.js`);
  the Wails webview has no `window.confirm()` and no downloads, only the file-open panel.
  Do not claim anything exists that has not been created yet.
- The Wails prototype `spike/wails-card` no longer contains a settings window.
- **Windows** (idea.md §8.7, §8.8, §9 "Windows specifics"): the same app, cross-compiled on the Mac without cgo
  (`make release-win`). Platform code in `internal/platform/*_windows.go` (autostart via the Run key, card sound,
  "Im Explorer zeigen"), self-update in `internal/updater/install_windows.go` + `exe.go` (swap the running exe),
  OS-specific texts in `frontend/i18n/de.windows.json` (`i18n.LoadFor`). Not yet observed on a Windows machine.
- Open product decisions are in idea.md §11 – do not silently decide otherwise.

## Tech stack

| Area | Choice |
|---|---|
| Language | Go (version in `go.mod`), module path `glosspop` |
| GUI | Wails v3 (`github.com/wailsapp/wails/v3` v3.1.0) – only in `cmd/glosspop` (and in the prototype) |
| Frontend | Vanilla TypeScript + CSS in `frontend/` |
| Database | SQLite via `modernc.org/sqlite` (cgo-free) |
| Logging | `log/slog` |
| Tests | standard `testing` package |

## Project structure

✓ = exists, otherwise planned.

```
cmd/glosspop/          ✓ Desktop app (Wails): main.go, card.go (card window = app.View), tray.go (menu),
                         update.go (updater integration)
cmd/glosspop-cli/      ✓ CLI: import, quiz, stats, settings – without GUI
internal/app/          ✓ without Wails: controller.go (schedule → card → answer/Esc/timeout, pause, dev mode),
                         api.go (HTTP under /api/ for card and settings window), seed.go (starter deck)
internal/quiz/         ✓ Learning logic: card selection, distractors, grading, failed list (no I/O)
                         quiz.go (types, repository interface), logic.go (pure functions), service.go
internal/scheduler/    ✓ Intervals, quiet hours, weekdays, pause, wake-up (pure logic, time is passed in)
internal/settings/     ✓ Settings struct, defaults, validation, Set(key, value)
internal/store/        ✓ the only place with SQL; implements quiz.Repository; migrations/ embedded
internal/importer/     ✓ CSV/TSV import (format: idea.md §8.6)
internal/ics/          ✓ ICS parser: VEVENTs (UID, SUMMARY, RRULE DAILY/WEEKLY/MONTHLY, EXDATE,
                         RECURRENCE-ID, STATUS:CANCELLED) → busy intervals
internal/i18n/         ✓ UI texts: Load(frontend.FS, lang) → Catalog, Catalog.T(key, name, value, …);
                         LoadFor(…, goos) adds the OS overlay i18n/<lang>.<goos>.json (only replaces keys)
internal/updater/      ✓ Self-update (idea.md §8.8): version.go, checker.go (feed with per-platform archives +
                         download), bundle.go (AppPath, Cleanup), install_darwin.go (swap bundle, restart),
                         exe.go + install_windows.go (check and swap GlossPop.exe, restart), install_other.go (stub)
internal/verben/       ✓ Optional word lookup on www.verben.de (verbs with prepositions, nouns with article,
                         adjectives; CEFR, translations), HTML parser +
                         client; testdata/ holds trimmed page excerpts (CC BY-SA 4.0)
internal/platform/     ✓ autostart (LaunchAgent on macOS, Run key on Windows), card sound, RevealFile;
                         *_darwin.go, *_windows.go, *_other.go (Linux stubs)
frontend/              ✓ settings/ (settings window), card/ (card), i18n/ (de.json texts, de.windows.json overlay,
                         i18n.js), embed.go (frontend.FS)
assets/                ✓ decks/*.csv (starter decks basics, prepositions, advanced; embedded via assets.Decks,
                         kept current in existing databases by app.SeedStarterDecks, idea.md §7)
spike/wails-card/      ✓ Wails prototype, own Go module, not part of `go test ./...`
scripts/               ✓ build-macos-app.sh: universal GlossPop.app + DMG + update ZIP + update.json into dist/
                         build-windows-exe.sh: GlossPop-VERSION-windows-amd64.exe + Windows entry in update.json
                         release.sh: build macOS + Windows, tag and publish the GitHub release locally
                         install-macos.sh: installs/updates without the Gatekeeper block (attached to the release)
                         install-windows.ps1: installs/updates to %LOCALAPPDATA%\Programs\GlossPop (attached too)
.github/workflows/     ✓ release-macos.yml: commented out (disabled), releases are local
build/                 Icons, platform resources – M4
```

## Commands

The task runner is the `Makefile` (`make help` lists all targets):

| Command | Purpose |
|---|---|
| `make check` | `fmt-check` + `vet` + `test` – run before every "done" |
| `make test` / `make test-race` | all tests (with race detector) |
| `make cli` | build `bin/glosspop-cli` |
| `make spike` / `make spike-test` | build or test the Wails prototype |
| `make lint` | `golangci-lint run` (not installed yet, no configuration) |
| `make release-mac VERSION=0.1.0` | build `GlossPop.app` (universal), ad-hoc sign, DMG + SHA-256 + update ZIP + `update.json` into `dist/`; update URLs default to the `origin` GitHub remote, overridable via `UPDATE_*_URL` |
| `make release-win VERSION=0.1.0` | cross-compile `GlossPop-0.1.0-windows-amd64.exe` (+ SHA-256) into `dist/` and add its entry to `dist/update.json` (run after `release-mac`) |
| `make release VERSION=0.1.0` | `make check` + `make spike-test`, build macOS and Windows, tag `v0.1.0`, push, publish the GitHub release via `curl` and the GitHub API (token from the keychain, no `gh`) |

The app locally: `go build -o bin/glosspop ./cmd/glosspop`, start with `GLOSSPOP_DB=/tmp/gp.db bin/glosspop`
(without `GLOSSPOP_DB` it uses the real database). For testing in the throwaway DB, set `interval_min_minutes`/`interval_max_minutes`
to 1 and `dev_mode` to `true`.

Releases are produced **locally**: `make release VERSION=0.1.0` (script `scripts/release.sh`) runs `make check`
and `make spike-test`, builds via `make release-mac` and `make release-win`, creates and pushes the tag `v0.1.0` and publishes the GitHub
release with `curl` and the GitHub REST API (draft first, files uploaded, then published). It needs a clean tree on
the commit to release (an existing tag must point at HEAD) and a fine-grained GitHub token for this repository with
"Contents: Read and write", stored once in the login keychain with
`security add-generic-password -a "$USER" -s glosspop-github-release -w` (or `GLOSSPOP_GITHUB_TOKEN` for one run).
Do not use or suggest the GitHub CLI (`gh`) for releases; never read, print or pass the token yourself. `.github/workflows/release-macos.yml` is
commented out, so pushing a tag does not start CI. Only create and push tags when instructed; a tag publishes a
release immediately.
The release contains `cmd/glosspop` (the build script picks it automatically instead of the prototype), for macOS
and for Windows (`GlossPop-VERSION-windows-amd64.exe`, `install-windows.ps1`).
There is **no Apple Developer account** (idea.md §11 question 9): do not suggest or build in notarization.
Installation is via `scripts/install-macos.sh` or "Open Anyway" ("Dennoch öffnen").

CLI for trying things out – **always with `-db` pointing at a throwaway database**; without `-db` the real database
under `~/Library/Application Support/GlossPop/` is used:

```bash
bin/glosspop-cli -db /tmp/gp.db import assets/decks/basics.csv
bin/glosspop-cli -db /tmp/gp.db quiz -n 5
bin/glosspop-cli -db /tmp/gp.db stats
bin/glosspop-cli -db /tmp/gp.db settings set target_lang en
```

## Debug logs (idea.md §8.9)

The app writes JSON Lines to `<data dir>/logs/glosspop.log`, i.e.
`~/Library/Application Support/GlossPop/logs/glosspop.log` (Windows: `%AppData%\GlossPop\logs\glosspop.log`), or
next to `$GLOSSPOP_DB` when that is set. Older files
are `glosspop-<date>.log` (rotated at start, at UTC midnight and above 10 MB; the last 7 are kept). Every record has
`time`, `level`, `msg` and `component` (`app`, `api`, `card`, `tray`, `updater`, `wails`); a card carries `cycle_id`
from "card shown" to "card closed". Logs hold concept/card IDs, never the user's words.
Level: setting `log_level` – in the settings window (System → Entwickler → Protokoll) it applies at runtime; set with
`glosspop-cli -db … settings set log_level debug` it applies at the next app start (the running app does not reread
the database). `GLOSSPOP_LOG_LEVEL=debug` or `GLOSSPOP_DEBUG=1` override it for one run.

```bash
tail -200 ~/Library/Application\ Support/GlossPop/logs/glosspop.log | jq .
jq 'select(.level=="ERROR")' ~/Library/Application\ Support/GlossPop/logs/glosspop.log
jq 'select(.component=="app")' ~/Library/Application\ Support/GlossPop/logs/glosspop.log
jq 'select(.cycle_id==12)' ~/Library/Application\ Support/GlossPop/logs/glosspop.log
```

## Architecture rules

1. **Core logic knows no GUI.** `internal/quiz` and `internal/scheduler` import neither Wails nor
   `internal/store`. Dependencies go through small interfaces defined in the **consuming** package.
2. **Time and randomness are injected** (`Clock` interface, `*rand.Rand`) so tests are deterministic.
   No direct `time.Now()` or global `rand` in `quiz`/`scheduler`.
3. **SQL only in `internal/store`.**
4. **The frontend does not grade.** It shows the card, sends the chosen option ID and receives the result
   (`correct`, `correctOptionID`) from the Go backend. The correct answer is transmitted only after the answer.
5. **Settings** live in SQLite (table `settings`) and are read and validated through a typed Go struct with
   defaults. No second configuration file.
6. **Platform code** sits behind an interface in `internal/platform` with one file per OS (build tags via
   file names). Windows and Linux must always stay **compilable** – with a stub implementation if necessary.
7. The app works **completely offline**. External services (translation, images) only optional,
   switchable off and never in the core path. No telemetry. The update check is **off** by default
   (`settings.UpdateCheck`) and never installs without a click from the user. The verb lookup on verben.de is
   **off** by default (`settings.VerbLookup`), sends only the typed verb and only runs from the settings window.

## Database

- Migrations: `internal/store/migrations/NNNN_short_description.sql`, embedded via `embed`,
  version state in `PRAGMA user_version`.
- **Never change existing migrations** – always append a new migration.
- On open: `PRAGMA foreign_keys = ON`, `PRAGMA journal_mode = WAL`.
- Timestamps as Unix seconds (UTC) in `INTEGER` columns.
- Language codes: ISO 639-1, lowercase (`de`, `en`, `uk`).
- Tests use a temporary database (`t.TempDir()`), **never** the real database under
  `~/Library/Application Support/GlossPop/`.

## Go conventions

- Formatting with `gofmt`/`goimports`.
- Wrap errors with context: `fmt.Errorf("load concept %d: %w", id, err)`. Do not swallow errors;
  `panic` only for programming errors.
- `context.Context` as the first argument for functions with I/O.
- No mutable global variables; dependencies via constructors (`New…`).
- Table-driven tests. Mandatory tests for: card selection, failed list (`due_seq`), distractors,
  scheduler (intervals, quiet hours, pause, waking from sleep), CSV import, migrations.
- Use new dependencies sparingly and briefly justify them in the PR or in the answer.

## Language

- Code, identifiers, code comments, commit messages and project documentation (`idea.md`, `AGENTS.md`, README,
  all `.md` files): **English**.
- Do not hard-code UI texts. They live in `frontend/i18n/de.json` (flat keys, `{name}` placeholders, plurals as
  `key.one`/`key.other`). Go: `i18n.Catalog.T("tray.quit")`. Pages load `/api/i18n.js` and `/i18n/i18n.js`, then use
  `data-i18n="key"`, `data-i18n-attr="aria-label:key"`, `data-i18n-html` (only for inline `<span class="mono">`),
  `i18n.t(key, {…})` and `i18n.tn(key, n)`. `go test ./frontend` fails on a missing or unused key.
  Not translated yet: the English validation errors of the HTTP API (the windows check input first) and data such
  as deck names (`Meine Wörter`, `Meine Verben`) and the grammar notation `(+Akk.)`.

## Definition of Done

- `go build ./...`, `go vet ./...` and `go test ./...` run without errors.
- New or changed logic has tests.
- If an open question was decided or a requirement changed, **idea.md is updated**
  (record the decision, tick off the question in §11).
- No database files, build artifacts or secrets checked in (`*.db`, `*.db-wal`, `*.db-shm`,
  `build/bin/`, `.env`).
- If the GUI was not actually started and checked, say so explicitly.

## Do not

- Do not introduce a cgo-based SQLite driver (e.g. `mattn/go-sqlite3`) without consultation.
- No API keys or credentials in code or repo.
- No network access in `quiz`, `scheduler` or `store`. Network exists only in `internal/updater` and
  `internal/verben` (opt-in verb lookup).
- No changes to existing migrations.
- Do not switch the GUI framework without consultation.
