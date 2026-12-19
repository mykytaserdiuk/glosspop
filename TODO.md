# TODO

Offene Aufgaben in Arbeitsreihenfolge. Anforderungen und Entscheidungen stehen in [idea.md](idea.md);
wenn eine Aufgabe dort etwas entscheidet oder ändert, idea.md mitziehen. Erledigtes abhaken (`[x]`).

## Offen aus M0

- [ ] Sauberer Panel-Test: in einer anderen App tippen, `Panel: Karte in 5 s zeigen (mit Fokus)`, dann prüfen, ob
      Esc schließt und ob man danach ohne Klick weitertippen kann (idea.md §9, §11 Frage 6). Danach Variante festlegen.
- [ ] Klären, warum die Panel-Seite im Test einmal neu geladen wurde (`card page loaded` um 23:11:18 ohne Auslöser im Code).
- [ ] Ersten Commit des M0-Stands anlegen.

## M1 – Menüleisten-App (Branch `feature/m1-scheduler`)

- [x] `internal/scheduler`: Zufallsintervall, Ruhezeiten, Wochentage, Pause, kein Nachholen nach dem Ruhezustand.
- [x] `internal/app`: Kartenablauf (Zeitplan → Karte → Antwort/Esc/Timeout), Dev-Modus-Sperre, HTTP-API, Starter-Deck.
- [x] `cmd/glosspop`: Menüleiste (nächste Karte, Pause, Fortsetzen, Einstellungen, Beenden; im Dev-Modus
      „Karte jetzt zeigen“), Kartenfenster als nicht aktivierendes Panel, Updater, Aufwachen aus dem Ruhezustand.
- [x] Einstellungsfenster speichert alle Einstellungen; neu `dev_mode` und `card_size`; Autostart per LaunchAgent.
- [x] Lokal geprüft: `make check`; Einstellungsfenster im Browser gegen die echte API (Speichern aller Bereiche);
      echte App mit Wegwerf-DB und 1-Minuten-Intervall: Karten erscheinen, wechseln und schließen nach Timeout.
- [ ] In der laufenden App ansehen: Karte (Position, Größe, Tasten 1–6, Esc, Feedback), Menü, Einstellungsfenster
      in WebKit, Autostart in der installierten App.
- [ ] Panel-Fokus beim Tippen in einer anderen App prüfen (idea.md §11 Frage 6).
- [ ] Pause über einen Neustart hinweg merken? Zurzeit nur im Speicher.

## 1. Einstellungsfenster als Mockup

**Ziel:** Ein Fenster, in dem man sieht, wie die Einstellungen aussehen und sich bedienen lassen werden – zunächst
**nur als Mockup**: Bedienelemente sind klickbar, aber nichts wird gespeichert oder an die Logik angebunden.
Das echte Anbinden folgt in M2.

**Umfang** – alle Bereiche aus idea.md §7, mit den Standardwerten aus `settings.Default()` als Beispielwerten:

- [x] **Sprachen:** Lernsprache, Übersetzungssprache (Dropdowns), Knopf „Tauschen“, Hinweis „44 Begriffe für DE → UK verfügbar“.
- [x] **Zeitplan:** Intervall min./max. in Minuten, Ruhezeiten von/bis, Wochentage (7 Umschalter), Timeout der Karte.
- [x] **Lernen:** Kartentypen (Übersetzung / Bild / Mix + Anteil Bildkarten), Anzahl Optionen (2–6),
      X = Wiederholung nach … Karten, richtige Antworten zum Verlassen der Fehlerliste, neue Wörter pro Tag.
- [x] **Karte:** Position (Auswahl über eine kleine Bildschirmskizze), Größe, Theme, Dauer des Fehler-Feedbacks,
      **Live-Vorschau** der Karte mit den gewählten Werten. *Theme bewusst weggelassen, siehe Entscheidung unten.*
- [x] **Wörter:** Liste der Decks, Knopf „CSV importieren“, Suche, Tabelle mit Begriffen, Platzhalter für
      Hinzufügen/Bearbeiten, Fehlerliste.
- [x] **Statistik:** Kennzahlen (gezeigt / richtig / falsch, Serie) und ein Platzhalter für ein Diagramm.
- [x] **System:** Autostart-Schalter, Speicherort der Datenbank, Knopf „Backup exportieren“.

**Umsetzung:**

- [x] Statisches HTML/CSS/JS ohne Build-Schritt unter `frontend/settings/` (`index.html`, `settings.css`, `settings.js`),
      im Browser direkt öffnenbar (`open frontend/settings/index.html`).
