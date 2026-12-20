# GlossPop – Vokabelkarten, die zwischendurch auftauchen

> Status: M0 umgesetzt (Kernlogik, Datenbank, CSV-Import, CLI, Wails-Prototyp) · Stand: 17.12.2026
> Offen aus M0: manueller Test des Prototyps (Fokus, Vollbild, Spaces – siehe §9). Noch keine Desktop-App.
> Dieses Dokument ist die Quelle der Wahrheit für Anforderungen und Entscheidungen.

## 1. Kurzbeschreibung

GlossPop ist eine kleine Desktop-App, die im Hintergrund läuft (auf macOS in der Menüleiste) und
**in regelmäßigen Abständen eine Lernkarte** einblendet:

- Die Karte zeigt ein **Wort in der Lernsprache**.
- Darunter stehen **mehrere Antwortoptionen**: entweder **Übersetzungen** oder **Bilder**.
- Ein Klick auf die **richtige** Option → kurzes positives Feedback, die Karte verschwindet.
- Ein Klick auf eine **falsche** Option → die richtige Antwort wird markiert, die Karte verschwindet,
  und das Wort landet in der **Fehlerliste**. Nach **X** weiteren Karten kommt es erneut.
- **Esc** → die Karte verschwindet sofort, ohne Bewertung.

Lernen „nebenbei“: kein eigenes Lernprogramm öffnen, sondern alle paar Minuten ein Wort.

Technik: **Go**, Datenbank **SQLite**, eigenes **Einstellungsfenster**, Builds für mehrere
Betriebssysteme – **zuerst macOS** (MacBook).

## 2. Ziele und Nicht-Ziele

### Ziele (MVP)

- Läuft dauerhaft und unauffällig im Hintergrund (Menüleisten-Icon, kein Dock-Icon).
- Blendet in einstellbaren Intervallen eine Karte ein; Ruhezeiten und Pause sind möglich.
- Zwei Kartentypen: **Übersetzung wählen** und **Bild wählen**.
- Fehlerliste mit Wiederholung nach X Karten.
- Lernsprache und Übersetzungssprache frei wählbar und jederzeit umschaltbar.
- Wörter importieren (CSV) und im Einstellungsfenster verwalten.
- Alles lokal in SQLite, funktioniert vollständig **offline**, keine Telemetrie.
- Ein Build-Befehl erzeugt eine startbare macOS-App (`.app`).

### Nicht-Ziele (vorerst)

- Kein vollwertiges Spaced-Repetition-System wie Anki (kommt eventuell später, siehe §12).
- Keine Cloud, kein Konto, keine Synchronisation.
- Keine Mobile-Apps.
- Keine automatische Übersetzung im MVP.

## 3. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Lernsprache** (`target_lang`) | Die Sprache, die gelernt wird. Das Wort auf der Karte steht in dieser Sprache. |
| **Übersetzungssprache** (`source_lang`) | Die Sprache, in der die Antwortoptionen stehen (meist die Muttersprache). |
| **Sprachpaar** | Kombination aus Lern- und Übersetzungssprache, z. B. `de → uk`. |
| **Begriff** (`concept`) | Eine Bedeutung, unabhängig von der Sprache, z. B. „Hund“. Hat Wörter in mehreren Sprachen und optional ein Bild. |
| **Wort** (`term`) | Die Schreibweise eines Begriffs in einer Sprache, z. B. `de: der Hund`, `uk: собака`. |
| **Karte** | Eine konkrete Abfrage: Frage + Antwortoptionen. |
| **Distraktor** | Eine falsche Antwortoption. |
| **Fehlerliste** | Begriffe, die falsch beantwortet wurden und bald wiederholt werden. |
| **X** (`retry_after`) | Nach wie vielen beantworteten Karten eine Fehlerkarte wieder auftaucht. |

## 4. Ablauf aus Nutzersicht

1. App starten (oder automatisch beim Login). Es erscheint nur ein Icon in der Menüleiste.
2. Nach Ablauf des Intervalls erscheint eine Karte (Standard: oben rechts, über allen Fenstern).
3. Reaktion:
   - **richtige Option** → grünes Aufleuchten (~0,4 s), Karte verschwindet.
   - **falsche Option** → gewählte Option rot, richtige grün; nach ~2 s (oder Klick/Esc) verschwindet die Karte.
     Der Begriff kommt in die Fehlerliste.
   - **Esc** → Karte verschwindet sofort, keine Bewertung.
   - **keine Reaktion** (Timeout, z. B. 30 s) → wie Esc.
4. Das nächste Intervall beginnt.

