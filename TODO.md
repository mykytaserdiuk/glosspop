# TODO

Open tasks in working order. Requirements and decisions are in [idea.md](idea.md);
if a task decides or changes something there, update idea.md too. Check off finished items (`[x]`).

## M2 – Settings window complete (Einstellungsfenster fertigstellen)

Ziel: Alle Platzhalter im Einstellungsfenster funktionsfähig machen, Wortverwaltung, Statistiken
und i18n einführen. Quelle: idea.md §7, §10, §11.

### Wortverwaltung (Wörter-Sektion)

- [x] **CSV-Import im Fenster** – der Button „CSV importieren …" im Einstellungsfenster soll eine Datei
      auswählen und importieren (bisher Platzhalter, Workaround: `glosspop-cli import`).
      *`POST /api/decks/import?name=…`; im Browser geprüft, Datei-Dialog im App-Fenster noch ansehen.*
- [x] **Begriffe hinzufügen/bearbeiten** – der Button „Begriff hinzufügen …" und Bearbeitungsfunktion
      für bestehende Begriffe in der Wörter-Sektion funktionsfähig machen. *Sheet; Klick auf eine Tabellenzeile
      bearbeitet, dort auch Löschen; neue Begriffe ins Deck „Meine Wörter“.*
- [x] **Deck entfernen** – der Button „Entfernen …" in der Deck-Liste soll ein Deck mit Bestätigung
      löschen können. *Eine Zeile pro Deck, `DELETE /api/decks/{id}`; Starter-Deck wird nur einmal importiert.*
- [x] **Fehlerliste leeren** – der Button „Fehlerliste leeren …" soll die failed_queue für das
      aktive Sprachpaar leeren. *`DELETE /api/failed`, Bestätigung per `<dialog>`.*
- [ ] **Dialog „Verb hinzufügen" im laufenden App-Fenster prüfen** – Layout, `<dialog>`, Tastatur
      (Enter, Esc) im WebKit-Fenster ansehen (offen aus der vorherigen Session).
      *Im Browser geprüft und behoben (24.12.2026): Enter im Verbfeld speichert ohne Nachschlagen nicht mehr
      halb ausgefüllt, sondern springt zur ersten Übersetzung; der Standardknopf hat die Akzentfarbe; nach dem
      Schließen bekommt der auslösende Knopf den Fokus zurück. Offen: Blick ins echte WebKit-Fenster der App.*

### Statistiken

- [x] **Tagesstatistik** – Tagesverlauf (Karten pro Tag, richtig/falsch) in der Statistik-Sektion
      anzeigen, z.B. als einfaches Balkendiagramm oder Tabelle der letzten 7/30 Tage.
      *Gestapeltes Balkendiagramm der letzten 14 Tage mit Tooltip und Tabellenansicht.*
- [x] **Serie (Streak)** – Tage in Folge mit mindestens einer beantworteten Karte berechnen und
      anzeigen (bisher nur Platzhalter-Text). *Aktuelle und längste Serie, über alle Sprachpaare.*
- [x] **Statistik pro Deck** – für jedes Deck (Starter-Decks, „Meine Wörter“, „Meine Verben“, importierte)
      zeigen, wie viele Begriffe schon gezeigt wurden (von wie vielen insgesamt), wie oft Karten aus dem Deck
      kamen und wie viele davon richtig / falsch / nicht beantwortet waren.
      *Daten sind da: `progress` (`times_shown`, `times_correct`, `times_wrong`) pro Begriff und Sprachpaar,
      `answer_log` für nicht beantwortete Karten; Zuordnung zum Deck über `concepts.deck_id`.*
      *Umgesetzt (25.12.2026): Gruppe „Decks“ unter Statistik mit „Gezeigt: N von M“, Balken und Karten je Ergebnis,
      Zeile „Alle Decks“; `deckStats` in `GET /api/settings`.*
- [x] **Statistik pro Wort und gesamt** – Liste, welche Wörter schon gezeigt wurden und wie oft (richtig /
      falsch / nicht beantwortet), sortier- und durchsuchbar, mit Filter nach Deck; dazu eine Gesamtzahl
      „X von Y Begriffen gezeigt“ für das aktive Sprachpaar. Nie gezeigte Wörter erkennbar machen.
      Anzeigezeitpunkte kommen in M4 dazu (siehe M4 → Statistiken).
      *Umgesetzt (25.12.2026): Tabelle „Wörter“ unter Statistik, sortierbar nach jeder Spalte, Suche, Filter nach Deck
      und gezeigt / nie gezeigt; `wordStats` in `GET /api/settings`. Im Browser mit Testserver geprüft.*
  - [ ] Im laufenden App-Fenster (WebKit) ansehen: Tabelle bei 600 px Fensterbreite, Sortierknöpfe, Auswahllisten.
