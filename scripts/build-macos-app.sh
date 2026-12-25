#!/usr/bin/env bash
# Builds GlossPop.app as a universal (arm64 + x86_64) macOS bundle and writes to
# dist/:
#   GlossPop-VERSION-macos-universal.dmg (+ .sha256)  disk image for people
#   GlossPop-VERSION-macos-universal.zip              update archive for the app
#   update.json                                       update feed (URLs default to
#                                                     the `origin` GitHub remote);
#                                                     scripts/build-windows-exe.sh
#                                                     adds the Windows entry
# Used by `make release-mac`, `make release` and .github/workflows/release-macos.yml,
# so local and CI builds do the same.
#
# Usage: scripts/build-macos-app.sh VERSION    (e.g. 0.1.0 or 0.2.0-beta.1)
# Env:   BUNDLE_ID            overrides the bundle identifier.
#        UPDATE_FEED_URL      update.json URL the app checks; built into the
#                             binary. Without it the app has no update check.
#        UPDATE_DOWNLOAD_URL  folder URL (ending in /) the release files are
#                             downloaded from; needed for update.json.
#        UPDATE_RELEASE_URL   release page linked from the app (optional).
set -euo pipefail

version="${1:-}"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "usage: $0 VERSION   (e.g. 0.1.0 or 0.2.0-beta.1)" >&2
  exit 2
fi
if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "error: needs macOS (cgo for Wails, lipo, codesign, ditto, hdiutil)" >&2
  exit 1
fi

app_name="GlossPop"
bundle_id="${BUNDLE_ID:-io.github.mykytaserdiuk.glosspop}"
if [[ ! "$bundle_id" =~ ^[A-Za-z0-9.-]+$ ]]; then
  echo "error: invalid BUNDLE_ID: $bundle_id" >&2
  exit 2
fi
min_macos="12.0"
# CFBundleShortVersionString only allows numbers: 0.2.0-beta.1 -> 0.2.0.
short_version="${version%%-*}"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dist="$root/dist"
dmg_name="$app_name-$version-macos-universal.dmg"
zip_name="$app_name-$version-macos-universal.zip"

update_feed_url="${UPDATE_FEED_URL:-}"
update_download_url="${UPDATE_DOWNLOAD_URL:-}"
update_release_url="${UPDATE_RELEASE_URL:-}"
# Default the update URLs to the GitHub repository of the `origin` remote, so a
# plain `make release-mac` also produces update.json and a working update check.
# Env wins (release-macos.sh sets the same values, a test server sets its own).
if [[ -z "$update_download_url" ]]; then
  if remote="$(git -C "$root" remote get-url origin 2>/dev/null)" &&
    [[ "$remote" =~ github\.com[:/]([^/]+/[^/.]+) ]]; then
    repo_url="https://github.com/${BASH_REMATCH[1]}"
    update_feed_url="${update_feed_url:-$repo_url/releases/latest/download/update.json}"
    update_download_url="$repo_url/releases/download/v$version/"
    update_release_url="${update_release_url:-$repo_url/releases/tag/v$version}"
  fi
fi
# The URLs end up in ldflags and in JSON: allow plain URL characters only.
url_pattern='^https?://[A-Za-z0-9._~:/?#@!$&()*+,;=%-]+$'
for u in "$update_feed_url" "$update_download_url" "$update_release_url"; do
  if [[ -n "$u" && ! "$u" =~ $url_pattern ]]; then
    echo "error: invalid URL: $u" >&2
    exit 2
  fi
done
if [[ -n "$update_download_url" && "$update_download_url" != */ ]]; then
  echo "error: UPDATE_DOWNLOAD_URL must end with /" >&2
  exit 2
fi

# The desktop app (cmd/glosspop) arrives with M1. Until then the release
# contains the Wails prototype of the card.
if [[ -d "$root/cmd/glosspop" ]]; then
  src_dir="$root"
  pkg="./cmd/glosspop"
else
  src_dir="$root/spike/wails-card"
  pkg="."
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

export CGO_ENABLED=1
export MACOSX_DEPLOYMENT_TARGET="$min_macos"
export CGO_CFLAGS="-mmacosx-version-min=$min_macos"
export CGO_LDFLAGS="-mmacosx-version-min=$min_macos"

for arch in arm64 amd64; do
  echo "==> go build darwin/$arch ($pkg in ${src_dir#"$root"/})"
  (
    cd "$src_dir"
    GOOS=darwin GOARCH="$arch" go build -trimpath \
      -ldflags "-s -w -X main.version=$version -X main.updateFeedURL=$update_feed_url" \
      -o "$work/$app_name-$arch" "$pkg"
  )
done

app="$work/$app_name.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

echo "==> lipo (universal binary)"
lipo -create -output "$app/Contents/MacOS/$app_name" "$work/$app_name-arm64" "$work/$app_name-amd64"