Menüleisten-Menü: Anzeige „Nächste Karte gegen 14:35“ · **Pause** (30 Min. / 1 Std. / bis morgen / bis auf Weiteres) ·
**Einstellungen…** · **Beenden**. **Karte jetzt zeigen** gibt es nur im **Entwicklermodus** (Einstellung
`dev_mode`, Standard aus, entschieden 20.12.2026): Ohne ihn lässt sich keine Karte selbst aufrufen, sie kommen
nur nach Zeitplan. Die Statistik steht im Einstellungsfenster.

### Skizze der Karte

```
┌───────────────────────────────────────┐
│ DE → UK                        ✕ Esc  │
│                                       │
│          der Schmetterling            │
│                                       │
│   [1] метелик        [2] бджола       │
│   [3] жук            [4] мураха       │
└───────────────────────────────────────┘
```

Im Bildmodus stehen statt der Wörter vier Bilder im 2×2-Raster.
Bedienung mit Maus oder mit den Tasten **1–4**; **Esc** schließt.

### Zustände einer Karte

```mermaid
stateDiagram-v2
    state "Warten" as Idle
    state "Karte sichtbar" as Visible
    state "Feedback richtig" as Correct
    state "Feedback falsch" as Wrong

    [*] --> Idle
    Idle --> Visible: Intervall abgelaufen / "Karte jetzt zeigen" (nur Entwicklermodus)
    Visible --> Correct: richtige Option
    Visible --> Wrong: falsche Option
    Visible --> Idle: Esc / Timeout
    Correct --> Idle: nach ca. 0,4 s
    Wrong --> Idle: nach ca. 2 s, Klick oder Esc (Begriff in Fehlerliste)
```

## 5. Lernlogik

### 5.1 Auswahl der nächsten Karte

Reihenfolge der Prioritäten:

1. **Fällige Fehlerkarte** – die älteste fällige Karte aus der Fehlerliste.
2. **Neuer Begriff** – noch nie gezeigt, solange das Tageslimit für neue Wörter (Standard 10) nicht erreicht ist.
   Neue Begriffe kommen in Deck-Reihenfolge. Gibt es auch bekannte Begriffe, wird nur mit 1/3 Wahrscheinlichkeit
   ein neuer gewählt, damit Wiederholung und Neues sich mischen.
3. **Bekannter Begriff** – gewichtet zufällig: `Gewicht = (1 + 4 × Fehlerquote) × (1 + Tage seit letzter Anzeige)`,
   Tage gedeckelt bei 7. Höhere Fehlerquote und länger nicht gezeigt → höhere Chance.
4. **Notlösung** – greift nichts davon (z. B. sehr kleines Deck), wird alles außer dem zuletzt gezeigten Begriff erlaubt.
   Ist auch das leer, erscheint keine Karte.

Zusätzlich:

- Derselbe Begriff erscheint nicht zweimal hintereinander (Puffer der letzten ~5 Begriffe).
- Es kommen nur Begriffe infrage, die für das aktive Sprachpaar vollständig sind
  (Wort in beiden Sprachen; im Bildmodus: Wort in der Lernsprache + Bild).

### 5.2 Fehlerliste und Wiederholung nach X

Statt in jeder Fehlerkarte einen Zähler herunterzuzählen, gibt es einen globalen Zähler
`answered_seq` (Anzahl aller **beantworteten** Karten):

- Falsche Antwort → Eintrag in `failed_queue` mit `due_seq = answered_seq + X` (Standard X = 5).
- Eine Fehlerkarte ist fällig, wenn `answered_seq >= due_seq`.
- Wird sie bei der Wiederholung **richtig** beantwortet → raus aus der Fehlerliste
  (einstellbar: erst nach N richtigen Antworten in Folge, Standard N = 1).
- Wird sie wieder **falsch** beantwortet → `due_seq` wird neu gesetzt.
- **Esc und Timeout** zählen nicht als beantwortet und erhöhen `answered_seq` nicht (Annahme, siehe §11).
- Eine wiederholte Karte kann dezent als „Wiederholung“ markiert werden.

### 5.3 Distraktoren (falsche Optionen)

- Standard: 4 Optionen (einstellbar 2–6), davon 1 richtig.
- Distraktoren kommen bevorzugt aus demselben Deck und mit derselben Wortart (`pos`), falls bekannt.
- Keine doppelten Texte (bzw. Bilder) unter den Optionen; kein Synonym der richtigen Antwort.
- Reihenfolge der Optionen zufällig.
- Gibt es zu wenige Kandidaten, wird die Anzahl der Optionen reduziert (mindestens 2), sonst wird der Kartentyp übersprungen.

### 5.4 Kartentypen

