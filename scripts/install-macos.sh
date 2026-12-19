#!/usr/bin/env bash
# Installs or updates GlossPop.app without the Gatekeeper block.
#
# GlossPop is only ad-hoc signed (no Apple Developer ID, see idea.md §11,
# question 9). macOS blocks such an app when it was downloaded in a browser,
# because the browser marks the file with com.apple.quarantine. Files fetched
# by curl or gh carry no such mark, and this script removes it from a DMG
# that was downloaded in a browser. Bash does not check the mark on scripts,
# so `bash install-macos.sh` runs even when the script itself was downloaded.
#
# Usage:
#   install-macos.sh FILE.dmg          install a DMG that is already on disk
#   install-macos.sh                   download the newest release, then install
#   install-macos.sh --version 0.0.2   download a specific release, then install
# Options:
#   --dir DIR    install into DIR instead of /Applications
#   --no-open    do not start GlossPop afterwards
# Env:
#   GLOSSPOP_REPO   GitHub repository (default mykytaserdiuk/glosspop)
#
# Downloads use the GitHub CLI when it is installed and signed in (works for
# private repositories), otherwise plain curl (public releases only).
set -euo pipefail

repo="${GLOSSPOP_REPO:-mykytaserdiuk/glosspop}"
app_name="GlossPop"
install_dir="/Applications"
version=""
dmg=""
open_after=1

say() { echo "==> $*"; }
die() {
  echo "Fehler: $*" >&2
  exit 1
}
usage() {
  cat <<EOF
Installiert oder aktualisiert $app_name ohne die Gatekeeper-Sperre.

  bash install-macos.sh DATEI.dmg          ein schon heruntergeladenes DMG installieren
  bash install-macos.sh                    das neueste Release laden und installieren
  bash install-macos.sh --version 0.0.2    ein bestimmtes Release laden und installieren

Optionen: --dir ORDNER (statt /Applications), --no-open (danach nicht starten)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version)
      [[ $# -ge 2 ]] || die "--version braucht einen Wert, z. B. --version 0.0.2"
      version="${2#v}"
      shift 2
      ;;
    --dir)
      [[ $# -ge 2 ]] || die "--dir braucht einen Ordner"
      install_dir="${2%/}"
      shift 2
      ;;
    --no-open)
      open_after=0
      shift
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    -*) die "unbekannte Option: $1 (Hilfe: --help)" ;;
    *)
      [[ -z "$dmg" ]] || die "bitte nur ein DMG angeben (gefunden: $dmg und $1)"
      dmg="$1"
      shift
      ;;
  esac
done

