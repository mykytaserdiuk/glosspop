# Spike: Popup-Karte mit Wails v3.1.0 (macOS)

Wegwerf-Prototyp für Meilenstein M0 (siehe `idea.md` §8.1 und §9). Er klärt, ob Wails v3.1.0 die
GlossPop-Karte so darstellen kann, wie wir sie brauchen, und wie sich der Tastaturfokus verhält.
Eigenes Go-Modul (`glosspop/spike/wailscard`), unabhängig vom Hauptmodul.

## Was der Spike macht

- Nur Menüleisten-Icon, kein Dock-Icon (`ActivationPolicyAccessory`); läuft weiter, wenn die Karte versteckt ist.
- Zwei Kartenfenster mit identischem Inhalt (380×230, rahmenlos, beim Start versteckt, oben rechts im
  Arbeitsbereich des Hauptbildschirms mit 16 px Abstand, schwebende Fensterebene, auf allen Spaces und
  über Vollbild-Apps):
  - **Fenster** – normales `NSWindow`
  - **Panel** – `NSPanel` mit `NSWindowStyleMaskNonactivatingPanel` (wie Spotlight)
- Menü in der Menüleiste:
  - `Karte zeigen (mit Fokus)` / `Karte zeigen (ohne Fokus)`
  - `Karte in 5 s zeigen (mit Fokus)` / `Karte in 5 s zeigen (ohne Fokus)`
  - dieselben vier Einträge mit Präfix `Panel:` für das nicht aktivierende Panel
  - `Karte verstecken`
  - `Einstellungen …` (⌘, solange das Menü offen ist): öffnet das Mockup aus `frontend/settings/` in einem
    normalen Fenster; der Fenstertitel folgt dem gewählten Bereich (`POST /api/settings/title`)
  - `Beenden`
- Beispielkarte „der Schmetterling“ (DE → UK): 1 метелик (richtig), 2 бджола, 3 жук, 4 мураха.
  - Klick oder Taste 1–4 → `POST /api/answer?option=N`; Go bewertet und antwortet `{correct, correctOption}`.
  - Richtig: grün, nach ~400 ms weg. Falsch: gewählte Option rot, richtige grün, nach ~2 s weg
    (Klick auf die Karte schließt früher).
  - Esc oder „✕ Esc“ → `POST /api/hide` sofort.
  - Tasten 1–4 sind 500 ms nach dem Einblenden gesperrt (blauer Balken oben läuft ab; Esc geht immer).
    Klicks sind nicht gesperrt.
  - In der Fußzeile steht, welche Variante gerade zu sehen ist (z. B. `#3 · Panel · ohne Fokus`).
- Alle Ereignisse werden mit `log/slog` auf stdout geloggt (siehe „Log lesen“).

## Starten

Voraussetzungen: macOS, Go ≥ 1.26, Xcode Command Line Tools, `CGO_ENABLED=1`.
Die `wails3`-CLI und Node/npm werden **nicht** gebraucht.

```bash
cd spike/wails-card

# direkt starten
go run .

# oder Binary bauen und starten
go build -o build/wailscard .
./build/wailscard

# mehr Ausgabe (Wails-Debug-Log inkl. jedem Asset-/API-Request)
WAILSCARD_DEBUG=1 ./build/wailscard
```

Beim Linken erscheinen ohne weitere Angaben Warnungen der Art
`object file ... was built for newer 'macOS' version (26.0) than being linked (11.0)`.
Sie sind harmlos. Wails' eigenes Darwin-Taskfile setzt dafür folgende Variablen (`make spike` tut das auch);
ein Teil der Warnungen kann trotzdem bleiben:

```bash
export CGO_CFLAGS="-mmacosx-version-min=12.0" CGO_LDFLAGS="-mmacosx-version-min=12.0" MACOSX_DEPLOYMENT_TARGET=12.0
```

Beim Start erscheint nach ~1,5 s automatisch eine Karte (Panel-Variante, mit Fokus), damit sofort sichtbar ist,
dass alles läuft. Abschalten mit `WAILSCARD_NO_START_CARD=1`. Mit `WAILSCARD_OPEN_SETTINGS=1` öffnet sich
zusätzlich das Einstellungsfenster.

Das Einstellungs-Mockup liegt im Hauptmodul (`glosspop/frontend`). Der Prototyp bindet es über
`replace glosspop => ../..` in `go.mod` ein; ohne das Hauptverzeichnis daneben baut er nicht.