| Typ (`mode`) | Frage | Optionen | MVP |
|---|---|---|---|
| `translate` | Wort in Lernsprache | Wörter in Übersetzungssprache | ja |
| `image` | Wort in Lernsprache | Bilder | ja (M3) |
| `reverse` | Wort in Übersetzungssprache | Wörter in Lernsprache | später |
| `image_reverse` | Bild | Wörter in Lernsprache | später |

In den Einstellungen wählbar: nur Übersetzung, nur Bild oder Mix (mit Anteil).

## 6. Sprachen

- Sprachen werden als ISO-639-1-Codes gespeichert (`de`, `en`, `uk`, `pl`, …).
- Die Daten sind **pro Begriff** organisiert (ein Begriff hat Wörter in vielen Sprachen). Dadurch funktioniert
  ein Deck für jedes Sprachpaar, für das Wörter vorhanden sind, und das Umschalten ist trivial.
- Der Lernfortschritt wird **pro Sprachpaar und Kartentyp** gespeichert. Ein Wechsel von `de → uk`
  zu `en → uk` beginnt also mit eigenem Fortschritt, der alte bleibt erhalten.
- Im Einstellungsfenster: Auswahl von Lern- und Übersetzungssprache, Knopf „Tauschen“, Anzeige,
  wie viele Begriffe für das gewählte Paar verfügbar sind.
- Die Sprache der App-Oberfläche ist davon unabhängig (siehe §11).

## 7. Einstellungsfenster

| Bereich | Einstellungen (Standardwert) |
|---|---|
| **Sprachen** | Lernsprache, Übersetzungssprache, Tauschen |
| **Zeitplan** | Intervall min./max. (10–20 Min., zufällig dazwischen), Ruhezeiten (22:00–08:00), aktive Wochentage, Timeout der Karte (30 s) |
| **Lernen** | Kartentypen bzw. Mix, Anzahl Optionen (4), X = Wiederholung nach (5), richtige Antworten zum Verlassen der Fehlerliste (1), neue Wörter pro Tag (10) |
| **Karte** | Position (oben rechts / Mitte / …), Größe (Klein / Mittel / Groß), Dauer des Fehler-Feedbacks (2 s) |
| **Wörter** | Decks, CSV-Import, Begriff hinzufügen/bearbeiten/löschen, Bild zuweisen, Fehlerliste ansehen/leeren |
| **Statistik** | gezeigt / richtig / falsch, Quote pro Tag, aktuelle Fehlerliste, Serie (Tage in Folge) |
| **System** | Autostart beim Login, Speicherort der Datenbank, Backup/Export, Updates: automatisch suchen (Standard aus), „Nach Updates suchen …“ (§8.8) |

Alle Einstellungen liegen in der SQLite-Datenbank (Tabelle `settings`), nicht in einer separaten Datei.

**Umsetzung** (Stand 20.12.2026): `frontend/settings/`, über „Einstellungen …“ in der Menüleiste. Jede Änderung
wird sofort gespeichert (`PUT /api/settings`, Validierung in Go) und wirkt ohne Neustart; ein neuer Zeitplan plant
die nächste Karte neu. Entscheidungen gegenüber der Tabelle oben:

- Symbolleiste mit einem Knopf pro Bereich statt Seitenleiste – das übliche macOS-Muster für Einstellungsfenster.
- Das Fenster schließt sich (wird ausgeblendet), sobald man in eine andere App wechselt: Ohne Dock-Icon und
  Cmd+Tab fände man es hinter anderen Fenstern sonst nur über die Menüleiste wieder. Dialoge von GlossPop selbst
  (z. B. Update-Suche) lassen es offen. Beim nächsten Öffnen erscheint der zuletzt gezeigte Bereich.
- **Theme** entfällt in der Oberfläche: Karte und Fenster folgen dem Erscheinungsbild von macOS (HIG „Dark Mode“).
  Der Schlüssel `theme` bleibt vorerst in `settings`, wird aber nicht benutzt.
- Schalter „Nachts keine Karten zeigen“ = Ruhezeiten an/aus (aus speichert `quiet_from`/`quiet_to` leer).
- Neue Einstellung `card_size` (`small`/`medium`/`large`, Standard `medium`).
- Neue Einstellung `dev_mode` (Bereich System → Entwickler), siehe §4.
- „Beim Anmelden starten“ legt einen LaunchAgent an (`~/Library/LaunchAgents/<Bundle-ID>.plist`), nur in der
  installierten `GlossPop.app`, nicht im Entwicklungs-Build.
- Noch ohne Funktion (M2): CSV-Import, Begriffe hinzufügen/bearbeiten, Deck entfernen, Fehlerliste leeren, Backup,
  Tagesstatistik und Serie. Wortliste, Fehlerliste und Gesamtstatistik zeigen echte Daten.