- [x] **Wortstatistik als CSV exportieren** – nur Wörter, die mindestens einmal gezeigt wurden.
      *Umgesetzt (26.12.2026): Button „CSV exportieren …“ in der Werkzeugleiste der Tabelle „Wörter“, Aktion
      `export-word-stats` mit nativem Speicherdialog, `app.API.ExportWordStats`. Im Browser mit Testserver geprüft.*
  - [ ] In der laufenden App prüfen: Speicherdialog, Datei in Numbers/Excel öffnen (Umlaute, Kyrillisch).

### Sprachpaar wechseln

- [x] **Sprachpaar wechseln live** – wenn Target-/Source-Language in den Einstellungen geändert wird,
      soll der Quiz-Service sofort mit dem neuen Paar arbeiten; Fortschritt wird pro Paar gespeichert.
      Die Anzeige „X Begriffe für Y → Z verfügbar" soll sich aktualisieren. *Backend tat es schon, jetzt mit
      End-to-End-Test; Anzeige nutzt `pairCounts` und stimmt schon vor dem Speichern.*

### System

- [x] **Backup exportieren** – der Button „Backup exportieren …" soll die SQLite-Datenbank als Kopie
      an einen vom Nutzer gewählten Ort speichern. *Nativer Speichern-Dialog + `VACUUM INTO`.*
  - [ ] Speichern-Dialog im laufenden App-Fenster ansehen (Sheet am Einstellungsfenster, Abbrechen).

### i18n