- [x] Aufbau nach dem macOS-Muster für Einstellungsfenster: **Symbolleiste mit einem Knopf pro Bereich** statt
      Seitenleiste (HIG „Settings“; die Seitenleiste der Systemeinstellungen ist für sehr viele Bereiche gedacht),
      Fenstertitel = aktiver Bereich, zuletzt benutzter Bereich wird wieder geöffnet; Hell- und Dunkelmodus über
      `prefers-color-scheme`; Beschriftungen auf Deutsch.
- [x] Im Wails-Prototyp einen Menüpunkt „Einstellungen …“ ergänzen, der das Mockup in einem normalen Fenster öffnet
      (so sieht man es so, wie es später in der App erscheint). Eingebunden über das Paket `glosspop/frontend`
      (`frontend.FS`) und `replace glosspop => ../..` im Prototyp; `WAILSCARD_OPEN_SETTINGS=1` öffnet es beim Start.
- [x] Nicht im Umfang: Speichern, Validierung, Wails-Bindings, echte Daten (→ M2).

**Noch offen:**

- [ ] Mockup im Prototyp-Fenster ansehen (WebKit statt Chrome: Schalter, Datums-/Zeitfelder, Schriften) –
      bisher nur im Browser-Bereich (Chromium) per Screenshot geprüft, im Wails-Fenster nur per Log.
- [ ] Feedback zum Mockup einholen und in idea.md §7 eintragen.
- [ ] Entscheiden: Einstellung `theme` (System / hell / dunkel) streichen? Das Mockup lässt sie weg, weil
      macOS-Apps dem Systemerscheinungsbild folgen sollen (HIG „Dark Mode“). Ebenso entscheiden, ob der
      neue Schalter „Nachts keine Karten zeigen“ und die Kartengröße (Klein/Mittel/Groß) in `settings` kommen.

**Fertig, wenn:** alle sieben Bereiche anklickbar sind, die Beispielwerte den Standardwerten entsprechen, das
Fenster in Hell und Dunkel ordentlich aussieht und das Feedback dazu in idea.md §7 eingetragen ist.

## 2. Release-Build für macOS bei neuem Tag

**Ziel:** Wird ein Versions-Tag gepusht (z. B. `v0.1.0`), entsteht automatisch ein Release mit einer startbaren
macOS-App zum Herunterladen.

**Warum CI statt Git-Hook:** Git hat keinen Hook, der beim Anlegen eines Tags auslöst. Ein lokaler `pre-push`-Hook
könnte Tag-Pushes zwar erkennen, würde aber auf dem eigenen Rechner bauen und den Push blockieren. Ein CI-Workflow,
der auf neue Tags reagiert, ist reproduzierbar und läuft unabhängig vom eigenen Rechner.

**Umsetzung (Annahme: GitHub Actions; bei GitLab entsprechend `.gitlab-ci.yml`):**

- [x] Skript `scripts/build-macos-app.sh VERSION`, das lokal und in CI dasselbe tut:
  - [x] `darwin/arm64` und `darwin/amd64` bauen (cgo, `MACOSX_DEPLOYMENT_TARGET=12.0`), Version per
        `-ldflags "-X main.version=VERSION"`.
  - [x] Mit `lipo` zu einem Universal Binary zusammenführen.
  - [x] `GlossPop.app` zusammenbauen: `Contents/MacOS/`, `Contents/Resources/` (Icon), `Contents/Info.plist` mit
        `CFBundleShortVersionString = VERSION` und `LSUIElement = true` (nur Menüleiste). *Noch ohne Icon (M4).*
  - [x] Ad-hoc signieren (`codesign --force -s -`), mit `hdiutil` das Disk-Image
        `GlossPop-VERSION-macos-universal.dmg` erzeugen (App + Verknüpfung zu `/Applications`), SHA-256-Prüfsumme
        erzeugen. *Anfangs ZIP, seit 18.12.2026 DMG.*
- [x] Make-Ziel `make release-mac VERSION=0.1.0`, das das Skript aufruft (zum lokalen Testen).
- [x] Workflow `.github/workflows/release-macos.yml`:
  - [x] Auslöser: `push` von Tags `v*.*.*`; Tags mit Bindestrich (z. B. `v0.2.0-beta.1`) als Pre-Release markieren.
  - [x] Runner `macos-latest`, Go-Version aus `go.mod` (`actions/setup-go` mit `go-version-file`).
  - [x] Zuerst `make check`, dann das Build-Skript mit der Version aus dem Tag (ohne führendes `v`).
  - [x] GitHub-Release anlegen und DMG + Prüfsumme anhängen, Release-Notizen automatisch aus den Commits.
- [x] README-Abschnitt „Installation“: Download, entpacken, nach `/Programme` ziehen; Hinweis auf die
      Gatekeeper-Warnung bei nicht signierten Builds (ab macOS 15: Systemeinstellungen → Datenschutz & Sicherheit →
      „Dennoch öffnen“). Derselbe Text steht in `.github/release-notes.md` oben in jedem Release.