## 8. Technik

### 8.1 Stack

| Bereich | Wahl | Begründung |
|---|---|---|
| Sprache | Go (aktuelle stabile Version) | Vorgabe; ein Binary pro OS |
| GUI | **Wails v3** (v3.1.0, stabil seit 01.11.2026; Prototyp in `spike/wails-card/`) | Tray/Menüleiste, mehrere Fenster, rahmenlose Always-on-top-Fenster, nicht-aktivierendes Panel auf macOS, UI in HTML/CSS → schöne Karten leicht umsetzbar, nutzt die System-WebView |
| Frontend | Vanilla TypeScript + CSS (Svelte, falls die Einstellungen komplex werden) | wenig Abhängigkeiten |
| Datenbank | SQLite über `modernc.org/sqlite` | reines Go, kein cgo für die DB → einfachere Builds für Windows/Linux |
| Migrationen | eingebettete SQL-Dateien (`embed`), Stand über `PRAGMA user_version` | keine zusätzliche Bibliothek nötig |
| Logging | `log/slog` | Standardbibliothek |
| Tests | `testing`, tabellengetrieben, Fake-Clock | Kernlogik ohne GUI testbar |

#### GUI-Alternativen (Entscheidung in M0 bestätigen)

| Option | Vorteile | Nachteile |
|---|---|---|
| **Wails v3** | Tray, Multi-Window, Frameless, Always-on-top, Fensterposition, `NSPanel` (nicht-aktivierend); Web-UI; reines HTML ohne Node-Build möglich | für `ExecJS`/Events wird `/wails/runtime.js` geladen (kommt aus dem Go-Modul, kein npm); Fokus an vorherige App zurückgeben braucht eigenen cgo-Zusatz |
| Wails v2 | stabil | nur ein Fenster, kein Tray → passt schlecht |
| Fyne | reines Go, eine Codebasis, einfach | Always-on-top und Fensterpositionierung (nach bisherigem Stand) nicht vorgesehen → Popup-Karte schwierig |
| Gio | reines Go, sehr flexibel | sehr low-level, viel Handarbeit für Tray und Fenster |
| Nativ pro OS (cgo/Objective-C) | beste Integration | eigener Code je Betriebssystem |

Wichtig: Die Kernlogik (Auswahl, Fehlerliste, Scheduler, Datenbank) kennt die GUI nicht. So bleibt ein
Wechsel des GUI-Frameworks möglich.

### 8.2 Architektur

```
┌──────────────────────────────────────────────────────────────┐
│ UI (Wails): Menüleiste · Kartenfenster · Einstellungsfenster   │
│             Frontend (HTML/CSS/TS) zeigt nur an, bewertet nicht│
└───────────────────────────┬──────────────────────────────────┘
                            │ Service-Methoden (Bindings)
┌───────────────────────────▼──────────────────────────────────┐
│ internal/app – verbindet Scheduler, Quiz, Store; Lebenszyklus │
└──────┬──────────────────────┬─────────────────────┬──────────┘
       │                      │                     │
┌──────▼───────┐   ┌──────────▼─────────┐   ┌───────▼────────┐
│ scheduler    │   │ quiz               │   │ settings       │
│ wann kommt   │   │ Auswahl, Distrak-  │   │ typisiertes    │
│ die nächste  │   │ toren, Bewertung,  │   │ Struct +       │
│ Karte (Clock)│   │ Fehlerliste        │   │ Defaults       │
└──────────────┘   └──────────┬─────────┘   └───────┬────────┘
                              │ Interfaces           │
                   ┌──────────▼──────────────────────▼────────┐
                   │ store – SQLite, Migrationen, Repositories │
                   └──────────────────────────────────────────┘
```

Ablauf einer Karte:

1. `scheduler` meldet „fällig“ → `app.ShowNextCard()`.
2. `quiz.Next()` wählt Begriff und Distraktoren → liefert ein `Card`-DTO
   (`id`, `mode`, `prompt`, `options[]`, `isRepeat`) – **ohne** Kennzeichnung der richtigen Antwort.
3. Das Kartenfenster wird angezeigt.
4. Klick → `app.Answer(cardID, optionID)` → `quiz.Evaluate()` → Ergebnis `{correct, correctOptionID}`;
   `store` aktualisiert Fortschritt, Fehlerliste und Log.
5. Frontend zeigt Feedback und schließt die Karte; `scheduler` plant das nächste Intervall.

### 8.3 Paketstruktur

✓ = existiert seit M0; alles andere ist geplant.

