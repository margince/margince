#!/usr/bin/env bash
# Holds the integration lane's failed tests against what test-select would
# have picked for this tree, and says which failed test the pick would have
# skipped. The lane itself still runs every test.
#
#   test-select-shadow.sh SHARDS OUT
#
# SHARDS holds the lane's downloaded integration-shard-* artifacts. OUT gets
# the map, the diff, pick.json and summary.md. REPO names the repository and
# GH_TOKEN reads its runs. With no map yet, the script says so and exits 0.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SHARDS="${1:?usage: test-select-shadow.sh SHARDS OUT}"
OUT="${2:?usage: test-select-shadow.sh SHARDS OUT}"
REPO="${REPO:?name the repository in REPO}"
mkdir -p "$OUT"

run="$(gh run list -R "$REPO" --workflow test-select-map.yml --branch main --status success --limit 1 --json databaseId -q '.[0].databaseId')"
if [[ -z "$run" ]]; then
  echo "test-select: no map yet; the test-select-map workflow has not passed on main" | tee "$OUT/summary.md"
  exit 0
fi
gh run download "$run" -R "$REPO" -n test-select-map -D "$OUT"
commit="$(gzip -dc "$OUT/test-select-map.json.gz" | jq -r .commit)"
git -C "$ROOT" fetch --quiet --no-tags --depth=1 origin "$commit"
git -C "$ROOT" diff -U0 "$commit" HEAD > "$OUT/diff"
(cd "$ROOT/backend" && GOWORK="$ROOT/go.work" go run ./tools/test-select pick -root "$ROOT" -map "$OUT/test-select-map.json.gz") \
  < "$OUT/diff" > "$OUT/pick.json"

# A shard that wrote no failed.txt stopped before its verdict, so its failed
# tests are unknown; the summary says so instead of reading as a clean run.
shards=0 silent=0
: > "$OUT/failed"
for dir in "$SHARDS"/integration-shard-*/; do
  [[ -d "$dir" ]] || continue
  shards=$((shards + 1))
  if [[ -f "$dir/failed.txt" ]]; then
    cat "$dir/failed.txt" >> "$OUT/failed"
  else
    silent=$((silent + 1))
  fi
done
LC_ALL=C sort -u -o "$OUT/failed" "$OUT/failed"
(cd "$ROOT/backend" && GOWORK="$ROOT/go.work" go run ./tools/test-select check -pick "$OUT/pick.json") \
  < "$OUT/failed" > "$OUT/summary.md"
if (( shards == 0 || silent > 0 )); then
  printf '\n%d of %d shard artifacts hold no failed.txt: their failed tests are unknown.\n' "$silent" "$shards" >> "$OUT/summary.md"
fi
cat "$OUT/summary.md"