- [x] ~~Signierung mit Developer ID und Notarisierung~~ – **entfällt:** kein Apple-Developer-Konto (idea.md §11
      Frage 9). Stattdessen:
  - [x] `scripts/install-macos.sh`: installiert/aktualisiert aus dem DMG (lokal oder per `gh`/`curl` geladen),
        prüft die SHA-256, beendet eine laufende Kopie, ersetzt die App, entfernt die Quarantäne-Markierung.
        Hängt als Datei an jedem Release.
  - [x] Hilfe-Datei „Falls GlossPop nicht startet.txt“ im DMG.
  - [x] Auto-Update in der App (Abschnitt 3).

**Voraussetzungen:**

- [x] Remote-Repository (z. B. GitHub) einrichten und den Stand pushen.
- [x] Die Desktop-App `cmd/glosspop` entsteht erst in M1. Bis dahin kann der Workflow zum Ausprobieren den
      Wails-Prototyp (`spike/wails-card`) verpacken; danach auf `cmd/glosspop` umstellen. *Das Skript nimmt
      automatisch `cmd/glosspop`, sobald es den Ordner gibt.*

**Noch offen:**

- [x] Nach dem Merge der DMG-Umstellung einen Tag auf `main` pushen und prüfen, dass der Workflow durchläuft und das
      Release mit DMG und Prüfsumme entsteht. *Erledigt mit `v0.0.2`: DMG lädt, App startet nach „Dennoch öffnen“ bzw. `xattr`.* Lokal geprüft: `make release-mac`
      baut, DMG/Prüfsumme/Signatur stimmen, die App startet als arm64, unter Rosetta als x86_64 und direkt aus dem
      eingebundenen DMG.
- [ ] Heruntergeladene App auf einem anderen Mac starten, einmal mit `install-macos.sh` und einmal per Hand
      („Dennoch öffnen“). Lokal geprüft: Installer mit quarantäniertem DMG, Update über eine laufende Kopie,
      falsche Prüfsumme, Fehleingaben, Download ohne `gh` (privates Repo → verständliche Fehlermeldung).

**Fertig, wenn:** `git tag v0.0.1 && git push origin v0.0.1` ein Release mit
`GlossPop-0.0.1-macos-universal.dmg` und Prüfsumme erzeugt und die heruntergeladene App auf einem anderen Mac startet.

## 3. Auto-Update (Branch `feature/auto-update`)

Details: idea.md §8.8. Entscheidungen: Update-Suche standardmäßig aus, Installation nur nach Klick, Feed ohne
Signatur (HTTPS reicht), kein Apple-Developer-Konto.

- [x] Paket `internal/updater`: Versionsvergleich (SemVer mit Pre-Release), Feed prüfen, Download mit Größen- und
      SHA-256-Prüfung, Bundle austauschen mit Prüfung von Bundle-ID, Version und Signatur, Neustart, Aufräumen.
      Tests mit `httptest` und echten, ad-hoc signierten Test-Bundles.
- [x] Einstellung `update_check` (Standard `false`) in `internal/settings`.
- [x] Build-Skript: Update-ZIP, `update.json` (mit `UPDATE_DOWNLOAD_URL`), Feed-Adresse per ldflags.
- [x] Workflow: Feed-/Download-Adressen setzen, ZIP und `update.json` ans Release hängen.
- [x] ~~Eigener Installer `scripts/install.sh`~~ – beim Rebase auf `main` gestrichen, `scripts/install-macos.sh`
      deckt das ab (auch als `curl …/install-macos.sh | bash`).
- [x] Prototyp: Menüpunkte „Nach Updates suchen …“, „Automatisch nach Updates suchen“, „Update auf X installieren …“,
      Dialoge, Prüfung 10 s nach dem Start und alle 24 h.
- [x] Mockup: Bereich „Updates“ unter System.
- [x] Lokal Ende-zu-Ende geprüft (temporärer Ordner, Testserver auf `127.0.0.1`): 0.0.90 findet 0.0.91, lädt,
      installiert, startet neu; ein ZIP mit falscher Prüfsumme wird nicht installiert.

**Noch offen:**

- [ ] Repository öffentlich machen (sonst liefert GitHub für `update.json` 404).
- [ ] Mit zwei echten Releases prüfen (z. B. `v0.0.3` installieren, dann `v0.0.4` taggen): Update in `/Applications`,
      Rückfrage von macOS „App-Verwaltung“ (ab macOS 13) beobachten.
- [ ] Dialoge in der laufenden App ansehen (der automatische Test hat sie per Testschalter übersprungen).
- [ ] Ab M1: Updater aus dem Prototyp nach `internal/app` übernehmen, Einstellung im echten Einstellungsfenster.