```
glosspop/
├── cmd/
│   ├── glosspop/          # Desktop-App (main) – ab M1
│   └── glosspop-cli/      # ✓ CLI: Import, Quiz im Terminal, Statistik, Einstellungen
├── internal/
│   ├── app/               # ✓ Kartenablauf (Controller), HTTP-API für die Seiten, Starter-Deck – ohne Wails
│   ├── quiz/              # ✓ reine Lernlogik, keine I/O
│   ├── scheduler/         # ✓ Intervalle, Ruhezeiten, Wochentage, Pause, Aufwachen
│   ├── settings/          # ✓ Settings-Struct, Defaults, Validierung
│   ├── store/             # ✓ SQLite-Zugriff
│   │   └── migrations/    # ✓ 0001_init.sql
│   ├── importer/          # ✓ CSV/TSV-Import
│   └── platform/          # ✓ Autostart (LaunchAgent) – *_darwin.go, Stub für andere OS
├── frontend/              # ✓ settings/ (Einstellungsfenster), card/ (Karte), embed.go
├── assets/
│   ├── decks/             # ✓ Starter-Deck basics.csv (de/uk/en, 44 Begriffe)
│   └── icons/
├── spike/wails-card/      # ✓ Wails-Prototyp (eigenes Go-Modul, wird nicht ausgeliefert)
├── build/                 # Info.plist, .icns, Windows-Ressourcen – ab M4
├── Makefile               # ✓
├── idea.md
├── AGENTS.md
└── CLAUDE.md
```

### 8.4 Datenbankschema

Maßgeblich ist `internal/store/migrations/` (Stand: `0001_init.sql`). Überblick:

```sql
-- Zeitstempel: Unix-Sekunden (UTC) als INTEGER. Sprachcodes: ISO 639-1.

CREATE TABLE decks (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL
);

CREATE TABLE concepts (
  id         INTEGER PRIMARY KEY,
  deck_id    INTEGER NOT NULL REFERENCES decks(id) ON DELETE CASCADE,
  import_key TEXT NOT NULL,       -- "<sprache>:<hauptwort>" der ersten Sprachspalte; UNIQUE(deck_id, import_key)
  image_path TEXT,                -- relativ zum Bilderordner
  pos        TEXT,                -- Wortart (noun, verb, …) für passende Distraktoren
  tags       TEXT,
  created_at INTEGER NOT NULL
);

CREATE TABLE terms (
  id         INTEGER PRIMARY KEY,
  concept_id INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  lang       TEXT NOT NULL,
  text       TEXT NOT NULL,
  is_primary INTEGER NOT NULL DEFAULT 1,  -- 0 = Synonym
  note       TEXT,                         -- Artikel, Aussprache, Beispielsatz
  UNIQUE (concept_id, lang, text)
);
CREATE INDEX idx_terms_lang ON terms(lang, concept_id);

CREATE TABLE progress (
  concept_id    INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  target_lang   TEXT NOT NULL,
  source_lang   TEXT NOT NULL,
  mode          TEXT NOT NULL,     -- translate | image | …
  times_shown   INTEGER NOT NULL DEFAULT 0,
  times_correct INTEGER NOT NULL DEFAULT 0,
  times_wrong   INTEGER NOT NULL DEFAULT 0,
  first_shown_at INTEGER,          -- für das Tageslimit neuer Wörter
  last_shown_at INTEGER,
  PRIMARY KEY (concept_id, target_lang, source_lang, mode)
);

CREATE TABLE failed_queue (
  concept_id     INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  target_lang    TEXT NOT NULL,
  source_lang    TEXT NOT NULL,
  mode           TEXT NOT NULL,
  due_seq        INTEGER NOT NULL,  -- fällig, wenn answered_seq >= due_seq
  correct_streak INTEGER NOT NULL DEFAULT 0,
  added_at       INTEGER NOT NULL,
  PRIMARY KEY (concept_id, target_lang, source_lang, mode)
);

CREATE TABLE answer_log (
  id                INTEGER PRIMARY KEY,
  concept_id        INTEGER NOT NULL REFERENCES concepts(id) ON DELETE CASCADE,
  target_lang       TEXT NOT NULL,
  source_lang       TEXT NOT NULL,
  mode              TEXT NOT NULL,
  result            TEXT NOT NULL,   -- correct | wrong | dismissed | timeout
  chosen_concept_id INTEGER,
  response_ms       INTEGER,
  shown_at          INTEGER NOT NULL
);

CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL              -- JSON-kodiert
);

CREATE TABLE meta (
  key   TEXT PRIMARY KEY,          -- z. B. answered_seq
  value TEXT NOT NULL
);
```

Verbindung: `PRAGMA foreign_keys = ON`, `PRAGMA journal_mode = WAL`.

### 8.5 Speicherort der Daten

