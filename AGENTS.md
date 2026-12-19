# AGENTS.md – Hinweise für Coding-Agenten

Dieses Dokument richtet sich an KI-Coding-Agenten (Claude Code, Codex, Cursor, …) und an Menschen,
die am Projekt arbeiten. Produktidee, Lernlogik, Schema und Roadmap stehen in **[idea.md](idea.md)** –
dort zuerst nachlesen, bevor Anforderungen interpretiert werden. Die konkreten offenen Aufgaben stehen in
**[TODO.md](TODO.md)**; Erledigtes dort abhaken.

## Projekt in einem Satz

**GlossPop** ist eine Go-Desktop-App (zuerst macOS, Menüleiste), die in Intervallen eine Vokabelkarte
einblendet; man wählt die richtige Übersetzung oder das richtige Bild, falsche Antworten kommen in eine
Fehlerliste und werden nach X Karten wiederholt. Daten in SQLite, Einstellungen in einem eigenen Fenster.

## Status

- **M0 ist umgesetzt:** `settings`, `store` (SQLite + Migrationen), `importer` (CSV), `quiz` (Lernlogik),
  `cmd/glosspop-cli` und der Wails-Prototyp in `spike/wails-card/`. Offen aus M0 ist nur der manuelle Test des
  Prototyps (idea.md §9). Nächster Schritt: **M1** (Menüleisten-App, Scheduler, Kartenfenster).
- **Auto-Update ist umgesetzt** (idea.md §8.8): `internal/updater` und im Prototyp `spike/wails-card/update.go`.
  Das Release liefert dazu ZIP und `update.json`. Ab M1 zieht der Updater nach `internal/app`.
- `frontend/` enthält bisher nur das **Mockup des Einstellungsfensters** (`frontend/settings/`, statisches
  HTML/CSS/JS, speichert nichts) und `embed.go` (`frontend.FS`). Der Prototyp bindet es über
  `replace glosspop => ../..` ein und öffnet es mit dem Menüpunkt „Einstellungen …“.
- Noch nicht vorhanden: `cmd/glosspop`, `internal/app`, `internal/scheduler`, `internal/platform`.
  Nichts als vorhanden behaupten, was noch nicht angelegt ist.
- Offene Produktentscheidungen stehen in idea.md §11 – nicht stillschweigend anders entscheiden.

## Tech-Stack

| Bereich | Wahl |
|---|---|
| Sprache | Go (Version in `go.mod`), Modulpfad `glosspop` |
| GUI | Wails v3 (`github.com/wailsapp/wails/v3` v3.1.0) – bisher nur im Prototyp `spike/wails-card/`, ab M1 im Hauptmodul |
| Frontend | Vanilla TypeScript + CSS in `frontend/` |
| Datenbank | SQLite über `modernc.org/sqlite` (cgo-frei) |
| Logging | `log/slog` |
| Tests | Standardpaket `testing` |

## Projektstruktur

✓ = vorhanden, sonst geplant.

```
cmd/glosspop/          Desktop-App (main) – M1
cmd/glosspop-cli/      ✓ CLI: import, quiz, stats, settings – ohne GUI
internal/app/          Verdrahtung, Lebenszyklus, an die GUI gebundene Services – M1
internal/quiz/         ✓ Lernlogik: Kartenauswahl, Distraktoren, Bewertung, Fehlerliste (keine I/O)
                         quiz.go (Typen, Repository-Interface), logic.go (reine Funktionen), service.go
internal/scheduler/    Intervalle, Ruhezeiten, Pause (Clock-Interface) – M1
internal/settings/     ✓ Settings-Struct, Defaults, Validierung, Set(key, value)
internal/store/        ✓ einziger Ort mit SQL; implementiert quiz.Repository; migrations/ eingebettet
internal/importer/     ✓ CSV/TSV-Import (Format: idea.md §8.6)
internal/updater/      ✓ Selbst-Update (idea.md §8.8): version.go, checker.go (Feed + Download),
                         install_darwin.go (Bundle tauschen, Neustart), install_other.go (Stub)
internal/platform/     OS-spezifisch: *_darwin.go, *_windows.go, *_linux.go – M1
frontend/              ✓ settings/ (Mockup Einstellungsfenster), embed.go (frontend.FS); Karte – M1
assets/decks/          ✓ Starter-Deck basics.csv (wird auch in Tests verwendet)
spike/wails-card/      ✓ Wails-Prototyp, eigenes Go-Modul, nicht Teil von `go test ./...`
scripts/               ✓ build-macos-app.sh: Universal-GlossPop.app + DMG + Update-ZIP + update.json nach dist/
                         install-macos.sh: installiert/aktualisiert ohne Gatekeeper-Sperre (hängt am Release)
.github/workflows/     ✓ release-macos.yml: Release bei Tag `v*.*.*` (macOS-Runner)
build/                 Icons, Plattform-Ressourcen – M4
```

## Befehle

Task-Runner ist das `Makefile` (`make help` zeigt alle Ziele):

| Befehl | Zweck |
|---|---|
| `make check` | `fmt-check` + `vet` + `test` – vor jedem „fertig“ ausführen |
| `make test` / `make test-race` | alle Tests (mit Race-Detector) |
| `make cli` | `bin/glosspop-cli` bauen |
| `make spike` / `make spike-test` | Wails-Prototyp bauen bzw. testen |
| `make lint` | `golangci-lint run` (noch nicht installiert, keine Konfiguration) |
| `make release-mac VERSION=0.1.0` | `GlossPop.app` (Universal) bauen, ad-hoc signieren, DMG + SHA-256 + Update-ZIP nach `dist/`; `update.json` nur mit `UPDATE_DOWNLOAD_URL` |

Geplant ab M1: `dev` (App mit Live-Reload).

