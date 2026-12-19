# GlossPop

Vokabelkarten, die zwischendurch auftauchen: GlossPop läuft im Hintergrund (auf macOS in der Menüleiste)
und blendet alle paar Minuten eine kleine Karte mit einem Wort in der Lernsprache ein. Man wählt die
richtige Übersetzung oder das richtige Bild. Falsche Antworten kommen in eine Fehlerliste und werden nach
einigen Karten wiederholt. **Esc** schließt die Karte ohne Bewertung.

Go, SQLite, vollständig offline, keine Telemetrie. Zuerst für macOS, später auch Windows und Linux.

## Stand

| Teil | Stand |
|---|---|
| Lernlogik, Datenbank, CSV-Import, CLI (M0) | fertig, mit Tests |
| Wails-Prototyp der Karte (`spike/wails-card/`) | läuft; manueller Fokus-Test noch offen |
| Einstellungsfenster | klickbares Mockup ohne Speichern (`frontend/settings/`) |
| Desktop-App mit Zeitplan (M1) | noch nicht begonnen |
| Release für macOS bei neuem Tag | eingerichtet (GitHub Actions), liefert bis M1 den Prototyp aus |

Die eigentliche App gibt es also noch nicht. Ausprobieren lässt sich die Lernlogik über die CLI und
die Karte über den Prototyp, entweder selbst gebaut oder als Download unter
[Releases](https://github.com/mykytaserdiuk/glosspop/releases).

## Installation (macOS)

Läuft auf Apple Silicon und Intel, ab macOS 12. GlossPop erscheint als **„GP“ in der Menüleiste**, nicht im Dock.

### Mit dem Installationsskript (ohne Warnung)

GlossPop hat kein Apple-Developer-Zertifikat und ist nicht notarisiert. Ein Doppelklick auf eine im Browser
geladene Kopie endet deshalb mit „GlossPop“ nicht geöffnet. Das Skript `install-macos.sh` umgeht das:
Es kopiert die App nach „Programme“, entfernt die Quarantäne-Markierung des Browsers und startet GlossPop.

1. Unter [Releases](https://github.com/mykytaserdiuk/glosspop/releases) das DMG
   `GlossPop-VERSION-macos-universal.dmg`, seine `.sha256`-Datei (optional, für die Prüfung) und `install-macos.sh`
   herunterladen.
2. Im Terminal (`VERSION` durch die geladene Version ersetzen):
   ```bash
   bash ~/Downloads/install-macos.sh ~/Downloads/GlossPop-VERSION-macos-universal.dmg
   ```

Für Updates genauso. Eine laufende Kopie beendet das Skript vorher. Mit installierter und angemeldeter
GitHub-CLI (`gh auth login`) lädt es das neueste Release auch selbst: `bash install-macos.sh`. Ohne `gh` geht das
nur, wenn das Repository öffentlich ist.

### Per Hand

1. Unter [Releases](https://github.com/mykytaserdiuk/glosspop/releases) die Datei
   `GlossPop-VERSION-macos-universal.dmg` herunterladen und per Doppelklick öffnen.
2. Im Fenster `GlossPop` auf den Ordner **Programme** (Applications) ziehen, danach das Volume im Finder auswerfen.
3. GlossPop aus „Programme“ öffnen. macOS blockiert den ersten Start, Meldung mit „Fertig“ schließen.
4. **Systemeinstellungen → Datenschutz & Sicherheit**, nach unten scrollen, **„Dennoch öffnen“** wählen.
   Alternativ im Terminal: `xattr -dr com.apple.quarantine /Applications/GlossPop.app`

Dieselbe Anleitung liegt als „Falls GlossPop nicht startet.txt“ im DMG.

## Voraussetzungen

- macOS mit Xcode Command Line Tools (`xcode-select --install`)
- Go in der Version aus [`go.mod`](go.mod)
- `make`

Node/npm und die `wails3`-CLI werden nicht gebraucht.

## Schnellstart

Tests, `go vet` und Formatierung prüfen:

```bash
make check
```

CLI bauen und mit dem Starter-Deck üben. **Immer `-db` auf eine Wegwerf-Datenbank setzen.** Ohne `-db`
benutzt die CLI die echte Datenbank unter `~/Library/Application Support/GlossPop/`.

```bash
make cli
bin/glosspop-cli -db /tmp/gp.db import assets/decks/basics.csv
bin/glosspop-cli -db /tmp/gp.db quiz -n 5
bin/glosspop-cli -db /tmp/gp.db stats
bin/glosspop-cli -db /tmp/gp.db settings set target_lang en
```

Im Quiz wählt man mit `1`–`n` und Enter. Enter allein überspringt die Karte (wie Esc), `q` beendet.

## Prototyp der Karte

```bash
make spike
spike/wails-card/build/wailscard
```

Nach etwa 1,5 s erscheint eine Beispielkarte. Danach lebt die App nur als **„GP“ in der Menüleiste**.
Auf MacBooks mit Notch kann der Eintrag hinter der Notch verschwinden. Dann hilft ein Klick auf den
Schreibtisch. Über das Menü lassen sich Karten in verschiedenen Varianten zeigen und mit
**Einstellungen …** das Mockup des Einstellungsfensters öffnen.

| Variable | Wirkung |
|---|---|
| `WAILSCARD_NO_START_CARD=1` | keine Karte beim Start |
| `WAILSCARD_OPEN_SETTINGS=1` | Einstellungsfenster beim Start öffnen |
| `WAILSCARD_DEBUG=1` | ausführliches Log mit jeder Anfrage |

Details und Checkliste für den manuellen Test: [spike/wails-card/README.md](spike/wails-card/README.md).

## Mockup des Einstellungsfensters

Statisches HTML/CSS/JS ohne Build-Schritt. Im Browser öffnen:

```bash
open frontend/settings/index.html
```

Alle sieben Bereiche (Sprachen, Zeitplan, Lernen, Karte, Wörter, Statistik, System) sind bedienbar und
zeigen die Standardwerte, gespeichert wird nichts. Das Fenster folgt dem hellen oder dunklen
Erscheinungsbild von macOS.

## Release erstellen

Ein Versions-Tag löst den Workflow [`.github/workflows/release-macos.yml`](.github/workflows/release-macos.yml) aus:

```bash
git tag v0.1.0
git push origin v0.1.0
```

Der Workflow läuft auf einem macOS-Runner. Er führt `make check` und `make spike-test` aus, baut dann
`GlossPop.app` als Universal Binary, packt es in ein Disk-Image (DMG, mit Verknüpfung zu „Programme“) und
legt ein GitHub-Release mit dem DMG und seiner SHA-256-Prüfsumme an.
Den Text oben im Release liefert [`.github/release-notes.md`](.github/release-notes.md), darunter hängt GitHub
die Änderungen seit dem letzten Tag an. Tags mit Bindestrich (`v0.2.0-beta.1`) werden als Pre-Release
markiert.

Denselben Build gibt es lokal (Ergebnis in `dist/`, zum Ausprobieren `open dist/GlossPop.app`):

```bash
make release-mac VERSION=0.1.0
```

Bis M1 verpackt das Skript den Prototyp aus `spike/wails-card/`. Sobald es `cmd/glosspop` gibt, nimmt es
automatisch die Desktop-App.

## Projektstruktur

```
cmd/glosspop-cli/    CLI: import, quiz, stats, settings
internal/quiz/       Lernlogik ohne I/O: Kartenauswahl, Distraktoren, Fehlerliste
internal/store/      SQLite (einziger Ort mit SQL), Migrationen
internal/settings/   Einstellungen mit Standardwerten und Validierung
internal/importer/   CSV/TSV-Import
frontend/            HTML/CSS/JS der Fenster (bisher das Einstellungs-Mockup)
assets/decks/        Starter-Deck basics.csv (44 Begriffe, DE/UK/EN)
spike/wails-card/    Wails-v3-Prototyp der Karte (eigenes Go-Modul)
scripts/             build-macos-app.sh: GlossPop.app bauen, signieren, packen
                     install-macos.sh: installieren/aktualisieren ohne Gatekeeper-Sperre
.github/workflows/   release-macos.yml: Release bei neuem Versions-Tag
```

## Wörter importieren

CSV oder TSV, erste Zeile mit Sprachcodes (ISO 639-1), optional die Spalten `image`, `pos` und `tags`.
Synonyme werden mit `|` getrennt, Zeilen mit `#` sind Kommentare:

```csv
de,uk,en,pos,tags
der Hund,собака|пес,dog,noun,tiere
```

Das vollständige Format steht in [idea.md §8.6](idea.md).

## Weitere Dokumente

- [idea.md](idea.md): Produktidee, Lernlogik, Datenmodell, Roadmap, offene Fragen
- [TODO.md](TODO.md): konkrete nächste Aufgaben
- [AGENTS.md](AGENTS.md): Regeln für Mitwirkende und Coding-Agenten (Architektur, Konventionen, Befehle)