Über `os.UserConfigDir()` + `GlossPop/`:

- macOS: `~/Library/Application Support/GlossPop/glosspop.db`, Bilder in `…/GlossPop/images/`
- Windows: `%AppData%\GlossPop\`
- Linux: `~/.config/GlossPop/`

Bilder werden dem Frontend über einen eigenen Asset-Handler (`/images/…`) aus diesem Ordner bereitgestellt.

### 8.6 Import-Format (CSV/TSV)

UTF-8, Trennzeichen `,` `;` oder Tab (automatisch erkannt). Kopfzeile = Sprachcodes plus optionale Spalten
`image`, `pos`, `tags`. Synonyme mit `|` trennen – das erste Wort ist das Hauptwort.

```csv
de,uk,en,image,pos,tags
der Hund,собака|пес,dog,images/dog.png,noun,tiere
die Katze,кішка|кіт,cat,images/cat.png,noun,tiere
laufen,бігти,to run,,verb,bewegung
```

Ein Deck pro Datei (Dateiname = Deckname, änderbar). Erneuter Import aktualisiert statt zu duplizieren.

### 8.7 Build und Verteilung

- **macOS** (zuerst): `darwin/arm64` und `darwin/amd64`, zusammengeführt per `lipo` zu einem
  Universal Binary in einem `.app`-Bundle. `Info.plist` mit `LSUIElement = true` (nur Menüleiste, kein Dock-Icon).
  - Für den eigenen Rechner reicht Ad-hoc-Signierung.
  - Für die Weitergabe: Signierung mit Developer-ID und Notarisierung (Apple-Developer-Konto), sonst
    blockiert Gatekeeper den Start.
- **Windows**: `.exe` (später Installer). Benötigt die WebView2-Runtime (auf Windows 11 vorinstalliert).
- **Linux**: Binary bzw. AppImage; benötigt WebKitGTK.
- Cross-Compiling ist mit cgo (WebView) mühsam → jedes OS nativ bauen, später per CI-Matrix
  (z. B. GitHub Actions mit macOS-, Windows- und Linux-Runnern).
- Version per `-ldflags "-X main.version=…"`.
- **Umgesetzt für macOS** (Stand 18.12.2026): `scripts/build-macos-app.sh VERSION` baut beide Architekturen,
  führt sie per `lipo` zusammen, erzeugt `GlossPop.app` (Bundle-ID `io.github.mykytaserdiuk.glosspop`,
  `LSUIElement`, ab macOS 12), signiert ad-hoc und erzeugt per `hdiutil` das Disk-Image `GlossPop-VERSION-macos-universal.dmg`
  (App + Verknüpfung zu `/Applications`, HFS+, zlib-komprimiert) + SHA-256.
  Ein Tag `v*.*.*` startet den Workflow `.github/workflows/release-macos.yml`, der daraus ein GitHub-Release
  macht (Tags mit Bindestrich als Pre-Release). Bis M1 wird der Prototyp verpackt.
- **Ohne Apple-Developer-ID** (Frage 9, §11): Releases bleiben ad-hoc signiert und nicht notarisiert. Gatekeeper
  blockiert deshalb jede im Browser geladene Kopie, weil der Browser sie mit `com.apple.quarantine` markiert.
  Zwei Wege:
  - `scripts/install-macos.sh` (hängt an jedem Release): installiert/aktualisiert aus dem DMG nach `/Applications`,
    prüft die SHA-256, entfernt die Quarantäne-Markierung und startet die App. Mit `gh` lädt es das Release
    selbst; `curl` geht nur bei öffentlichem Repository. Dateien, die über curl/gh geladen werden, tragen keine
    Quarantäne-Markierung, und `bash skript.sh` prüft sie bei Skripten nicht.
  - Per Hand: „Dennoch öffnen“ in Systemeinstellungen → Datenschutz & Sicherheit, oder `xattr -dr
    com.apple.quarantine`. Die Anleitung liegt als „Falls GlossPop nicht startet.txt“ im DMG.
- **Updates** danach: Der In-App-Updater (§8.8) lädt ohne Browser und damit ohne Quarantäne-Markierung.

### 8.8 Auto-Update

Umgesetzt am 19.12.2026 in `internal/updater` und im Prototyp (`spike/wails-card/update.go`). Vorbild sind GoLand
und Claude Code: Die App fragt selbst nach einer neuen Version, installiert sie aber erst nach einem Klick.

- **Feed:** Jedes Release enthält `update.json` (`version`, `release_url`, `min_macos`,
  `archive{url, sha256, size}`) und das Update-Archiv `GlossPop-VERSION-macos-universal.zip`. Die App fragt
  `https://github.com/mykytaserdiuk/glosspop/releases/latest/download/update.json` ab. Pre-Releases sind nie
  „latest“ und werden nicht angeboten. Die Adresse kommt per `-ldflags -X main.updateFeedURL=…` in den Build.
  Ohne sie (Dev-Build) gibt es keine Update-Suche.