Danach lebt die App nur als **„GP“ in der Menüleiste** (oben rechts), es gibt kein Fenster und kein Dock-Icon.
Neue Menüleisten-Einträge erscheinen ganz links im rechten Bereich, also nah an der Notch. Auf MacBooks mit Notch
verschwinden sie dort, wenn zu wenig Platz ist. Abhilfe: auf den Schreibtisch klicken (der Finder hat ein kurzes
Menü und lässt mehr Platz) oder andere Menüleisten-Icons ausblenden.

Beenden: Menüpunkt `Beenden` oder `Ctrl+C` im Terminal.

## Log lesen

| Logzeile | Bedeutung |
|---|---|
| `card page ready window=…` | Seite geladen, Wails-Runtime bereit – ab jetzt kommt `ExecJS` an |
| `primary screen … workArea=…` | Arbeitsbereich des Hauptbildschirms (Punkte, Ursprung oben links) |
| `card scheduled … in=5s` | verzögertes Zeigen geplant |
| `card shown seq=… window=… class=… focusVariant=… x=… y=…` | Karte gezeigt |
| `card focus check … isKeyWindow=true/false` | 300 ms nach dem Zeigen: Ist die Karte Key-Window (bekommt sie Tastatureingaben)? |
| `card window became key` / `card window resigned key` | Karte bekommt / verliert die Tastatur |
| **`app activated (GlossPop is now the active app)`** | **GlossPop wurde aktive App – die Karte hat der anderen App den Fokus genommen** |
| `app deactivated (another app is active again)` | eine andere App ist wieder aktiv |
| `card answered … option=… via=key/click correct=… latency=…` | Antwort bewertet |
| `answer ignored … reason=…` | Antwort abgelehnt (keine Karte sichtbar / schon beantwortet) |
| `card hidden … reason=esc/after-correct/after-wrong/close-button/click-after-answer/menu/replaced` | Karte versteckt |

## Checkliste für den manuellen Test

Vorbereitung: Spike im Terminal starten (dann sieht man das Log). Als „andere App“ eignet sich
TextEdit mit einem leeren Dokument.

1. **Kein Dock-Icon:** Nach dem Start erscheint nur das Icon in der Menüleiste, kein Icon im Dock,
   kein Eintrag im Cmd+Tab-Umschalter.
2. **Position und Aussehen:** `Karte zeigen (ohne Fokus)` → Karte oben rechts, 16 px vom Rand/unter der
   Menüleiste, rahmenlos, über allen anderen Fenstern. Dasselbe mit `Panel: …`.
3. **Fokus stehlen (für alle vier Varianten):** `… in 5 s zeigen …` wählen, sofort in TextEdit klicken und
   fortlaufend tippen (z. B. „aaaa…“).
   - Tippt man nach dem Erscheinen weiter in TextEdit, oder landen die Tasten in der Karte?
   - Steht im Log `app activated`? Wird die Menüleiste (App-Name oben links) von TextEdit auf GlossPop umgeschaltet?
   - Was zeigt `card focus check isKeyWindow=…`?
4. **Esc mit/ohne Fokus:** Karte in jeder Variante zeigen und Esc drücken, **ohne** vorher in die Karte zu
   klicken. Schließt sie? Danach: Karte zeigen, einmal in die Karte klicken (nicht auf eine Option, z. B. auf
   das Wort), dann Esc.
5. **Fokus nach dem Schließen:** Bei Varianten, die den Fokus genommen haben: Nach Esc/Antwort – kann man in
   TextEdit sofort weitertippen, ohne zu klicken?
6. **Eingabesperre:** Karte mit Fokus zeigen und sofort (innerhalb 0,5 s) `2` drücken → nichts passiert,
   Fußzeile zeigt „Taste 2 gesperrt“. Nach Ablauf des blauen Balkens `2` → rot/grün, nach ~2 s weg.
   `1` → grün, nach ~0,4 s weg. Erneut zeigen → Karte ist zurückgesetzt (keine Farben mehr).
7. **Klick ohne Fokus:** Karte ohne Fokus zeigen, eine Option anklicken. Wird ausgewertet? Steht im Log
   `app activated`? (Beim Panel sollte die andere App aktiv bleiben.)
8. **Vollbild-App:** Eine App (z. B. Safari) in den Vollbildmodus schalten, dort `… in 5 s zeigen …`.
   Erscheint die Karte über der Vollbild-App? Je Variante prüfen.
9. **Anderer Space:** Mission Control → zweiten Schreibtisch anlegen, dorthin wechseln, `… in 5 s zeigen …`.
   Erscheint die Karte auf dem aktuellen Space (und nicht auf dem Space, auf dem der Spike gestartet wurde)?
