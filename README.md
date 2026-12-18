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

Es gibt also noch **keine installierbare App**. Ausprobieren lässt sich die Lernlogik über die CLI und
die Karte über den Prototyp.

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
