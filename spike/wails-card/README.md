# Spike: popup card with Wails v3.1.0 (macOS)

Throwaway prototype for milestone M0 (see `idea.md` §8.1 and §9). It clarifies whether Wails v3.1.0 can render the
GlossPop card the way we need it, and how keyboard focus behaves.
Separate Go module (`glosspop/spike/wailscard`), independent of the main module.

## What the spike does

- Menu bar icon only, no Dock icon (`ActivationPolicyAccessory`); keeps running while the card is hidden.
- Two card windows with identical content (380×230, frameless, hidden at startup, top right in the
  work area of the primary screen with a 16 px margin, floating window level, on all Spaces and
  above full-screen apps):
  - **Window** – regular `NSWindow`
  - **Panel** – `NSPanel` with `NSWindowStyleMaskNonactivatingPanel` (like Spotlight)
- Menu in the menu bar:
  - `Karte zeigen (mit Fokus)` / `Karte zeigen (ohne Fokus)`
  - `Karte in 5 s zeigen (mit Fokus)` / `Karte in 5 s zeigen (ohne Fokus)`
  - the same four entries prefixed with `Panel:` for the non-activating panel
  - `Karte verstecken`
  - `Beenden`
- Sample card "der Schmetterling" (DE → UK): 1 метелик (correct), 2 бджола, 3 жук, 4 мураха.
  - Click or key 1–4 → `POST /api/answer?option=N`; Go grades it and replies `{correct, correctOption}`.
  - Correct: green, gone after ~400 ms. Wrong: chosen option red, correct one green, gone after ~2 s
    (clicking the card closes it earlier).
  - Esc or "✕ Esc" → `POST /api/hide` immediately.
  - Keys 1–4 are locked for 500 ms after the card appears (blue bar at the top counts down; Esc always works).
    Clicks are not locked.
  - The footer shows which variant is currently visible (e.g. `#3 · Panel · ohne Fokus`).
- All events are logged to stdout with `log/slog` (see "Reading the log").

## Running

Prerequisites: macOS, Go ≥ 1.26, Xcode Command Line Tools, `CGO_ENABLED=1`.
The `wails3` CLI and Node/npm are **not** needed.

```bash
cd spike/wails-card

# run directly
go run .

# or build the binary and run it
go build -o build/wailscard .
./build/wailscard

# more output (Wails debug log incl. every asset/API request)
WAILSCARD_DEBUG=1 ./build/wailscard
```

Without further settings, linking produces warnings like
`object file ... was built for newer 'macOS' version (26.0) than being linked (11.0)`.
They are harmless. Wails' own Darwin Taskfile sets the following variables for this (`make spike` does too);
some of the warnings may remain anyway:

```bash
export CGO_CFLAGS="-mmacosx-version-min=12.0" CGO_LDFLAGS="-mmacosx-version-min=12.0" MACOSX_DEPLOYMENT_TARGET=12.0
```

On startup a card appears automatically after ~1.5 s (panel variant, with focus) so it is immediately visible
that everything works. Disable with `WAILSCARD_NO_START_CARD=1`.

After that the app lives only as **"GP" in the menu bar** (top right); there is no window and no Dock icon.
New menu bar items appear at the far left of the right-hand area, i.e. close to the notch. On MacBooks with a notch
they disappear there when space is tight. Workaround: click on the desktop (Finder has a short
menu and leaves more room) or hide other menu bar icons.

Quit: menu item `Beenden` or `Ctrl+C` in the terminal.

## Reading the log

| Log line | Meaning |
|---|---|
| `card page ready window=…` | Page loaded, Wails runtime ready – from now on `ExecJS` arrives |
| `primary screen … workArea=…` | Work area of the primary screen (points, origin top left) |
| `card scheduled … in=5s` | delayed show scheduled |
| `card shown seq=… window=… class=… focusVariant=… x=… y=…` | card shown |
| `card focus check … isKeyWindow=true/false` | 300 ms after showing: is the card the key window (does it receive keyboard input)? |
| `card window became key` / `card window resigned key` | card gains / loses the keyboard |
| **`app activated (GlossPop is now the active app)`** | **GlossPop became the active app – the card took focus from the other app** |
| `app deactivated (another app is active again)` | another app is active again |
| `card answered … option=… via=key/click correct=… latency=…` | answer graded |
| `answer ignored … reason=…` | answer rejected (no card visible / already answered) |
| `card hidden … reason=esc/after-correct/after-wrong/close-button/click-after-answer/menu/replaced` | card hidden |

## Manual test checklist

Preparation: start the spike in a terminal (so the log is visible). TextEdit with an empty document works well
as the "other app".

1. **No Dock icon:** After startup only the menu bar icon appears, no icon in the Dock,
   no entry in the Cmd+Tab switcher.
2. **Position and appearance:** `Karte zeigen (ohne Fokus)` → card at the top right, 16 px from the edge/below the
   menu bar, frameless, above all other windows. Same with `Panel: …`.
