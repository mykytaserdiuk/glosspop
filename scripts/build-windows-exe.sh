#!/usr/bin/env bash
# Builds GlossPop.exe for Windows (x64) and writes to dist/:
#   GlossPop-VERSION-windows-amd64.exe (+ .sha256)  the app; people download it
#                                                   and the in-app updater
#                                                   replaces itself with it
#   update.json                                     gets the Windows entry
#                                                   ("archives"."windows-amd64")
# Wails needs no cgo on Windows, so this cross-compiles on macOS (or Linux).
# Run it after scripts/build-macos-app.sh, which writes update.json for the same
# version: the Windows entry is added to that file. Used by `make release-win`
# and `make release`.
#
# Usage: scripts/build-windows-exe.sh VERSION    (e.g. 0.1.0 or 0.2.0-beta.1)
# Env:   UPDATE_FEED_URL, UPDATE_DOWNLOAD_URL, UPDATE_RELEASE_URL as for
#        scripts/build-macos-app.sh (default: the `origin` GitHub remote).
# Needs: Go, jq. The manifest and version resource come from go-winres, a Go
#        tool dependency of the module (go tool go-winres).
set -euo pipefail

version="${1:-}"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "usage: $0 VERSION   (e.g. 0.1.0 or 0.2.0-beta.1)" >&2
  exit 2
fi
command -v jq >/dev/null 2>&1 || {
  echo "error: jq is not installed" >&2
  exit 1
}

app_name="GlossPop"
arch="amd64"
# Version resources only allow numbers: 0.2.0-beta.1 -> 0.2.0.0.
short_version="${version%%-*}.0"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dist="$root/dist"
exe_name="$app_name-$version-windows-$arch.exe"

update_feed_url="${UPDATE_FEED_URL:-}"
update_download_url="${UPDATE_DOWNLOAD_URL:-}"
update_release_url="${UPDATE_RELEASE_URL:-}"
# Same defaults as scripts/build-macos-app.sh: the GitHub repository of origin.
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

sha256() {
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$@"
  else
    sha256sum "$@"
  fi
}

# go build links every *.syso of the package into the Windows binary; remove
# the generated one again, it is a build artifact (.gitignore).
syso="$root/cmd/glosspop/rsrc_windows_$arch.syso"
trap 'rm -f "$syso"' EXIT

echo "==> go-winres (manifest, version resource)"
# The manifest turns on common controls v6, which Wails needs for dialogs with
# their own button labels (TaskDialog), and per-monitor DPI awareness.
# No icon yet, as on macOS (CFBundleIconFile, M4).
(
  cd "$root"
  go tool go-winres simply --arch "$arch" --out cmd/glosspop/rsrc --manifest gui \
    --product-name "$app_name" --file-description "$app_name" \
    --product-version "$short_version" --file-version "$short_version" \
    --original-filename "$app_name.exe"
)
[[ -f "$syso" ]] || {
  echo "error: go-winres did not write $syso" >&2
  exit 1
}

echo "==> go build windows/$arch"
mkdir -p "$dist"
rm -f "$dist/$exe_name" "$dist/$exe_name.sha256"
(
  cd "$root"
  # -H windowsgui: no console window next to the tray app.
  GOOS=windows GOARCH="$arch" CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -H windowsgui -X main.version=$version -X main.updateFeedURL=$update_feed_url" \
    -o "$dist/$exe_name" ./cmd/glosspop
)
(cd "$dist" && sha256 "$exe_name" >"$exe_name.sha256")

echo "==> update.json"
if [[ -n "$update_download_url" ]]; then
  exe_sha="$(sha256 "$dist/$exe_name" | cut -d ' ' -f 1)"
  exe_size="$(wc -c <"$dist/$exe_name" | tr -d ' ')"
  manifest="$dist/update.json"
  # Keep the macOS entry of the same version; anything else starts fresh.
  if [[ ! -f "$manifest" ]] || [[ "$(jq -r '.version' "$manifest" 2>/dev/null)" != "$version" ]]; then
    jq -n --arg v "$version" --arg r "$update_release_url" '{version: $v, release_url: $r}' >"$manifest"
  fi
  tmp="$(mktemp)"
  jq --arg url "$update_download_url$exe_name" --arg sha "$exe_sha" --argjson size "$exe_size" \
    --arg key "windows-$arch" \
    '.archives[$key] = {url: $url, sha256: $sha, size: $size}' "$manifest" >"$tmp"
  cat "$tmp" >"$manifest"
  rm -f "$tmp"
else
  echo "    no UPDATE_DOWNLOAD_URL: skipping update.json"
fi

echo "==> done: dist/$exe_name"