- **Einstellung:** `update_check` (`settings.UpdateCheck`), **Standard aus**: Die App bleibt offline, bis man
  die Suche einschaltet. Eingeschaltet prüft sie 10 s nach dem Start und dann alle 24 h. Ein Fund markiert nur das Menü
  („GP ↑“, Menüpunkt „Update auf X installieren …“). „Nach Updates suchen …“ funktioniert immer, auch bei
  ausgeschalteter automatischer Suche.
- **Installieren** (nur nach Klick): Download nach `~/Library/Caches/GlossPop/updates`, Größe und SHA-256 prüfen,
  mit `ditto` neben das installierte Bundle entpacken. Danach Bundle-ID, Version (`CFBundleShortVersionString`)
  und Code-Signatur (`codesign --verify --strict --deep`) prüfen. Erst dann wird getauscht: altes Bundle →
  `.GlossPop.app.old`, neues an seinen Platz. Ein abgelöster Shell-Prozess wartet, bis die alte Instanz beendet ist,
  startet die neue mit `open` und löscht das Backup. Bei einem Fehler bleibt die alte Version unverändert.
- **Sicherheit:** Der Feed ist nicht signiert (Entscheidung 19.12.2026: HTTPS reicht). http ist nur für
  Loopback-Adressen zu Testzwecken erlaubt. Die SHA-256 aus dem Feed schützt vor beschädigten Downloads, nicht vor
  einem kompromittierten GitHub-Konto. Ein Ed25519-Schlüssel ließe sich später nachrüsten.
- **Grenzen:** Läuft die App aus dem DMG (schreibgeschützt) oder aus einem Ordner ohne Schreibrecht, meldet der
  Updater `ErrNotWritable` mit dem Hinweis, die App erst nach „Programme“ zu ziehen. Nicht geprüft ist, ob der
  macOS-Schutz „App-Verwaltung“ (ab macOS 13) das Ersetzen in `/Applications` bei einer ad-hoc signierten App
  mit einer Rückfrage begleitet. Der Ende-zu-Ende-Test lief in einem temporären Ordner.
- **Windows/Linux:** `Install`/`Relaunch` liefern `ErrUnsupported`. Feed und Download sind plattformunabhängig.
## 9. macOS-Besonderheiten und Risiken

Der Prototyp `spike/wails-card/` (Wails v3.1.0) deckt die Punkte 1–3 ab. Er kompiliert, seine Tests laufen, und er
startet ohne Fehler. **Das tatsächliche Verhalten ist noch nicht beobachtet** – dafür gibt es die Checkliste in
`spike/wails-card/README.md` (`make spike`, dann `spike/wails-card/build/wailscard` starten).

1. **Fokus vs. Störung** – Eine Karte, die den Tastaturfokus übernimmt, unterbricht das Tippen; Tastendrücke
   könnten versehentlich eine Antwort auslösen. Ohne Fokus funktioniert Esc aber nicht.
   Im Prototyp gibt es vier Varianten zum Vergleich: normales Fenster bzw. nicht-aktivierendes `NSPanel`
   (`MacWindowClassPanel` + `NonActivating`), jeweils mit und ohne `Focus()`; dazu eine Eingabesperre von 0,5 s für
   die Ziffern-Tasten. Laut Wails-Quelle aktiviert `Focus()` beim normalen Fenster die App
   (`activateIgnoringOtherApps`), beim Panel dagegen nur `makeKeyWindow` ohne App-Aktivierung – das Panel ist
   daher der Favorit. Den Fokus an die vorherige App zurückzugeben, kann Wails nicht; das bräuchte einen
   kleinen cgo-Zusatz.
2. **Über Vollbild-Apps und auf allen Spaces anzeigen** – im Prototyp über
   `MacWindowCollectionBehaviorCanJoinAllSpaces | MacWindowCollectionBehaviorFullScreenAuxiliary` und
   `MacWindowLevelFloating`; ohne eigenen cgo-Code.
3. **Nur Menüleiste, kein Dock-Icon** – im Prototyp über `ActivationPolicyAccessory`. Im echten `.app`-Bundle
   zusätzlich `LSUIElement` setzen und erneut prüfen.
4. **Autostart** – `SMAppService` (ab macOS 13) setzt eine signierte App voraus; Alternative: LaunchAgent-plist
   in `~/Library/LaunchAgents`.
