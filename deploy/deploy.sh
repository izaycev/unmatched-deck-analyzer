#!/usr/bin/env bash
set -euo pipefail

release_tag=${1:?Pass the full commit SHA}
if [[ ! "$release_tag" =~ ^[0-9a-f]{40}$ ]]; then
  echo 'Expected a full commit SHA' >&2
  exit 2
fi

release_dir=$(cd -- "$(dirname -- "$0")" && pwd)
root=$(cd -- "$release_dir/../.." && pwd)
export UMATCH_IMAGE_TAG="$release_tag"
compose=(docker compose --project-name unmatched-production --project-directory "$root" --env-file "$root/.env" -f "$release_dir/compose.production.yml")

"${compose[@]}" pull api web
if ! "${compose[@]}" up -d --wait --wait-timeout 120; then
  "${compose[@]}" ps >&2
  exit 1
fi
printf 'UMATCH_IMAGE_TAG=%s\n' "$release_tag" > "$root/.release.env.tmp"
mv -- "$root/.release.env.tmp" "$root/.release.env"
ln -sfn -- "$release_dir" "$root/current"