[[ "$(uname -s)" == "Darwin" ]] || die "dieses Skript ist nur für macOS"
if [[ -n "$version" && ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  die "ungültige Version: $version (Beispiel: 0.0.2)"
fi
if [[ -n "$dmg" && -n "$version" ]]; then
  die "entweder ein DMG oder --version angeben, nicht beides"
fi

work="$(mktemp -d)"
mnt="$work/mnt"
target="$install_dir/$app_name.app"
staged="$install_dir/.$app_name.app.installing"
old="$install_dir/.$app_name.app.old"
mounted=0

cleanup() {
  if [[ $mounted == 1 ]]; then
    hdiutil detach -quiet "$mnt" 2>/dev/null || hdiutil detach -quiet -force "$mnt" 2>/dev/null || true
  fi
  rm -rf "$staged" "$work"
}
trap cleanup EXIT

# download_release fetches the DMG and its checksum into $work/dl and sets $dmg.
download_release() {
  local tag="" name url
  if [[ -n "$version" ]]; then tag="v$version"; fi
  mkdir -p "$work/dl"

  if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
    say "Lade ${tag:-das neueste Release} aus $repo (gh)"
    gh release download ${tag:+"$tag"} --repo "$repo" --dir "$work/dl" \
      --pattern "$app_name-*-macos-universal.dmg" \
      --pattern "$app_name-*-macos-universal.dmg.sha256" ||
      die "Download mit gh fehlgeschlagen"
  else
    if [[ -z "$tag" ]]; then
      # github.com/OWNER/REPO/releases/latest redirects to .../releases/tag/vX.Y.Z.
      url="$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest" 2>/dev/null)" ||
        die "kein Release gefunden. Ist das Repository privat? Dann die GitHub-CLI installieren und anmelden
       (brew install gh && gh auth login) oder das DMG im Browser laden und so aufrufen:
       bash install-macos.sh ~/Downloads/$app_name-VERSION-macos-universal.dmg"
      tag="${url##*/}"
      [[ "$tag" == v* ]] || die "kein Release gefunden ($url)"
    fi
    name="$app_name-${tag#v}-macos-universal.dmg"
    say "Lade $name"
    curl -fSL --progress-bar -o "$work/dl/$name" "https://github.com/$repo/releases/download/$tag/$name" ||
      die "Download fehlgeschlagen: $name (privates Repository? Dann gh installieren und anmelden.)"
    curl -fsSL -o "$work/dl/$name.sha256" "https://github.com/$repo/releases/download/$tag/$name.sha256" ||
      say "Keine Prüfsummendatei im Release gefunden"
  fi

  dmg="$(find "$work/dl" -name '*.dmg' -type f | head -n 1)"
  [[ -n "$dmg" ]] || die "im Release liegt kein DMG"
}

if [[ -z "$dmg" ]]; then
  download_release
fi
[[ -f "$dmg" ]] || die "DMG nicht gefunden: $dmg"

if [[ -f "$dmg.sha256" ]]; then
  expected="$(awk '{print $1}' "$dmg.sha256")"
  actual="$(shasum -a 256 "$dmg" | awk '{print $1}')"
  [[ "$expected" == "$actual" ]] || die "Prüfsumme stimmt nicht – Datei beschädigt oder unvollständig: $dmg"
  say "Prüfsumme ok"
else
  say "Keine Prüfsummendatei ($dmg.sha256) gefunden, Prüfung übersprungen"
fi

# A browser download is quarantined; files read from a quarantined image
# would inherit the mark.
xattr -d com.apple.quarantine "$dmg" 2>/dev/null || true

mkdir -p "$mnt"
hdiutil attach -quiet -nobrowse -readonly -noautoopen -mountpoint "$mnt" "$dmg" ||
  die "DMG lässt sich nicht öffnen: $dmg"
mounted=1
src="$mnt/$app_name.app"
[[ -d "$src" ]] || die "im DMG fehlt $app_name.app"
codesign --verify --strict "$src" 2>/dev/null || die "die App im DMG ist beschädigt (Signatur ungültig)"
new_version="$(plutil -extract CFBundleShortVersionString raw "$src/Contents/Info.plist" 2>/dev/null || echo "?")"

mkdir -p "$install_dir"
[[ -w "$install_dir" ]] || die "keine Schreibrechte für $install_dir.
       In den eigenen Programme-Ordner installieren: bash install-macos.sh --dir ~/Applications …"

# A running copy keeps the old files open; stop it so it can be replaced.
running="$target/Contents/MacOS/$app_name"
if pgrep -f -- "$running" >/dev/null 2>&1; then
  say "Beende das laufende $app_name"
  pkill -f -- "$running" || true
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
    pgrep -f -- "$running" >/dev/null 2>&1 || break
    sleep 0.25
  done
fi

say "Kopiere $app_name $new_version nach $install_dir"
rm -rf "$staged" "$old"
ditto "$src" "$staged"
xattr -dr com.apple.quarantine "$staged" 2>/dev/null || true
if [[ -e "$target" ]]; then
  mv "$target" "$old"
  if ! mv "$staged" "$target"; then
    mv "$old" "$target"
    die "$target ließ sich nicht ersetzen, die alte Version ist unverändert"
  fi
  rm -rf "$old"
else
  mv "$staged" "$target"
fi

hdiutil detach -quiet "$mnt" 2>/dev/null || true
mounted=0

codesign --verify --strict "$target" 2>/dev/null || die "Signatur nach dem Kopieren ungültig: $target"
if xattr -p com.apple.quarantine "$target" >/dev/null 2>&1; then
  die "Quarantäne-Markierung ließ sich nicht entfernen: $target"
fi

say "$app_name $new_version ist installiert: $target"
if [[ $open_after == 1 ]]; then
  open "$target"
  say "$app_name läuft jetzt in der Menüleiste („GP“)."
fi