5. **Ruhezustand** – Nach dem Aufwachen nicht sofort mehrere Karten nachholen; Intervall neu starten.
6. **Energie** – Timer statt Polling; die App soll im Leerlauf praktisch keine CPU verbrauchen.

## 10. Roadmap

| Meilenstein | Inhalt |
|---|---|
| **M0 – Fundament** ✓ | Go-Modul und Paketstruktur; `store` mit Migrationen; CSV-Import; `quiz`-Logik mit Tests; `glosspop-cli` zum Durchspielen im Terminal. **Spike:** Wails v3 – Menüleiste + rahmenloses Always-on-top-Fenster auf macOS. *Erledigt bis auf den manuellen Test des Prototyps (§9), danach Panel oder Fenster festlegen.* |
| **M1 – MVP macOS** | Menüleisten-App, Scheduler mit Ruhezeiten/Pause, Karte im Modus `translate`, Esc/Timeout, Fehlerliste, ein Starter-Deck. *Umgesetzt (20.12.2026), dazu Entwicklermodus und ein Einstellungsfenster, das alle Einstellungen speichert; offen ist der manuelle Test in der laufenden App (§9).* |
| **M2 – Einstellungen** | Einstellungsfenster komplett, Sprachpaar wechseln, Wortverwaltung, Statistik. |
| **M3 – Bildmodus** | Bilder pro Begriff, Karten im Modus `image`, Starter-Bilder. |
| **M4 – Verteilung** | `.app`-Bundle, Autostart, Windows- und Linux-Builds. *Vorgezogen und erledigt: macOS-Release in CI (DMG), Installer, Auto-Update (§8.7, §8.8). Notarisierung entfällt (Frage 9).* |

## 11. Offene Fragen

Bis zur Klärung gilt jeweils die genannte **Annahme**.

1. **Wann wird die richtige Antwort gezeigt?** Annahme: sofort nach dem Fehlklick (ca. 2 s), danach verschwindet
   die Karte. Alternative: erst bei der Wiederholung.
2. **Woher kommen die Wörter?** Eigene Eingabe + CSV-Import sind gesetzt. Offen: welche Starter-Decks
   (z. B. `de ↔ uk`, `en ↔ uk`)? Automatische Übersetzung beim Hinzufügen (DeepL, LibreTranslate – API-Key, Datenschutz)?
3. **Woher kommen die Bilder?** Optionen: eigene Bilder; **Emoji als Bild** (sofort verfügbar, keine Lizenzfragen,
   gut für konkrete Substantive); freie Bildsets (Lizenz und Namensnennung beachten); Online-Suche (API-Key).
4. **Zählen Esc und Timeout für X?** Annahme: nein, nur beantwortete Karten zählen.
5. **Wann verlässt ein Begriff die Fehlerliste?** Annahme: nach 1 richtigen Antwort (einstellbar).
6. **Tastaturfokus der Karte** – Fokus (Esc und 1–4 funktionieren) oder nur Mausbedienung? Wird nach dem manuellen
   Test des Prototyps entschieden (§9). Favorit: nicht-aktivierendes Panel mit `Focus()`.
7. **Sprache der App-Oberfläche** – Deutsch, Ukrainisch, Englisch? Annahme: i18n-fähig von Anfang an, zuerst eine Sprache.
8. ~~**GUI-Framework final**~~ – **Entschieden: Wails v3** (v3.1.0 ist stabil, der Prototyp kompiliert und startet).
   Offen bleibt nur die Variante Panel vs. Fenster (Frage 6).
9. ~~**Verteilung**~~ – **Entschieden (18.12.2026): kein Apple-Developer-Konto.** Releases bleiben ad-hoc signiert,
   ohne Notarisierung. Den ersten Start ermöglichen `scripts/install-macos.sh` oder „Dennoch öffnen“ (§8.7),
   Updates der In-App-Updater (§8.8).

## 12. Ideen für später

- Spaced Repetition (Leitner-Boxen, SM-2 oder FSRS) statt einfacher Fehlerliste.
- Aussprache per Text-to-Speech (macOS `AVSpeechSynthesizer`/`say`, Web Speech API in der WebView).
- Umgekehrte Richtung, Tippmodus (Wort eintippen statt wählen), Artikel-Training (der/die/das).
- Beispielsätze pro Begriff.
- Import aus Anki (`.apkg`) und Export.
- Globaler Hotkey „Karte jetzt zeigen“.
- „Nicht stören“ erkennen: Fokus-Modus des Systems, Vollbild/Präsentation, Bildschirmfreigabe, Inaktivität.
- Mehrere Sprachpaare im Wechsel.
- Serien, Tagesziele, kleine Gamification.
- Synchronisation zwischen Geräten.
