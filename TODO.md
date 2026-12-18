# TODO

Offene Aufgaben in Arbeitsreihenfolge. Anforderungen und Entscheidungen stehen in [idea.md](idea.md);
wenn eine Aufgabe dort etwas entscheidet oder ändert, idea.md mitziehen. Erledigtes abhaken (`[x]`).

## Offen aus M0

- [ ] Sauberer Panel-Test: in einer anderen App tippen, `Panel: Karte in 5 s zeigen (mit Fokus)`, dann prüfen, ob
      Esc schließt und ob man danach ohne Klick weitertippen kann (idea.md §9, §11 Frage 6). Danach Variante festlegen.
- [ ] Klären, warum die Panel-Seite im Test einmal neu geladen wurde (`card page loaded` um 23:11:18 ohne Auslöser im Code).
- [ ] Ersten Commit des M0-Stands anlegen.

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

- [ ] Skript `scripts/build-macos-app.sh VERSION`, das lokal und in CI dasselbe tut:
  - [ ] `darwin/arm64` und `darwin/amd64` bauen (cgo, `MACOSX_DEPLOYMENT_TARGET=12.0`), Version per
        `-ldflags "-X main.version=VERSION"`.
  - [ ] Mit `lipo` zu einem Universal Binary zusammenführen.
  - [ ] `GlossPop.app` zusammenbauen: `Contents/MacOS/`, `Contents/Resources/` (Icon), `Contents/Info.plist` mit
        `CFBundleShortVersionString = VERSION` und `LSUIElement = true` (nur Menüleiste).
  - [ ] Ad-hoc signieren (`codesign --force --deep -s -`), mit `ditto -c -k --keepParent` zu
        `GlossPop-VERSION-macos-universal.zip` packen, SHA-256-Prüfsumme erzeugen.
- [ ] Make-Ziel `make release-mac VERSION=0.1.0`, das das Skript aufruft (zum lokalen Testen).
- [ ] Workflow `.github/workflows/release-macos.yml`:
  - [ ] Auslöser: `push` von Tags `v*.*.*`; Tags mit Bindestrich (z. B. `v0.2.0-beta.1`) als Pre-Release markieren.
  - [ ] Runner `macos-latest`, Go-Version aus `go.mod` (`actions/setup-go` mit `go-version-file`).
  - [ ] Zuerst `make check`, dann das Build-Skript mit der Version aus dem Tag (ohne führendes `v`).
  - [ ] GitHub-Release anlegen und ZIP + Prüfsumme anhängen, Release-Notizen automatisch aus den Commits.
- [ ] README-Abschnitt „Installation“: Download, entpacken, nach `/Programme` ziehen; Hinweis auf die
      Gatekeeper-Warnung bei nicht signierten Builds (Rechtsklick → Öffnen).
- [ ] Später, wenn ein Apple-Developer-Konto vorhanden ist (idea.md §11 Frage 9): Signierung mit Developer ID und
      Notarisierung (`notarytool`); Zertifikat und Zugangsdaten nur als CI-Secrets, nie im Repo.

**Voraussetzungen:**

- [ ] Remote-Repository (z. B. GitHub) einrichten und den Stand pushen – bisher gibt es kein Remote und keinen Commit.
- [ ] Die Desktop-App `cmd/glosspop` entsteht erst in M1. Bis dahin kann der Workflow zum Ausprobieren den
      Wails-Prototyp (`spike/wails-card`) verpacken; danach auf `cmd/glosspop` umstellen.

**Fertig, wenn:** `git tag v0.0.1 && git push origin v0.0.1` ein Release mit
`GlossPop-0.0.1-macos-universal.zip` und Prüfsumme erzeugt und die heruntergeladene App auf einem anderen Mac startet.
