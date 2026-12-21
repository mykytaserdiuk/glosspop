#!/usr/bin/env bash
# Builds GlossPop.app locally, tags the commit and publishes a GitHub release
# with the same files the old CI workflow produced:
#   GlossPop-VERSION-macos-universal.dmg (+ .sha256), the update ZIP,
#   update.json, install-macos.sh and the release notes.
#
# Usage: scripts/release-macos.sh VERSION    (e.g. 0.1.0 or 0.2.0-beta.1)
# Needs: macOS, Go, gh (signed in), a clean git tree on the commit to release.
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
command -v gh >/dev/null 2>&1 || { echo "error: gh (GitHub CLI) is not installed" >&2; exit 1; }
gh auth status >/dev/null 2>&1 || { echo "error: gh is not signed in (gh auth login)" >&2; exit 1; }
if [[ -n "$(git status --porcelain)" ]]; then
  echo "error: git tree is not clean; commit or stash first" >&2
  exit 1
fi

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

tag="v$version"
prerelease=false
if [[ "$version" == *-* ]]; then prerelease=true; fi

repo_url="$(gh repo view --json url -q .url)" # https://github.com/OWNER/REPO
repo="$(gh repo view --json nameWithOwner -q .nameWithOwner)"
export UPDATE_FEED_URL="$repo_url/releases/latest/download/update.json"
export UPDATE_DOWNLOAD_URL="$repo_url/releases/download/$tag/"
export UPDATE_RELEASE_URL="$repo_url/releases/tag/$tag"

echo "==> make check + spike-test"
make check
make spike-test

echo "==> build $tag"
make release-mac VERSION="$version"

echo "==> tag + push $tag"
git rev-parse -q --verify "refs/tags/$tag" >/dev/null || git tag "$tag"
git push origin "$tag"

dmg="dist/GlossPop-$version-macos-universal.dmg"
files=("$dmg" "$dmg.sha256" scripts/install-macos.sh "dist/GlossPop-$version-macos-universal.zip" dist/update.json)

echo "==> publish $tag"
if gh release view "$tag" --repo "$repo" >/dev/null 2>&1; then
  gh release upload "$tag" "${files[@]}" --clobber --repo "$repo"
else
  notes="$(mktemp)"
  trap 'rm -f "$notes"' EXIT
  sed "s/VERSION/$version/g" .github/release-notes.md > "$notes"
  prerelease_flag=()
  if [[ "$prerelease" == "true" ]]; then prerelease_flag=(--prerelease); fi
  gh release create "$tag" "${files[@]}" \
    --repo "$repo" \
    --verify-tag \
    --title "GlossPop $version" \
    --notes-file "$notes" \
    --generate-notes \
    "${prerelease_flag[@]}"
fi
echo "==> done: $UPDATE_RELEASE_URL"