3. **Stealing focus (for all four variants):** choose `… in 5 s zeigen …`, immediately click into TextEdit and
   keep typing (e.g. "aaaa…").
   - After the card appears, do you keep typing in TextEdit, or do the keys land in the card?
   - Does the log show `app activated`? Does the menu bar (app name at the top left) switch from TextEdit to GlossPop?
   - What does `card focus check isKeyWindow=…` show?
4. **Esc with/without focus:** show the card in each variant and press Esc **without** clicking into the card
   first. Does it close? Then: show the card, click into the card once (not on an option, e.g. on the
   word), then Esc.
5. **Focus after closing:** For variants that took focus: after Esc/answer – can you keep typing in
   TextEdit right away without clicking?
6. **Input lock:** show the card with focus and immediately (within 0.5 s) press `2` → nothing happens,
   the footer shows "Taste 2 gesperrt". After the blue bar has run out, `2` → red/green, gone after ~2 s.
   `1` → green, gone after ~0.4 s. Show again → card is reset (no colors anymore).
7. **Click without focus:** show the card without focus, click an option. Is it graded? Does the log show
   `app activated`? (With the panel the other app should stay active.)
8. **Full-screen app:** switch an app (e.g. Safari) to full-screen mode, choose `… in 5 s zeigen …` there.
   Does the card appear above the full-screen app? Check per variant.
9. **Other Space:** Mission Control → create a second desktop, switch to it, `… in 5 s zeigen …`.
   Does the card appear on the current Space (and not on the Space where the spike was started)?
10. **Multiple screens (if available):** Does the card appear at the top right of the primary screen?
11. **Keeps running:** After hiding, the menu bar icon stays and the process keeps running.

## Result

Please fill in (yes / no / remark). Enter date, macOS version and machine above.

Tested on: ____ · macOS: ____ · Machine: ____ · Tester: ____

| Check | Window with focus | Window without focus | Panel with focus | Panel without focus |
|---|---|---|---|---|
| Card appears top right, frameless, in the foreground | | | | |
| Steals focus while typing in another app (keys land in the card) | | | | |
| `app activated` in the log / menu bar switches to GlossPop | | | | |
| `isKeyWindow` in the focus check | | | | |
| Esc closes without a prior click | | | | |
| Esc closes after a click into the card | | | | |
| After closing, typing in the other app continues immediately | | | | |
| Keys 1–4 ignored within 0.5 s, active afterwards | | | | |
| Click on an option without focus is graded | | | | |
| Appears above a full-screen app | | | | |
| Appears on another Space | | | | |
| Card reset when shown again | | | | |

| General | Result |
|---|---|
| No Dock icon, no entry in Cmd+Tab | |
| App keeps running after hiding | |
| Anomalies (flicker, wrong position, crashes, log errors) | |
| Recommendation (window or panel, with or without focus) | |

## Technical notes (from the Wails v3.1.0 source)

- **Focus implementation** (`pkg/application/webview_window_darwin.go`):
  - `Window.Show()` regular window: `makeKeyAndOrderFront:` (does not activate the app).
  - `Window.Focus()` regular window: `activateIgnoringOtherApps:YES` + `makeKeyAndOrderFront:`.
    `activateIgnoringOtherApps:` is deprecated since macOS 14; cooperative activation may refuse it.
  - Non-activating panel: `Show()` → `orderFrontRegardless`, `Focus()` → `orderFrontRegardless` +
    `makeKeyWindow` (without app activation). The panel returns `canBecomeKeyWindow = YES`.
- **ExecJS needs the runtime:** `Window.ExecJS()` is buffered until the page reports `wails:runtime:ready`.
  Only `/wails/runtime.js` sends that. The Wails Go module serves this file itself
  (no npm, no Node build); `card.html` therefore includes it. The card API does not use it.
- **API without bindings:** `/api/*` runs via `AssetOptions.Middleware` (own `http.ServeMux`); the
  page calls it with a plain `fetch()` on the same `wails://` origin.
- **`application.AssetFileServerFS` requires an `index.html`** in the FS and otherwise responds with 500.
  Since the page is called `card.html`, the spike serves it via `http.FileServerFS`.
- **`AssetOptions.DisableLogging: true` also hides errors** of the asset server – hence off in the spike.
- **Screen at startup:** `Screen.GetPrimary()` is still `nil` in our own `ApplicationStarted` listener,
  because Wails caches the screens in a parallel listener of the same event.
  When the card is shown, the value is set.
- **Returning focus:** Wails only has `App.Hide()` (`[NSApp hide:]`) and `App.Show()` (`[NSApp unhide:]`,
  activates the app). "Reactivate the previous app" (remember `NSWorkspace.frontmostApplication` and
  activate it later) does not exist; that would need a small cgo addition. The spike deliberately does not do this.
- The spike is a bare binary, not an `.app` bundle (no `Info.plist`/`LSUIElement`); the
  activation policy is set at runtime.
