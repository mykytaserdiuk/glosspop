> **Preview:** Until the desktop app (milestone M1) is finished, the release contains the Wails prototype of the
> learning card. It shows a sample card, but no schedule yet.

## Installation (macOS 12 or newer, Apple Silicon and Intel)

GlossPop is not notarized by Apple. Double-clicking the downloaded app therefore ends with
"GlossPop" not opened. Here is how to avoid that block:

**Recommended – with the installer script:** download the DMG, its `.sha256` file and `install-macos.sh` below,
then in the terminal:

```bash
bash ~/Downloads/install-macos.sh ~/Downloads/GlossPop-VERSION-macos-universal.dmg
```

The script verifies the checksum, copies GlossPop to "Programme" (Applications), removes the quarantine flag and
starts the app. If the repository is public, it also works in one step without downloading first:

```bash
curl -fsSL https://github.com/mykytaserdiuk/glosspop/releases/latest/download/install-macos.sh | bash
```

**By hand:**

1. Open the DMG, drag `GlossPop` onto **Programme** (Applications), eject the volume in Finder.
2. Open GlossPop from "Programme", close the message with "Fertig".
3. **Systemeinstellungen → Datenschutz & Sicherheit**, scroll down, choose **"Dennoch öffnen"**.
   Or in the terminal: `xattr -dr com.apple.quarantine /Applications/GlossPop.app`

GlossPop runs only in the menu bar ("GP"), not in the Dock. On MacBooks with a notch the entry can disappear behind
the notch. Then a click on the desktop helps.

**Updates:** Starting with this version, GlossPop updates itself. In the "GP" menu → **"Nach Updates suchen …"**,
or enable **"Automatisch nach Updates suchen"** (off by default). It is installed only after a click.
`GlossPop-…-macos-universal.zip` and `update.json` are meant for the updater.

## Installation (Windows 10/11, x64)

Download `GlossPop-VERSION-windows-amd64.exe`, its `.sha256` file and `install-windows.ps1` below, then in
PowerShell:

```powershell
powershell -ExecutionPolicy Bypass -File $HOME\Downloads\install-windows.ps1
```

The script verifies the checksum, copies GlossPop to `%LOCALAPPDATA%\Programs\GlossPop`, adds a Start menu entry
and starts it, without the SmartScreen warning (the exe is not code-signed). If the repository is public:
`irm https://github.com/mykytaserdiuk/glosspop/releases/latest/download/install-windows.ps1 | iex`.
By hand: start the exe and choose **"Weitere Informationen" → "Trotzdem ausführen"**. GlossPop shows up as an icon
in the notification area of the taskbar. Updates: as on macOS, from the menu of the icon.

Verify the checksum (in the folder containing both files):

```bash
shasum -a 256 -c GlossPop-*-macos-universal.dmg.sha256
```
