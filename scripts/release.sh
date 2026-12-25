#!/usr/bin/env bash
# Builds GlossPop for macOS and Windows locally, tags the commit and publishes
# a GitHub release with:
#   GlossPop-VERSION-macos-universal.dmg (+ .sha256), the macOS update ZIP,
#   GlossPop-VERSION-windows-amd64.exe (+ .sha256), also the Windows update,
#   update.json (both platforms), install-macos.sh, install-windows.ps1 and
#   the release notes.
#
# Usage: scripts/release.sh VERSION    (e.g. 0.1.0 or 0.2.0-beta.1)
# Needs: macOS (the Windows exe is cross-compiled), Go, curl and jq (both ship
# with macOS), a clean git tree on the commit to release, and a GitHub token.
# No GitHub CLI.
#
# The token is a fine-grained personal access token for this repository only,
# with the permission "Contents: Read and write". Store it once in the login
# keychain (the command asks for it, so it stays out of the shell history):
#   security add-generic-password -a "$USER" -s glosspop-github-release -w
# GLOSSPOP_GITHUB_TOKEN in the environment takes precedence over the keychain.
#
# The release is created as a draft, gets its files and is published only
# then, so the update check never sees a release without update.json.
set -euo pipefail

keychain_service="glosspop-github-release"
api="https://api.github.com"
uploads="https://uploads.github.com"

die() {
  echo "error: $*" >&2
  exit 1
}

version="${1:-}"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "usage: $0 VERSION   (e.g. 0.1.0 or 0.2.0-beta.1)" >&2
  exit 2
fi
if [[ "$(uname -s)" != "Darwin" ]]; then
  die "needs macOS (cgo for Wails, lipo, codesign, ditto, hdiutil, keychain)"
fi
for tool in curl jq git security; do
  command -v "$tool" >/dev/null 2>&1 || die "$tool is not installed"
done
if [[ -n "$(git status --porcelain)" ]]; then
  die "git tree is not clean; commit or stash first"
fi

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

tag="v$version"
prerelease=false
if [[ "$version" == *-* ]]; then prerelease=true; fi

# The repository of the origin remote: git@github.com:OWNER/REPO.git or
# https://github.com/OWNER/REPO(.git).
remote="$(git remote get-url origin)"
[[ "$remote" =~ github\.com[:/]([^/]+)/([^/]+)$ ]] || die "origin is not a GitHub repository: $remote"
repo="${BASH_REMATCH[1]}/${BASH_REMATCH[2]%.git}"
repo_url="https://github.com/$repo"
export UPDATE_FEED_URL="$repo_url/releases/latest/download/update.json"
export UPDATE_DOWNLOAD_URL="$repo_url/releases/download/$tag/"
export UPDATE_RELEASE_URL="$repo_url/releases/tag/$tag"

token="${GLOSSPOP_GITHUB_TOKEN:-}"
if [[ -z "$token" ]]; then
  token="$(security find-generic-password -a "$USER" -s "$keychain_service" -w 2>/dev/null)" || die "no GitHub token.
  Create a fine-grained token for $repo with \"Contents: Read and write\" at
  https://github.com/settings/personal-access-tokens/new and store it with:
    security add-generic-password -a \"\$USER\" -s $keychain_service -w"
fi

# github METHOD URL [curl options…] calls the GitHub API and prints the
# response body. The token goes to curl on stdin (--config -), never as an
# argument, so it does not show up in the process list.
github() {
  local method="$1" url="$2"
  shift 2
  local out status
  out="$(mktemp)"
  if ! status="$(printf 'header = "Authorization: Bearer %s"\n' "$token" |
    curl --silent --show-error --config - --request "$method" \
      --header "Accept: application/vnd.github+json" \
      --header "X-GitHub-Api-Version: 2022-11-28" \
      --output "$out" --write-out '%{http_code}' "$@" "$url")"; then
    rm -f "$out"
    die "GitHub $method ${url#https://*/}: request failed"
  fi
  if [[ "$status" != 2* ]]; then
    local message
    message="$(jq -r '.message // empty' "$out" 2>/dev/null || true)"
    rm -f "$out"
    die "GitHub $method ${url#https://*/}: HTTP $status${message:+ ($message)}"
  fi
  cat "$out"
  rm -f "$out"
}

