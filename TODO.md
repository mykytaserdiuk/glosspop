# TODO

Open tasks in working order. Requirements and decisions are in [idea.md](idea.md);
if a task decides or changes something there, update idea.md too. Check off finished items (`[x]`).

## Neue Aufgaben (21.12.2026)

### Bugs

- [x] **„In Finder Anzeigen" funktioniert nicht** – der Menüpunkt im Tray-Menü öffnet nicht den Finder
      mit der App-Location.
- [x] **Version und Entwicklermodus kaputt** – in der App werden die Version und der Dev-Modus-Status
      nicht korrekt angezeigt/funktionieren nicht.
- [ ] **Release-Text: richtige Version im install-Befehl** – der Release-Text soll sofort die richtige
      Version in `bash ~/Downloads/install-macos.sh ~/Downloads/GlossPop-VERSION-macos-universal.dmg` setzen,
      nicht einen Platzhalter.
- [ ] **install-macos.sh: kein „GP" mehr in der Menu Bar** – das Skript referenziert noch den alten Zustand
      mit „GP"-Text im Tray; anpassen.
- [x] **Kein „Änderungen gespeichert" bei Zeitänderungen** – wenn in den Einstellungen die Zeitwerte
      (Schedule-Sektion) geändert werden, erscheint keine Bestätigung „Änderungen gespeichert". Prüfen ob
      das auch in anderen Sektionen der Fall ist.
- [x] **Aktiver Menüpunkt nicht blau markiert** – wenn die Einstellungen geöffnet werden, ist kein
      Toolbar-Button als aktiv hervorgehoben (blau).
- [x] **Kartennummer nur im Dev-Modus anzeigen** – die Kartennummer auf der Karte soll nur sichtbar sein
      wenn `dev_mode` aktiviert ist.
- [ ] **Zu wenig Starter-Wörter** – der Starter-Deck hat zu wenig Begriffe; bei 12 Karten kommen schon
      Wiederholungen (Vogel, Schmetterling doppelt). Deck auf mindestens 50–100 Begriffe erweitern.

### Neue Features

- [x] **ICS-Import für Quiet Hours** – `.ics`-Kalender importieren, damit Karten nicht während Terminen
      erscheinen (z.B. Meetings). Belegte Zeitfenster aus dem Kalender automatisch blockieren.
- [ ] **Wortart-Filter (Card Type)** – Auswahl nach Wortart (Nomen, Verben, Themen etc.) in den
      Einstellungen, damit nur bestimmte Kartentypen angezeigt werden. Erfordert ein `category`-Feld
      im Datenmodell pro Concept.
- [ ] **Audio bei Kartenanzeige** – Option in den Einstellungen, einen Sound abzuspielen wenn eine Karte
      erscheint (z.B. kurzer Benachrichtigungston).
- [ ] **Sprachniveau (A1–C2)** – Wörter nach CEFR-Niveau taggen, Nutzer wählt sein aktuelles Niveau
      in den Einstellungen. Quelle für die Zuordnung: [verben.de](https://www.verben.de/).
      Erfordert ein `cefr_level`-Feld pro Concept.
- [ ] **Wörter mit Präpositionen** – nicht nur einzelne Wörter, sondern auch Wörter mit Präpositionen
      als Lerneinheit (z.B. „warten auf", „sich freuen über").

### Aufräumen

- [x] „Still open" aus der Settings-Sektion unten entfernen (Feedback sammeln, Theme-Entscheidung –
      wird nicht mehr separat gebraucht).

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

**Goal:** When a version tag is pushed (e.g. `v0.1.0`), a release with a launchable
macOS app to download is created automatically.

**Why CI instead of a Git hook:** Git has no hook that fires when a tag is created. A local `pre-push` hook
could detect tag pushes, but it would build on your own machine and block the push. A CI workflow
that reacts to new tags is reproducible and runs independently of your own machine.

**Implementation (assumption: GitHub Actions; for GitLab accordingly `.gitlab-ci.yml`):**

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
- [x] Workflow `.github/workflows/release-macos.yml`:
  - [x] Trigger: `push` of tags `v*.*.*`; mark tags with a hyphen (e.g. `v0.2.0-beta.1`) as pre-release.
  - [x] Runner `macos-latest`, Go version from `go.mod` (`actions/setup-go` with `go-version-file`).
  - [x] First `make check`, then the build script with the version from the tag (without the leading `v`).
  - [x] Create the GitHub release and attach DMG + checksum, release notes generated automatically from the commits.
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