10. **Mehrere Bildschirme (falls vorhanden):** Erscheint die Karte auf dem Hauptbildschirm oben rechts?
11. **Läuft weiter:** Nach dem Verstecken bleibt das Menüleisten-Icon, der Prozess läuft weiter.

## Ergebnis

Bitte ausfüllen (ja / nein / Bemerkung). Datum, macOS-Version und Rechner oben eintragen.

Getestet am: ____ · macOS: ____ · Rechner: ____ · Tester: ____

| Prüfpunkt | Fenster mit Fokus | Fenster ohne Fokus | Panel mit Fokus | Panel ohne Fokus |
|---|---|---|---|---|
| Karte erscheint oben rechts, rahmenlos, im Vordergrund | | | | |
| Stiehlt Fokus beim Tippen in anderer App (Tasten landen in der Karte) | | | | |
| `app activated` im Log / Menüleiste wechselt zu GlossPop | | | | |
| `isKeyWindow` im Focus-Check | | | | |
| Esc schließt ohne vorherigen Klick | | | | |
| Esc schließt nach Klick in die Karte | | | | |
| Nach dem Schließen sofort in anderer App weitertippen möglich | | | | |
| Tasten 1–4 innerhalb 0,5 s ignoriert, danach aktiv | | | | |
| Klick auf Option ohne Fokus wird ausgewertet | | | | |
| Erscheint über Vollbild-App | | | | |
| Erscheint auf anderem Space | | | | |
| Karte beim erneuten Zeigen zurückgesetzt | | | | |

| Allgemein | Ergebnis |
|---|---|
| Kein Dock-Icon, kein Eintrag in Cmd+Tab | |
| App läuft nach dem Verstecken weiter | |
| Auffälligkeiten (Flackern, falsche Position, Abstürze, Log-Fehler) | |
| Empfehlung (Fenster oder Panel, mit oder ohne Fokus) | |

## Technische Notizen (aus der Quelle von Wails v3.1.0)

- **Fokus-Implementierung** (`pkg/application/webview_window_darwin.go`):
  - `Window.Show()` normales Fenster: `makeKeyAndOrderFront:` (aktiviert die App nicht).
  - `Window.Focus()` normales Fenster: `activateIgnoringOtherApps:YES` + `makeKeyAndOrderFront:`.
    `activateIgnoringOtherApps:` ist seit macOS 14 veraltet; die kooperative Aktivierung kann es ablehnen.
  - Nicht aktivierendes Panel: `Show()` → `orderFrontRegardless`, `Focus()` → `orderFrontRegardless` +
    `makeKeyWindow` (ohne App-Aktivierung). Das Panel liefert `canBecomeKeyWindow = YES`.
- **ExecJS braucht die Runtime:** `Window.ExecJS()` wird gepuffert, bis die Seite `wails:runtime:ready`
  meldet. Das sendet nur `/wails/runtime.js`. Diese Datei liefert das Wails-Go-Modul selbst aus
  (kein npm, kein Node-Build); `card.html` bindet sie deshalb ein. Die Karten-API nutzt sie nicht.
- **API ohne Bindings:** `/api/*` läuft über `AssetOptions.Middleware` (eigener `http.ServeMux`), die
  Seite ruft sie mit normalem `fetch()` auf demselben `wails://`-Origin auf.
- **`application.AssetFileServerFS` verlangt eine `index.html`** im FS und antwortet sonst mit 500.
  Da die Seite `card.html` heißt, liefert der Spike sie über `http.FileServerFS` aus.
- **`AssetOptions.DisableLogging: true` versteckt auch Fehler** des Assetservers – deshalb im Spike aus.
- **Bildschirm beim Start:** `Screen.GetPrimary()` ist im eigenen `ApplicationStarted`-Listener noch
  `nil`, weil Wails die Bildschirme in einem parallel laufenden Listener desselben Events cached.
  Beim Zeigen der Karte ist der Wert gesetzt.
- **Fokus-Rückgabe:** Wails hat nur `App.Hide()` (`[NSApp hide:]`) und `App.Show()` (`[NSApp unhide:]`,
  aktiviert die App). „Vorherige App wieder aktivieren“ (`NSWorkspace.frontmostApplication` merken und
  später aktivieren) gibt es nicht; das bräuchte einen kleinen cgo-Zusatz. Der Spike macht das bewusst nicht.
- Der Spike ist ein nacktes Binary, kein `.app`-Bundle (kein `Info.plist`/`LSUIElement`); die
  Activation Policy wird zur Laufzeit gesetzt.