echo "==> Info.plist"
# LSUIElement: menu bar only, no Dock icon. No icon yet (CFBundleIconFile, M4).
cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>de</string>
  <key>CFBundleDisplayName</key>
  <string>$app_name</string>
  <key>CFBundleExecutable</key>
  <string>$app_name</string>
  <key>CFBundleIdentifier</key>
  <string>$bundle_id</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>$app_name</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>$short_version</string>
  <key>CFBundleVersion</key>
  <string>$short_version</string>
  <key>LSApplicationCategoryType</key>
  <string>public.app-category.education</string>
  <key>LSMinimumSystemVersion</key>
  <string>$min_macos</string>
  <key>LSUIElement</key>
  <true/>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF
plutil -lint "$app/Contents/Info.plist" >/dev/null

echo "==> codesign (ad-hoc)"
# Ad-hoc signing lets the app run, but Gatekeeper still blocks copies that were
# downloaded in a browser until the user allows them in System Settings.
# Decided (idea.md §11, question 9): no Apple Developer ID, hence no
# notarization. scripts/install-macos.sh installs without the block.
codesign --force --sign - "$app"
codesign --verify --strict "$app"

echo "==> dmg"
mkdir -p "$dist"
rm -rf "${dist:?}/$app_name.app" "$dist/$dmg_name" "$dist/$dmg_name.sha256" "$dist/$zip_name" "$dist/update.json"
# Disk image content: the app and a link to /Applications to drag it onto.
# ditto keeps the bundle structure, symlinks and the signature intact.
stage="$work/dmg"
mkdir -p "$stage"
ditto "$app" "$stage/$app_name.app"
ln -s /Applications "$stage/Applications"
# Shown next to the app: what to do when macOS refuses to open it.
# Unquoted heredoc so the concrete version appears in the install command.
cat > "$stage/Falls GlossPop nicht startet.txt" <<EOF
GlossPop ist nicht von Apple notarisiert. Deshalb blockiert macOS den ersten
Start einer heruntergeladenen Kopie mit der Meldung „GlossPop“ nicht geöffnet.

So startet GlossPop trotzdem:

1. GlossPop auf „Applications“ (Programme) ziehen.
2. GlossPop aus „Programme“ öffnen und die Meldung mit „Fertig“ schließen.
3. Systemeinstellungen > Datenschutz & Sicherheit öffnen, nach unten scrollen
   und bei „GlossPop“ wurde blockiert auf „Dennoch öffnen“ klicken.

Oder mit einem Befehl im Terminal (nachdem GlossPop in „Programme“ liegt):

    xattr -dr com.apple.quarantine /Applications/GlossPop.app

Ganz ohne Warnung installiert und aktualisiert das Skript install-macos.sh
aus demselben Release (beide Dateien liegen dann in „Downloads“):

    bash ~/Downloads/install-macos.sh ~/Downloads/GlossPop-$version-macos-universal.dmg
EOF
# hdiutil sometimes fails with "Resource busy" on CI runners; retry a few times.
for attempt in 1 2 3 4 5; do
  if hdiutil create -quiet -volname "$app_name $version" -srcfolder "$stage" \
    -fs HFS+ -format UDZO -ov "$dist/$dmg_name"; then
    break
  fi
  if [[ $attempt == 5 ]]; then
    echo "error: hdiutil create failed 5 times" >&2
    exit 1
  fi
  echo "hdiutil create failed (attempt $attempt), retrying in 5 s" >&2
  sleep 5
done
hdiutil verify -quiet "$dist/$dmg_name"
(cd "$dist" && shasum -a 256 "$dmg_name" > "$dmg_name.sha256")
# Unpacked copy for trying it locally: open dist/GlossPop.app
ditto "$app" "$dist/$app_name.app"

echo "==> update archive"
# The app updates itself from this zip (internal/updater). ditto keeps the
# bundle structure and signature intact.
ditto -c -k --keepParent "$app" "$dist/$zip_name"
if [[ -n "$update_download_url" ]]; then
  zip_sha="$(shasum -a 256 "$dist/$zip_name" | cut -d ' ' -f 1)"
  zip_size="$(stat -f %z "$dist/$zip_name")"
  cat > "$dist/update.json" <<EOF
{
  "version": "$version",
  "release_url": "$update_release_url",
  "min_macos": "$min_macos",
  "archive": {
    "url": "$update_download_url$zip_name",
    "sha256": "$zip_sha",
    "size": $zip_size
  }
}
EOF
  # Parse check (plutil -lint does not read JSON, -convert does).
  plutil -convert xml1 -o /dev/null "$dist/update.json"
else
  echo "    no UPDATE_DOWNLOAD_URL: skipping update.json"
fi

echo "==> done: dist/$dmg_name ($(lipo -archs "$app/Contents/MacOS/$app_name"))"
