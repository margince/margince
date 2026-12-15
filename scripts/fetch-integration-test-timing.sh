#!/usr/bin/env bash
# Write the integration lane's test durations to OUT from the newest green
# fan-ins: each test's mean over the five newest test-timing-integration
# artifacts of this repository's own branches (refresh-integration-test-timing.sh).
#
# The build job reads them from the artifacts on every run. An actions cache
# entry shared one size limit with the build caches, and those pushed it out
# within hours, so the shards fell back to the committed file.
#
# Exits non-zero and leaves OUT untouched when there is nothing to weigh by or
# a download fails; the caller then splits by the committed file.
#
# Usage: REPO=owner/name scripts/fetch-integration-test-timing.sh OUT
#   COMMITTED_TIMING names the committed weights (default
#   scripts/integration-test-timing.txt).
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
committed="${COMMITTED_TIMING:-$root/scripts/integration-test-timing.txt}"
out="${1:?usage: $0 OUT}"
repo="${REPO:?REPO must name owner/name}"
runs="${TIMING_RUNS:-5}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# A fork's pull request writes what its own code measured, so it could skew the
# split; a floor on every weight (scripts/lib-laneorder.sh) keeps even skewed
# times from piling a package onto one shard.
urls="$(gh api "repos/$repo/actions/artifacts?name=test-timing-integration&per_page=50" \
  --jq "[.artifacts[] | select(.expired == false and .workflow_run.head_repository_id == .workflow_run.repository_id)][:$runs][].archive_download_url")"
n=0
while IFS= read -r url; do
  [[ -n "$url" ]] || continue
  n=$((n + 1))
  gh api "$url" >"$work/$n.zip"
  unzip -o -q "$work/$n.zip" -d "$work/$n"
done <<<"$urls"
if ((n == 0)); then
  echo "FAIL: no test-timing-integration artifact to weigh the tests by" >&2
  exit 1
fi
"$root/scripts/refresh-integration-test-timing.sh" -o "$work/timing.txt" "$work"/*/test-timing.txt
# A test none of these runs ran, such as one this change adds, keeps its
# committed weight instead of its package's mean.
cat "$work"/*/test-timing.txt >"$work/ran.txt"
awk -F'|' 'NR == FNR { ran[$1 "|" $2 "|" $3] = 1; next }
  !/^#/ && NF == 4 && $3 != "*" && !(($1 "|" $2 "|" $3) in ran)' "$work/ran.txt" "$committed" >"$work/unrun.txt"
cat "$work/unrun.txt" >>"$work/timing.txt"
mv "$work/timing.txt" "$out"
