# GlossPop

Vocabulary cards that pop up in between: GlossPop runs in the background (on macOS in the menu bar)
and shows a small card with a word in the target language every few minutes. You pick the
correct translation or the correct image. Wrong answers go into a failed list and are repeated after
a few cards. **Esc** closes the card without grading it.

Go, SQLite, fully offline, no telemetry. macOS first, Windows and Linux later.

## Status

| Part | Status |
|---|---|
| Learning logic, database, CSV import, CLI (M0) | done, with tests |
| Wails prototype of the card (`spike/wails-card/`) | runs; manual focus test still open |
| Settings window | real window in the menu bar app (`cmd/glosspop`, `frontend/settings/`), saves every change via `/api/settings`; a few buttons are still placeholders (M2) |
| Desktop app with schedule (M1) | not started yet |
| macOS release | locally with `make release`, or on a new tag via GitHub Actions |

So the actual app doesn't exist yet. The learning logic can be tried out via the CLI and
the card via the prototype, either built yourself or as a download under
[Releases](https://github.com/mykytaserdiuk/glosspop/releases).

## Installation (macOS)

Runs on Apple Silicon and Intel, macOS 12 or newer. GlossPop appears as **"GP" in the menu bar**, not in the Dock.

### With the installer script (no warning)

GlossPop has no Apple Developer certificate and is not notarized. Double-clicking a copy downloaded in the browser
therefore ends with "GlossPop" not opened. The script `install-macos.sh` works around that:
it copies the app to "Programme" (Applications), removes the browser's quarantine flag and starts GlossPop.

1. Under [Releases](https://github.com/mykytaserdiuk/glosspop/releases) download the DMG
   `GlossPop-VERSION-macos-universal.dmg`, its `.sha256` file (optional, for verification) and `install-macos.sh`.
2. In the terminal (replace `VERSION` with the downloaded version):
   ```bash
   bash ~/Downloads/install-macos.sh ~/Downloads/GlossPop-VERSION-macos-universal.dmg
   ```

Updates work the same way. The script quits a running copy beforehand. With the GitHub CLI installed and signed in
(`gh auth login`) it can also download the latest release itself: `bash install-macos.sh`. Without `gh` that only
works if the repository is public. Then it also works in one step, without downloading anything first:

```bash
curl -fsSL https://github.com/mykytaserdiuk/glosspop/releases/latest/download/install-macos.sh | bash
```

### By hand

1. Under [Releases](https://github.com/mykytaserdiuk/glosspop/releases) download the file
   `GlossPop-VERSION-macos-universal.dmg` and open it with a double-click.
2. In the window, drag `GlossPop` onto the **Programme** (Applications) folder, then eject the volume in Finder.
3. Open GlossPop from "Programme". macOS blocks the first launch; close the message with "Fertig".
4. **Systemeinstellungen → Datenschutz & Sicherheit**, scroll down, choose **"Dennoch öffnen"**.
   Alternatively in the terminal: `xattr -dr com.apple.quarantine /Applications/GlossPop.app`

The same instructions are included as "Falls GlossPop nicht startet.txt" in the DMG.

### Updates

GlossPop updates itself, similar to GoLand: in the menu, **"Nach Updates suchen …"** asks for
a new version and offers it with **"Installieren und neu starten"**. The menu item
**"Automatisch nach Updates suchen"** is off by default. When enabled, GlossPop checks ten seconds after startup
and then once a day. A found update is only displayed ("GP ↑" in the menu bar); it is installed
only after a click. The update replaces the app in place, so GlossPop has to be in a writable folder
(e.g. "Programme") and must not run directly from the DMG.

## Requirements

- macOS with Xcode Command Line Tools (`xcode-select --install`)
- Go in the version from [`go.mod`](go.mod)
- `make`

Node/npm and the `wails3` CLI are not needed.

## Quick start

Check tests, `go vet` and formatting:

```bash
make check
```

Build the CLI and practice with the starter deck. **Always point `-db` at a throwaway database.** Without `-db`
the CLI uses the real database under `~/Library/Application Support/GlossPop/`.

```bash
make cli
bin/glosspop-cli -db /tmp/gp.db import assets/decks/basics.csv
bin/glosspop-cli -db /tmp/gp.db quiz -n 5
bin/glosspop-cli -db /tmp/gp.db stats
bin/glosspop-cli -db /tmp/gp.db settings set target_lang en
```

In the quiz you choose with `1`–`n` and Enter. Enter alone skips the card (like Esc), `q` quits.

## Card prototype

```bash
make spike
spike/wails-card/build/wailscard
```

After about 1.5 s a sample card appears. After that the app lives only as **"GP" in the menu bar**.
On MacBooks with a notch the entry can disappear behind the notch. Then a click on the
desktop helps. Via the menu, cards can be shown in different variants.

| Variable | Effect |
|---|---|
| `WAILSCARD_NO_START_CARD=1` | no card at startup |
| `WAILSCARD_DEBUG=1` | verbose log with every request |

Details and a checklist for the manual test: [spike/wails-card/README.md](spike/wails-card/README.md).

## Settings window

The settings window is part of the menu bar app (`cmd/glosspop`): open it via the menu entry
**"Einstellungen …"**. It is plain HTML/CSS/JS without a build step (`frontend/settings/`), is served by the app
and saves every change via `/api/settings` into the database. All seven sections (Languages, Schedule,
Learning, Card, Words, Statistics, System) are usable. The window follows the light or dark
appearance of macOS. Words can be imported from CSV, added, edited and deleted; decks can be removed; the failed list
can be cleared; a backup can be exported; Statistics shows a 14-day chart and the streak.

## Creating a release

Releases can be built and published on the local machine, from a clean tree on the commit to release:

```bash
make release VERSION=0.1.0
```

That runs `make check` and `make spike-test`, builds `GlossPop.app` as a universal binary, packs it into a disk
image (DMG, with a shortcut to "Programme"), creates and pushes the tag `v0.1.0` and publishes the GitHub release
with `curl` and the GitHub API – no GitHub CLI needed. It needs a fine-grained token for this repository with
"Contents: Read and write" (create it under GitHub → Settings → Developer settings → Fine-grained tokens), stored
once in the login keychain:

```bash
security add-generic-password -a "$USER" -s glosspop-github-release -w
```

The command asks for the token, so it does not end up in the shell history. `GLOSSPOP_GITHUB_TOKEN` overrides it
for one run. The release is created as a draft and published only once all files are uploaded. The update URLs are derived from the repository. The CI workflow
[`.github/workflows/release-macos.yml`](.github/workflows/release-macos.yml) is commented out, so pushing a tag does
not start a second build. The release contains:

| File | Purpose |
|---|---|
| `GlossPop-VERSION-macos-universal.dmg` (+ `.sha256`) | Installation by double-click or with `install-macos.sh` |
| `GlossPop-VERSION-macos-universal.zip` | Update archive for the updater in the app |
| `update.json` | Update feed: version, download URL, SHA-256, size |
| `install-macos.sh` | Installer without the Gatekeeper block, also usable as `curl … \| bash` |

The app queries `releases/latest/download/update.json`. A pre-release is never "latest" and is therefore
not offered as an update. The feed is not signed: authenticity is ensured by HTTPS and GitHub, the SHA-256 checksum
protects against corrupted downloads. Before the swap the updater also checks the bundle ID, the version
and the code signature of the new bundle. Prerequisite: the repository is public, otherwise GitHub returns 404.
The text at the top of the release comes from [`.github/release-notes.md`](.github/release-notes.md); below it GitHub
appends the changes since the last tag. Tags with a hyphen (`v0.2.0-beta.1`) are marked as
pre-release.

The build alone is available locally (result in `dist/`, to try it out `open dist/GlossPop.app`):

```bash
make release-mac VERSION=0.1.0
```

The update URLs default to the current version's GitHub release of the `origin` repository
(`https://github.com/OWNER/REPO/releases/...`), so `make release-mac` produces `update.json` and a build with
update check. `UPDATE_FEED_URL` / `UPDATE_DOWNLOAD_URL` / `UPDATE_RELEASE_URL` override them; without a GitHub
`origin` remote both stay empty (no update check, no `update.json`). To play through the updater locally, use a
test server on `127.0.0.1` (http is only allowed for loopback):

```bash
export UPDATE_FEED_URL=http://127.0.0.1:8799/update.json UPDATE_DOWNLOAD_URL=http://127.0.0.1:8799/
make release-mac VERSION=0.0.90   # copy dist/GlossPop.app to a test location and start it
make release-mac VERSION=0.0.91   # offer dist/update.json and the ZIP via the test server
```

At runtime `GLOSSPOP_UPDATE_FEED` overrides the feed URL and `GLOSSPOP_DB` the database path.

Until M1 the script packages the prototype from `spike/wails-card/`. As soon as `cmd/glosspop` exists, it automatically
takes the desktop app.

## Project structure

```
cmd/glosspop-cli/    CLI: import, quiz, stats, settings
internal/quiz/       Learning logic without I/O: card selection, distractors, failed list
internal/store/      SQLite (the only place with SQL), migrations
internal/settings/   Settings with defaults and validation
internal/importer/   CSV/TSV import
internal/i18n/       UI texts from frontend/i18n/<lang>.json
internal/updater/    Self-update: check feed, download, swap app bundle
internal/verben/     Optional word lookup on www.verben.de (article, prepositions, translations; off by default)
frontend/            HTML/CSS/JS of the windows (settings window, card) and the UI texts (i18n/de.json)
assets/decks/        Starter deck basics.csv (44 terms, DE/UK/EN)
spike/wails-card/    Wails v3 prototype of the card (own Go module)
scripts/             build-macos-app.sh: build, sign and package GlossPop.app
                     release-macos.sh: build, tag and publish the GitHub release
                     install-macos.sh: install/update without the Gatekeeper block
.github/workflows/   release-macos.yml: commented out (disabled), releases are local
```

## Importing words

CSV or TSV, first row with language codes (ISO 639-1), optionally the columns `image`, `pos` and `tags`.
Synonyms are separated with `|`, lines with `#` are comments:

```csv
de,uk,en,pos,tags
der Hund,собака|пес,dog,noun,tiere
```

The full format is described in [idea.md §8.6](idea.md).

## More documents

- [idea.md](idea.md): product idea, learning logic, data model, roadmap, open questions
- [TODO.md](TODO.md): concrete next tasks
- [AGENTS.md](AGENTS.md): rules for contributors and coding agents (architecture, conventions, commands)
