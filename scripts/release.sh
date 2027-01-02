#!/usr/bin/env bash
# Compare artifact hashes before packaging so ZIP timestamps cannot trigger a release.
set -euo pipefail

dist="${1:?usage: release.sh DIST_DIR}"
sha="${GITHUB_SHA:?}"
repo="${GITHUB_REPOSITORY:?}"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

latest_tag="$(gh release list --repo "$repo" --exclude-drafts --exclude-pre-releases --limit 1 --json tagName --jq '.[0].tagName // empty')"
if [ -n "$latest_tag" ]; then
  gh release download "$latest_tag" --repo "$repo" --pattern manifest.json --dir "$tmp" --clobber
  old_files="$(jq -ceS '.files' "$tmp/manifest.json")"
  new_files="$(jq -ceS '.files' "$dist/manifest.json")"
  if [ "$old_files" = "$new_files" ]; then
    echo "Content unchanged since release $latest_tag; skipping release"
    exit 0
  fi
fi

(cd "$dist" && zip -q -X -MM -r "$tmp/sing-box.zip" sing-box -i '*.srs')

read -r timestamp title < <(date -u +'%Y.%m.%d-%H%M%S %Y-%m-%d %H:%M UTC')
tag="${timestamp}-${GITHUB_RUN_ID:?}-attempt${GITHUB_RUN_ATTEMPT:-1}"

gh release create "$tag" \
  --repo "$repo" \
  --target "$sha" \
  --latest \
  --title "$title" \
  --notes "Auto-built geo artifacts from commit ${sha}." \
  "$dist/geoip.dat" \
  "$dist/geosite.dat" \
  "$tmp/sing-box.zip" \
  "$dist/manifest.json"

echo "published release $tag"