Releases entstehen in CI: Ein gepushter Tag `v*.*.*` startet `.github/workflows/release-macos.yml`
(`make check`, `make spike-test`, `make release-mac`, GitHub-Release). Tags nur auf Anweisung anlegen und pushen,
ein Tag veröffentlicht sofort ein Release. Bis M1 enthält das Release den Prototyp aus `spike/wails-card/`.
Es gibt **kein Apple-Developer-Konto** (idea.md §11 Frage 9): keine Notarisierung vorschlagen oder einbauen.
Installiert wird über `scripts/install-macos.sh` oder „Dennoch öffnen“.

CLI zum Ausprobieren – **immer mit `-db` auf eine Wegwerf-Datenbank**, ohne `-db` wird die echte Datenbank
unter `~/Library/Application Support/GlossPop/` benutzt:

```bash
bin/glosspop-cli -db /tmp/gp.db import assets/decks/basics.csv
bin/glosspop-cli -db /tmp/gp.db quiz -n 5
bin/glosspop-cli -db /tmp/gp.db stats
bin/glosspop-cli -db /tmp/gp.db settings set target_lang en
```

## Architekturregeln

1. **Kernlogik kennt keine GUI.** `internal/quiz` und `internal/scheduler` importieren weder Wails noch
   `internal/store`. Abhängigkeiten laufen über kleine Interfaces, die im **konsumierenden** Paket definiert werden.
2. **Zeit und Zufall werden injiziert** (`Clock`-Interface, `*rand.Rand`), damit Tests deterministisch sind.
   Kein direktes `time.Now()` oder globales `rand` in `quiz`/`scheduler`.
3. **SQL nur in `internal/store`.**
4. **Das Frontend bewertet nicht.** Es zeigt die Karte, schickt die gewählte Option-ID und bekommt das Ergebnis
   (`correct`, `correctOptionID`) vom Go-Backend. Die richtige Antwort wird erst nach der Antwort übertragen.
5. **Einstellungen** liegen in SQLite (Tabelle `settings`) und werden über ein typisiertes Go-Struct mit
   Defaults gelesen und validiert. Keine zweite Konfigurationsdatei.
6. **Plattform-Code** steckt hinter einem Interface in `internal/platform` mit Dateien pro OS (Build-Tags über
   Dateinamen). Windows und Linux müssen immer **kompilierbar** bleiben – notfalls mit Stub-Implementierung.
7. Die App funktioniert **vollständig offline**. Externe Dienste (Übersetzung, Bilder) nur optional,
   abschaltbar und nie im Kernpfad. Keine Telemetrie. Die Update-Suche ist standardmäßig **aus**
   (`settings.UpdateCheck`) und installiert nie ohne Klick des Nutzers.

## Datenbank

- Migrationen: `internal/store/migrations/NNNN_kurze_beschreibung.sql`, eingebettet via `embed`,
  Versionsstand in `PRAGMA user_version`.
- **Bereits vorhandene Migrationen nie ändern** – immer eine neue Migration anhängen.
- Beim Öffnen: `PRAGMA foreign_keys = ON`, `PRAGMA journal_mode = WAL`.
- Zeitstempel als Unix-Sekunden (UTC) in `INTEGER`-Spalten.
- Sprachcodes: ISO 639-1, kleingeschrieben (`de`, `en`, `uk`).
- Tests verwenden eine temporäre Datenbank (`t.TempDir()`), **nie** die echte Datenbank unter
  `~/Library/Application Support/GlossPop/`.

## Go-Konventionen

- Formatierung mit `gofmt`/`goimports`.
- Fehler mit Kontext wrappen: `fmt.Errorf("load concept %d: %w", id, err)`. Fehler nicht verschlucken;
  `panic` nur bei Programmierfehlern.
- `context.Context` als erstes Argument bei Funktionen mit I/O.
- Keine veränderlichen globalen Variablen; Abhängigkeiten über Konstruktoren (`New…`).
- Tabellengetriebene Tests. Pflicht-Tests für: Kartenauswahl, Fehlerliste (`due_seq`), Distraktoren,
  Scheduler (Intervalle, Ruhezeiten, Pause, Aufwachen aus dem Ruhezustand), CSV-Import, Migrationen.
- Neue Abhängigkeiten sparsam einsetzen und im PR bzw. in der Antwort kurz begründen.

## Sprache

- Code, Bezeichner, Code-Kommentare und Commit-Messages: **Englisch**.
- Projektdokumentation (`idea.md`, `AGENTS.md`, README): **Deutsch**.
- UI-Texte nicht hart codieren, sondern über i18n-Dateien (spätestens ab M2).

## Definition of Done

- `go build ./...`, `go vet ./...` und `go test ./...` laufen fehlerfrei.
- Neue oder geänderte Logik hat Tests.
- Wurde eine offene Frage entschieden oder eine Anforderung geändert, ist **idea.md aktualisiert**
  (Entscheidung eintragen, Frage in §11 abhaken).
- Keine Datenbankdateien, Build-Artefakte oder Secrets eingecheckt (`*.db`, `*.db-wal`, `*.db-shm`,
  `build/bin/`, `.env`).
- Wenn die GUI nicht tatsächlich gestartet und geprüft wurde, wird das ausdrücklich gesagt.

## Nicht tun

- Keinen cgo-basierten SQLite-Treiber einführen (z. B. `mattn/go-sqlite3`) ohne Rücksprache.
- Keine API-Keys oder Zugangsdaten in Code oder Repo.
- Kein Netzwerkzugriff in `quiz`, `scheduler` oder `store`. Netzwerk gibt es nur in `internal/updater`.
- Keine Änderungen an bestehenden Migrationen.
- Das GUI-Framework nicht ohne Rücksprache wechseln.