echo "==> check GitHub access to $repo"
github GET "$api/repos/$repo" >/dev/null

# An existing tag must already name this commit: the files are built from HEAD.
head="$(git rev-parse HEAD)"
if local_tag="$(git rev-parse -q --verify "refs/tags/$tag^{commit}")" && [[ "$local_tag" != "$head" ]]; then
  die "tag $tag points to ${local_tag:0:7}, not to HEAD ${head:0:7}"
fi
remote_tag="$(git ls-remote --tags origin "refs/tags/$tag" "refs/tags/$tag^{}" | sort -k2 | tail -1 | cut -f1)"
if [[ -n "$remote_tag" && "$remote_tag" != "$head" ]]; then
  die "tag $tag on origin points to ${remote_tag:0:7}, not to HEAD ${head:0:7}"
fi

echo "==> make check + spike-test"
make check
make spike-test

echo "==> build $tag"
# macOS first: it writes update.json, the Windows build adds its entry.
make release-mac VERSION="$version"
make release-win VERSION="$version"

echo "==> tag + push $tag"
git rev-parse -q --verify "refs/tags/$tag" >/dev/null || git tag "$tag"
git push origin "$tag"

dmg="dist/GlossPop-$version-macos-universal.dmg"
exe="dist/GlossPop-$version-windows-amd64.exe"
files=("$dmg" "$dmg.sha256" scripts/install-macos.sh "dist/GlossPop-$version-macos-universal.zip"
  "$exe" "$exe.sha256" scripts/install-windows.ps1 dist/update.json)
jq -e '.archive.url and .archives["windows-amd64"].url' dist/update.json >/dev/null ||
  die "dist/update.json lacks the macOS or the Windows entry"
for f in "${files[@]}"; do
  [[ -f "$f" ]] || die "missing release file: $f"
done

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

echo "==> publish $tag"
# Drafts are not found by /releases/tags/…, so look the tag up in the list.
release="$(github GET "$api/repos/$repo/releases?per_page=100" |
  jq -c --arg tag "$tag" 'map(select(.tag_name == $tag)) | first // empty')"
if [[ -z "$release" ]]; then
  sed "s/VERSION/$version/g" .github/release-notes.md >"$work/notes.md"
  jq -n --arg tag "$tag" --arg name "GlossPop $version" --rawfile notes "$work/notes.md" \
    --argjson prerelease "$prerelease" \
    '{tag_name: $tag, name: $name, body: $notes, draft: true, prerelease: $prerelease,
      generate_release_notes: true}' >"$work/release.json"
  release="$(github POST "$api/repos/$repo/releases" \
    --header "Content-Type: application/json" --data-binary @"$work/release.json")"
  echo "    draft created"
else
  echo "    release exists, replacing its files"
fi
id="$(jq -r '.id' <<<"$release")"

for f in "${files[@]}"; do
  name="$(basename "$f")"
  old="$(jq -r --arg name "$name" '.assets[] | select(.name == $name) | .id' <<<"$release")"
  if [[ -n "$old" ]]; then
    github DELETE "$api/repos/$repo/releases/assets/$old" >/dev/null
  fi
  echo "    upload $name"
  github POST "$uploads/repos/$repo/releases/$id/assets?name=$name" \
    --header "Content-Type: application/octet-stream" --data-binary @"$f" >/dev/null
done

github PATCH "$api/repos/$repo/releases/$id" \
  --header "Content-Type: application/json" --data-binary '{"draft": false}' >/dev/null
echo "==> done: $UPDATE_RELEASE_URL"