- [x] **i18n-Grundstruktur** – UI-Texte nicht mehr hart kodiert, sondern aus Sprachdateien laden
      (idea.md §11 Frage 7, AGENTS.md: „from M2 at the latest"). Erste Sprache: Deutsch.
      *`frontend/i18n/de.json` für Menüleiste, Dialoge, Karte und Einstellungsfenster; offen: weitere Sprachen,
      Auswahl der UI-Sprache (Frage 7), englische API-Fehlermeldungen.*

### Debug-Logging (idea.md §8.9)

- [x] **Strukturiertes Logging implementieren** – `internal/logging`-Paket mit JSON-Lines-Ausgabe,
      Rotation, Component-Tags, Cycle-IDs (idea.md §8.9). Log-Pfad und jq-Einzeiler in AGENTS.md
      dokumentieren. *Rotation zur Laufzeit, Level aus `log_level` zur Laufzeit, keine Wörter im Log.*

---

## Neue Aufgaben (21.12.2026)

### Bugs

- [x] **„In Finder Anzeigen" funktioniert nicht** – der Menüpunkt im Tray-Menü öffnet nicht den Finder
      mit der App-Location.
- [x] **Version und Entwicklermodus kaputt** – in der App werden die Version und der Dev-Modus-Status
      nicht korrekt angezeigt/funktionieren nicht.
- [x] **Release-Text: richtige Version im install-Befehl** – der Release-Text soll sofort die richtige
      Version in `bash ~/Downloads/install-macos.sh ~/Downloads/GlossPop-VERSION-macos-universal.dmg` setzen,
      nicht einen Platzhalter.
- [x] **install-macos.sh: kein „GP" mehr in der Menu Bar** – das Skript referenziert noch den alten Zustand
      mit „GP"-Text im Tray; anpassen.
- [x] **Kein „Änderungen gespeichert" bei Zeitänderungen** – wenn in den Einstellungen die Zeitwerte
      (Schedule-Sektion) geändert werden, erscheint keine Bestätigung „Änderungen gespeichert". Prüfen ob
      das auch in anderen Sektionen der Fall ist.
- [x] **Aktiver Menüpunkt nicht blau markiert** – wenn die Einstellungen geöffnet werden, ist kein
      Toolbar-Button als aktiv hervorgehoben (blau).
- [x] **Kartennummer nur im Dev-Modus anzeigen** – die Kartennummer auf der Karte soll nur sichtbar sein
      wenn `dev_mode` aktiviert ist.
- [x] **Zu wenig Starter-Wörter** – der Starter-Deck hat zu wenig Begriffe; bei 12 Karten kommen schon
      Wiederholungen (Vogel, Schmetterling doppelt). Deck auf mindestens 50–100 Begriffe erweitern.

### Neue Features

- [x] **ICS-Import für Quiet Hours** – `.ics`-Kalender importieren, damit Karten nicht während Terminen
      erscheinen (z.B. Meetings). Belegte Zeitfenster aus dem Kalender automatisch blockieren.
- [x] **Wochenplan für Kalender und Sperrzeiten** – Zeitplan → Wochenplan zeigt pro Tag, wann Karten
      erscheinen dürfen und warum nicht (Termin, Sperrzeit, Ruhezeit, inaktiver Tag, Pause), plus die
      nächste geplante Karte. Termine einzeln oder als Serie ignorieren, Kalender entfernen, eigene
      Sperrzeiten wöchentlich oder einmalig anlegen.
- [x] **ICS: Ausnahmen in Serien** – `EXDATE` und verschobene Termine (`RECURRENCE-ID`) werden noch nicht
      ausgewertet: ein abgesagter Serientermin blockiert weiter, ein verschobener steht doppelt da.
      *Umgesetzt (25.12.2026): `EXDATE` (auch mehrfach, kommagetrennt, ganztägig), `RECURRENCE-ID` ersetzt den
      Serientermin, `STATUS:CANCELLED` blockiert nichts; `COUNT` zählt ausgenommene Termine mit (RFC 5545).*
- [x] **Wortart-Filter (Card Type)** – Auswahl nach Wortart (Nomen, Verben, Themen etc.) in den
      Einstellungen, damit nur bestimmte Kartentypen angezeigt werden. Erfordert ein `category`-Feld
      im Datenmodell pro Concept.
- [x] **Audio bei Kartenanzeige** – Option in den Einstellungen, einen Sound abzuspielen wenn eine Karte
      erscheint (z.B. kurzer Benachrichtigungston).
- [x] **Sprachniveau (A1–C2)** – Wörter nach CEFR-Niveau taggen, Nutzer wählt sein aktuelles Niveau
      in den Einstellungen. Quelle für die Zuordnung: [verben.de](https://www.verben.de/).
      Erfordert ein `cefr_level`-Feld pro Concept.
- [x] **Wörter mit Präpositionen** – nicht nur einzelne Wörter, sondern auch Wörter mit Präpositionen
      als Lerneinheit (z.B. „warten auf", „sich freuen über").
- [x] **Verben mit Präposition hinzufügen (verben.de)** – im Einstellungsfenster unter „Wörter“ ein Verb mit
      seinen Präpositionen und Übersetzungen hinzufügen; optional von [verben.de](https://www.verben.de/)
      nachschlagen (Einstellung `verb_lookup`, standardmäßig aus). idea.md §8.10.
  - [ ] Dialog im laufenden App-Fenster (WebKit) ansehen: Layout, `<dialog>`, Tastatur (Enter, Esc).
- [x] **Beliebige Wörter auf verben.de nachschlagen (25.12.2026)** – „Begriff hinzufügen …“ hat „Nachschlagen“ neben
      dem deutschen Wort: Substantive (mit Artikel), Adjektive und Verben; füllt Wortart, Niveau und die erste
      Übersetzung, weitere als Vorschläge. Verben mit festen Präpositionen führen zu „Verb hinzufügen …“.
      `GET /api/words/lookup`, gleiche Einstellung `verb_lookup`. idea.md §8.10.
  - [ ] Im laufenden App-Fenster (WebKit) ansehen; geprüft ist es bisher nur im Browser mit Testserver.
- [x] **Mehr Wörter, Präpositions-Schwerpunkt, B2+ (25.12.2026)** – Starter-Deck `prepositions` mit Kasus
      (`warten auf (+Akk.)`) erweitert (126 Verben), neues Starter-Deck `advanced` (153 Wörter, B2–C1). Niveaus
      teils von verben.de, teils eigene Einschätzung (verben.de drosselte den Abruf mit HTTP 429). Schieberegler „Anteil Verben mit Präposition“ (`preposition_share_percent`, Lernen → Antworten).
      Geänderte oder neue Starter-Decks werden in bestehende Datenbanken nachimportiert (`meta.starter_decks`).
      idea.md §5.1, §7, §8.6.
  - [ ] Regler im laufenden App-Fenster ansehen.
  - [ ] Geschätzte Niveaus mit verben.de abgleichen, sobald der Abruf wieder geht.
        *Teilweise (25.12.2026): 46 Verben in `prepositions` geprüft, 6 Niveaus korrigiert; danach drosselte
        verben.de wieder (HTTP 429). Offen: die übrigen Verben in `prepositions` und das Deck `advanced`.*
- [x] **Beispielsätze auf der Karte (verben.de) (Idee, 25.12.2026)** – nach der Antwort erscheint oben seitlich auf
      der Karte ein „?“-Knopf. Er „dreht“ die Karte um und zeigt auf der Rückseite ein paar Beispielsätze mit dem
      aktuellen Wort, nach Sprachniveau geordnet (z. B. je einer für A2, B1, C1), jeweils mit Übersetzung in die
      gewählte Übersetzungssprache. Quelle der Sätze: [verben.de](https://www.verben.de/).
      *Vor der Umsetzung klären bzw. beachten:*
  - Offline-Regel (AGENTS.md, Architekturregel 7): verben.de bleibt optional (`verb_lookup`, standardmäßig aus) und
    nie im Kernpfad. Die Karte zeigt also nur gespeicherte Sätze; geholt werden sie beim Nachschlagen im
    Einstellungsfenster (oder per eigenem „Beispiele laden“), nicht beim Anzeigen der Karte. Ohne Sätze kein „?“.
  - Prüfen, welche Beispielsätze verben.de pro Wort liefert, ob sie ein Niveau tragen und ob es Übersetzungen in
    die Übersetzungssprachen (`en`, `uk`, …) gibt; falls nicht: Übersetzung von Hand im Dialog oder nur Deutsch.
  - Lizenz: Inhalte von verben.de stehen unter CC BY-SA 4.0 – Quelle beim Satz bzw. auf der Rückseite nennen.
  - Speicherung: neue Migration (Tabelle für Beispielsätze pro Concept mit Niveau, Sprache, Text, Übersetzung);
    Starter-Decks ggf. mit Sätzen im CSV-Format (idea.md §8.6 erweitern).
  - Karte: erst nach der Antwort sichtbar (die Rückseite verrät sonst die Lösung); Umdrehen hält den Timeout an
    bzw. lässt die Karte offen, bis sie geschlossen wird; Tastenkürzel (z. B. `?`) und Esc zum Zurückdrehen.
  - idea.md (§7 Karte, §8.10) um die Rückseite ergänzen; Texte in `frontend/i18n/de.json`.
  *Umgesetzt (25.12.2026, Branch `feature/example-sentences`): Migration 0009 (`examples`, `example_translations`),
  Gruppe „Beispielsätze“ im Begriff-Sheet, „Nachschlagen“ schlägt drei Sätze von verben.de vor (nur Deutsch mit
  englischer Übersetzung, ohne Niveau – Niveau und Übersetzung trägt man selbst ein), Rückseite mit `?`, Esc und
  `POST /api/card/hold`. idea.md §4 „Card back“, §8.4, §8.10. Im Browser mit Testserver geprüft.*
  - [ ] Im laufenden App-Fenster (WebKit) ansehen: „?“-Knopf, Umdrehen, Taste `?` im Panel, Platz für drei Sätze
        bei kleiner Kartengröße.
  - [x] Beispielsätze im CSV-Format (z. B. Spalten `example_de`, `example_uk`) und für die Starter-Decks.
        *Umgesetzt (26.12.2026, Branch `feature/starter-examples`): Spalten `example_<lang>` und `example_level`
        (idea.md §8.6), Quelle `import`; erneuter Import ersetzt nur importierte Sätze. Jedes Starter-Wort hat einen
        eigenen Satz (de/uk/en, Niveau wie das Wort).*
  - [ ] Ukrainische Übersetzungen der Starter-Sätze stichprobenartig gegenlesen.
  - [ ] „Verb hinzufügen …“: Sätze von verben.de der passenden Präposition zuordnen.
- [x] **Schwere Wörter: Hinweise bei unklaren Übersetzungen** (Konzept, idea.md §4 „Hard words“, §11 Frage 10).
      Beispiel: `nachhaltig → сталий` ist ohne Kontext nicht eindeutig.
  - [x] Schritt 1 (ohne Migration): Einstellungen `hints`/`hint_lang`, Kontextzeile aus dem Beispielsatz,
        Brückensprache unter jeder Option (nur wenn alle eine haben), Bedeutung der falsch gewählten Option und alle
        Übersetzungen in der Antwort.
  - [x] Schritt 2: „Übersetzung unklar“ (Tag `unklar`, Filter in Wörter), Starter-Decks durchsehen (Synonyme,
        Spalte `note_<lang>`, Tag `schwer`). *Umgesetzt (26.12.2026, Branch `feature/hard-words-hints`); Karte und
        Einstellungsfenster im Browser mit Testserver geprüft.*
  - [x] Keine leeren Zweitzeilen unter den Optionen, wenn es kein Brückenwort gibt; eigener Schalter
        `explain_answers` („Nach der Antwort erklären“) neben „Brückensprache: Keine“. *Umgesetzt (26.12.2026, Branch
        `fix/card-hint-line`); Karte im Browser mit Testserver geprüft, Einstellungsfenster nur per Test.*
  - [ ] Im laufenden App-Fenster (WebKit) ansehen: Höhe der Karte mit Kontextzeile und zweiter Optionszeile,
        Taste `?`/`u` im Panel, kleine Kartengröße.
  - [ ] B1-Wörter von `basics` ebenso durchsehen (Tag `schwer`, Synonyme, `note_uk`).
  - [ ] Schritt 3: eigenes Kollokationsfeld pro Begriff (Migration).

### Aufräumen

- [x] „Still open" aus der Settings-Sektion unten entfernen (Feedback sammeln, Theme-Entscheidung –
      wird nicht mehr separat gebraucht).

## M4

### Statistiken

- [ ] **Anzeigezeitpunkte in der Wort- und Deck-Statistik** – in derselben Statistik (pro Deck und pro Wort,
      siehe M2 → Statistiken) zusätzlich zeigen, wann ein Wort gezeigt wurde: erstes und letztes Mal, Verlauf
      aller Anzeigen mit Datum und Uhrzeit, jeweils mit Ergebnis (richtig / falsch / Esc / Timeout) und
      Antwortzeit. *`progress.first_shown_at`/`last_shown_at` und `answer_log` (`shown_at`, `result`,
      `response_ms`) enthalten das schon; Verlauf geht verloren, wenn ein Begriff oder Deck gelöscht wird.*

### Windows (25.12.2026, branch `feature/windows-support`)

- [x] Platform code: autostart (Run key), card sound (`MessageBeep`), "Im Explorer zeigen".
- [x] Self-update for Windows: per-platform archives in `update.json`, swap the running `GlossPop.exe`, relaunch.
- [x] Tray icon and menu on left click, update hint in the tooltip, card without taskbar button,
      OS-specific texts (`de.windows.json`), hide-on-blur switch hidden on Windows.
- [x] `scripts/build-windows-exe.sh` (`make release-win`, manifest via `go tool go-winres`), `make release` uploads
      the exe, its SHA-256 and `scripts/install-windows.ps1`.
- [ ] Try it on a real Windows machine: tray, card (focus with and without "Fokus übernehmen", Esc, 1–6),
      settings window, dialogs (own button labels), autostart, update from one release to the next,
      `install-windows.ps1` (also via `irm | iex`). Run `go test ./internal/platform/` there (registry test).
- [ ] App icon (exe, tray) – together with the macOS icon.

## Open from M0

- [ ] Clean panel test: type in another app, `Panel: Karte in 5 s zeigen (mit Fokus)`, then check whether
      Esc closes it and whether you can keep typing afterwards without a click (idea.md §9, §11 question 6). Then decide on the variant.

## M1 – Menu bar app (branch `feature/m1-scheduler`)

- [x] `internal/scheduler`: random interval, quiet hours, weekdays, pause, no catching up after sleep.
- [x] `internal/app`: card flow (schedule → card → answer/Esc/timeout), dev-mode lock, HTTP API, starter deck.
- [x] `cmd/glosspop`: menu bar (next card, pause, resume, settings, quit; in dev mode
      "Karte jetzt zeigen"), card window as a non-activating panel, updater, waking from sleep.
- [x] Settings window saves all settings; new `dev_mode` and `card_size`; autostart via LaunchAgent.
- [x] Checked locally: `make check`; settings window in the browser against the real API (saving all sections);
      real app with throwaway DB and 1-minute interval: cards appear, change and close after the timeout.
- [ ] Look at it in the running app: card (position, size, keys 1–6, Esc, feedback), menu, settings window
      in WebKit, autostart in the installed app.
- [ ] Check panel focus when typing in another app (idea.md §11 question 6).
- [x] Remember pause across a restart? Currently only in memory.
      *Done: pause state saved in the `meta` table (`paused_until`); restored on start, expired pauses cleared automatically.*

## 1. Settings window (first as a mockup, now real)

**Goal:** A window that shows how the settings will look and work. It started **as a mockup only**
(clickable controls, nothing saved or connected to the logic). In the meantime it is a real window in the menu bar app
(`cmd/glosspop`) that saves every change via `/api/settings`; the mockup and its prototype wiring have been removed.
Only some buttons (CSV import, edit terms, remove deck, clear failed list, export backup, daily statistics)
are still placeholders for M2.

**Scope** – all sections from idea.md §7, with the defaults from `settings.Default()` as example values:

- [x] **Languages:** target language, translation language (dropdowns), "Tauschen" button, hint "44 Begriffe für DE → UK verfügbar".
- [x] **Schedule:** interval min./max. in minutes, quiet hours from/to, weekdays (7 toggles), card timeout.
- [x] **Learning:** card types (translation / image / mix + share of image cards), number of options (2–6),
      X = repeat after … cards, correct answers needed to leave the failed list, new words per day.
- [x] **Card:** position (selection via a small screen sketch), size, theme, duration of the error feedback,
      **live preview** of the card with the chosen values. *Theme deliberately left out, see decision below.*
- [x] **Words:** list of decks, "CSV importieren" button, search, table of terms, placeholder for
      add/edit, failed list.
- [x] **Statistics:** key figures (shown / correct / wrong, streak) and a placeholder for a chart.
- [x] **System:** autostart toggle, location of the database, "Backup exportieren" button.

**Implementation:**

- [x] Static HTML/CSS/JS without a build step under `frontend/settings/` (`index.html`, `settings.css`, `settings.js`).
- [x] Structure following the macOS pattern for settings windows: **toolbar with one button per section** instead of a
      sidebar (HIG "Settings"; the System Settings sidebar is meant for a very large number of sections),
      window title = active section, the last used section is reopened; light and dark mode via
      `prefers-color-scheme`; labels in German.
- [x] ~~In the Wails prototype, add a menu item "Einstellungen …" that opens the mockup in a normal window~~
      – done at the time (package `glosspop/frontend`, `frontend.FS`, `WAILSCARD_OPEN_SETTINGS=1`), **later removed**:
      the prototype no longer has a settings window, the menu item or the env variable; the window lives in
      the menu bar app (`cmd/glosspop`).
- [x] Not in scope at first: saving, validation, Wails bindings, real data (→ M1/M2). Saving and validation are done
      in the menu bar app; the remaining placeholders (see above) are M2.

**Done when:** all seven sections are clickable, the example values match the defaults, the
window looks decent in light and dark, and the feedback on it is recorded in idea.md §7.

## 2. Release build for macOS on a new tag

**Goal:** When a version is released (e.g. `v0.1.0`), a release with a launchable
macOS app to download is created.

- [x] Script `scripts/build-macos-app.sh VERSION` that does the same locally and in CI:
  - [x] Build `darwin/arm64` and `darwin/amd64` (cgo, `MACOSX_DEPLOYMENT_TARGET=12.0`), version via
        `-ldflags "-X main.version=VERSION"`.
  - [x] Merge into a universal binary with `lipo`.
  - [x] Assemble `GlossPop.app`: `Contents/MacOS/`, `Contents/Resources/` (icon), `Contents/Info.plist` with
        `CFBundleShortVersionString = VERSION` and `LSUIElement = true` (menu bar only). *No icon yet (M4).*
  - [x] Sign ad hoc (`codesign --force -s -`), create the disk image
        `GlossPop-VERSION-macos-universal.dmg` with `hdiutil` (app + shortcut to `/Applications`), create the SHA-256 checksum.
        *Initially ZIP, DMG since 18.12.2026.*
- [x] Make target `make release-mac VERSION=0.1.0` that calls the script (for local testing).
- [x] Workflow `.github/workflows/release-macos.yml` (written, now commented out/disabled).
- [x] Local alternative (21.12.2026): `make release VERSION=0.1.0` (`scripts/release-macos.sh`, now `scripts/release.sh`) builds, tags and
      publishes the release; since 24.12.2026 via `curl` and the GitHub API with a token from the keychain (no `gh`).
- [x] README section "Installation": download, unpack, drag to `/Programme`; note about the
      Gatekeeper warning for unsigned builds (from macOS 15: Systemeinstellungen → Datenschutz & Sicherheit →
      "Dennoch öffnen"). The same text is at the top of every release in `.github/release-notes.md`.
- [x] ~~Signing with Developer ID and notarization~~ – **dropped:** no Apple Developer account (idea.md §11
      question 9). Instead:
  - [x] `scripts/install-macos.sh`: installs/updates from the DMG (local or downloaded via `gh`/`curl`),
        verifies the SHA-256, quits a running copy, replaces the app, removes the quarantine flag.
        Attached as a file to every release.
  - [x] Help file "Falls GlossPop nicht startet.txt" in the DMG.
  - [x] Auto-update in the app (section 3).

**Prerequisites:**

- [x] Set up a remote repository (e.g. GitHub) and push the current state.
- [x] The desktop app `cmd/glosspop` only comes into being in M1. Until then the workflow can package the
      Wails prototype (`spike/wails-card`) for trying out; afterwards switch to `cmd/glosspop`. *The script automatically takes
      `cmd/glosspop` as soon as the folder exists.*

**Still open:**

- [x] After merging the DMG switch, push a tag to `main` and check that the workflow runs through and the
      release with DMG and checksum is created. *Done with `v0.0.2`: DMG downloads, app starts after "Dennoch öffnen" or `xattr`.* Checked locally: `make release-mac`
      builds, DMG/checksum/signature are correct, the app starts as arm64, under Rosetta as x86_64 and directly from the
      mounted DMG.
- [ ] Start the downloaded app on another Mac, once with `install-macos.sh` and once by hand
      ("Dennoch öffnen"). Checked locally: installer with a quarantined DMG, update over a running copy,
      wrong checksum, invalid input, download without `gh` (private repo → understandable error message).

**Done when:** `git tag v0.0.1 && git push origin v0.0.1` produces a release with
`GlossPop-0.0.1-macos-universal.dmg` and checksum and the downloaded app starts on another Mac.

## 3. Auto-update (branch `feature/auto-update`)

Details: idea.md §8.8. Decisions: update check off by default, installation only after a click, feed without
signature (HTTPS is enough), no Apple Developer account.

- [x] Package `internal/updater`: version comparison (SemVer with pre-release), check feed, download with size and
      SHA-256 check, swap bundle with check of bundle ID, version and signature, restart, clean up.
      Tests with `httptest` and real, ad-hoc signed test bundles.
- [x] Setting `update_check` (default `false`) in `internal/settings`.
- [x] Build script: update ZIP, `update.json` (with `UPDATE_DOWNLOAD_URL`), feed URL via ldflags.
- [x] Workflow: set feed/download URLs, attach ZIP and `update.json` to the release.
- [x] ~~Own installer `scripts/install.sh`~~ – dropped when rebasing onto `main`, `scripts/install-macos.sh`
      covers it (also as `curl …/install-macos.sh | bash`).
- [x] Prototype: menu items "Nach Updates suchen …", "Automatisch nach Updates suchen", "Update auf X installieren …",
      dialogs, check 10 s after startup and every 24 h.
- [x] Mockup: section "Updates" under System.
- [x] Verified end to end locally (temporary folder, test server on `127.0.0.1`): 0.0.90 finds 0.0.91, downloads,
      installs, restarts; a ZIP with a wrong checksum is not installed.

**Still open:**

- [ ] Make the repository public (otherwise GitHub returns 404 for `update.json`).
- [ ] Verify with two real releases (e.g. install `v0.0.3`, then tag `v0.0.4`): update in `/Applications`,
      observe the macOS "App Management" prompt (from macOS 13).
- [ ] Look at the dialogs in the running app (the automatic test skipped them via a test switch).
- [x] From M1: updater moved from the prototype into the app (`cmd/glosspop/update.go`), setting in the real settings window.
