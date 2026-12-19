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
  `cmd/glosspop-cli` und der Wails-Prototyp in `spike/wails-card/`.
- **M1 ist weitgehend umgesetzt** (Branch `feature/m1-scheduler`): `cmd/glosspop` (Menüleisten-App),
  `internal/scheduler`, `internal/app` (Kartenablauf + HTTP-API für Karte und Einstellungen),
  `internal/platform` (Autostart), Kartenseite `frontend/card/`. Das Einstellungsfenster speichert alle
  Einstellungen. Offen: manueller Test in der laufenden App (Panel-Fokus, idea.md §9, §11 Frage 6).
- **Dev-Modus** (`settings.DevMode`, Standard aus): nur damit gibt es „Karte jetzt zeigen“ im Menü;
  `app.Controller.ShowNow` lehnt ohne Dev-Modus ab (`ErrDevModeOff`). Sonst erscheinen Karten nur nach Zeitplan.
- **Auto-Update** (idea.md §8.8): `internal/updater`, in der App `cmd/glosspop/update.go`; der Schalter
  „automatisch suchen“ ist die Einstellung `update_check` im Einstellungsfenster.
- Noch Mockup im Einstellungsfenster: CSV-Import, Begriffe bearbeiten, Deck entfernen, Fehlerliste leeren,
  Backup, Tagesstatistik (M2). Nichts als vorhanden behaupten, was noch nicht angelegt ist.
- Offene Produktentscheidungen stehen in idea.md §11 – nicht stillschweigend anders entscheiden.

## Tech-Stack

| Bereich | Wahl |
|---|---|
| Sprache | Go (Version in `go.mod`), Modulpfad `glosspop` |
| GUI | Wails v3 (`github.com/wailsapp/wails/v3` v3.1.0) – nur in `cmd/glosspop` (und im Prototyp) |
| Frontend | Vanilla TypeScript + CSS in `frontend/` |
| Datenbank | SQLite über `modernc.org/sqlite` (cgo-frei) |
| Logging | `log/slog` |
| Tests | Standardpaket `testing` |

## Projektstruktur

✓ = vorhanden, sonst geplant.

```
cmd/glosspop/          ✓ Desktop-App (Wails): main.go, card.go (Kartenfenster = app.View), tray.go (Menü),
                         update.go (Updater-Anbindung)
cmd/glosspop-cli/      ✓ CLI: import, quiz, stats, settings – ohne GUI
internal/app/          ✓ ohne Wails: controller.go (Zeitplan → Karte → Antwort/Esc/Timeout, Pause, Dev-Modus),
                         api.go (HTTP unter /api/ für Karte und Einstellungsfenster), seed.go (Starter-Deck)
internal/quiz/         ✓ Lernlogik: Kartenauswahl, Distraktoren, Bewertung, Fehlerliste (keine I/O)
                         quiz.go (Typen, Repository-Interface), logic.go (reine Funktionen), service.go
internal/scheduler/    ✓ Intervalle, Ruhezeiten, Wochentage, Pause, Aufwachen (reine Logik, Zeit wird übergeben)
internal/settings/     ✓ Settings-Struct, Defaults, Validierung, Set(key, value)
internal/store/        ✓ einziger Ort mit SQL; implementiert quiz.Repository; migrations/ eingebettet
internal/importer/     ✓ CSV/TSV-Import (Format: idea.md §8.6)
internal/updater/      ✓ Selbst-Update (idea.md §8.8): version.go, checker.go (Feed + Download),
                         install_darwin.go (Bundle tauschen, Neustart), install_other.go (Stub)
internal/platform/     ✓ autostart_darwin.go (LaunchAgent), autostart_other.go (Stub)
frontend/              ✓ settings/ (Einstellungsfenster), card/ (Karte), embed.go (frontend.FS)
assets/                ✓ decks/basics.csv (Starter-Deck, eingebettet über assets.Decks, auch in Tests)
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

Die App lokal: `go build -o bin/glosspop ./cmd/glosspop`, starten mit `GLOSSPOP_DB=/tmp/gp.db bin/glosspop`
(ohne `GLOSSPOP_DB` die echte Datenbank). Zum Testen in der Wegwerf-DB `interval_min_minutes`/`interval_max_minutes`
auf 1 und `dev_mode` auf `true` setzen.

Releases entstehen in CI: Ein gepushter Tag `v*.*.*` startet `.github/workflows/release-macos.yml`
(`make check`, `make spike-test`, `make release-mac`, GitHub-Release). Tags nur auf Anweisung anlegen und pushen,
ein Tag veröffentlicht sofort ein Release. Das Release enthält `cmd/glosspop` (das Build-Skript nimmt es automatisch statt des Prototyps).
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
