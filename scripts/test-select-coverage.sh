#!/usr/bin/env bash
# Runs each integration test file of the backend module as a process of its
# own, from the lane's covered binaries, and keeps the blocks each run
# executed. `test-select map` joins the output into the map that picks tests.
#
#   test-select-coverage.sh OUT
#
# INTEGRATION_BIN_DIR names the binaries _lane-integration-build.yml packs.
# TEST_SELECT_SHARD ("k/N", default 1/1) runs every N-th test file from the
# k-th. INTEGRATION_JOBS sets how many files run at once (default 4).
#
# For each test file, OUT gets `<key>.res`, holding
# `dir|file|exit|seconds|Test,Test`, and `<key>.cov.gz`, holding the textfmt
# lines of the executed blocks. A failed run is kept: its coverage may stop
# short, and the map marks the file to be always picked.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${1:?usage: test-select-coverage.sh OUT}"
BIN_DIR="${INTEGRATION_BIN_DIR:?name the lane binaries in INTEGRATION_BIN_DIR}"
SHARD="${TEST_SELECT_SHARD:-1/1}"
JOBS="${INTEGRATION_JOBS:-4}"
SHARD_IDX="${SHARD%/*}" SHARD_TOTAL="${SHARD#*/}"
[[ "$SHARD_IDX" =~ ^[0-9]+$ && "$SHARD_TOTAL" =~ ^[0-9]+$ && "$SHARD_IDX" -ge 1 && "$SHARD_IDX" -le "$SHARD_TOTAL" ]] ||
  { echo "FAIL: TEST_SELECT_SHARD is \"$SHARD\", want k/N with 1 <= k <= N"; exit 1; }

# shellcheck source=lib-laneorder.sh
source "$ROOT/scripts/lib-laneorder.sh"
# shellcheck source=lib-testdb.sh
source "$ROOT/scripts/lib-testdb.sh"

mkdir -p "$OUT"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

# The lane's own discovery decides which tests exist. This script only groups
# them by file, and fails when its grouping and that discovery disagree.
lane_discover "$WORK/untagged" "$ROOT/backend" | awk -F'|' '{ print $2 "|" $3 }' |
  LC_ALL=C sort -u > "$WORK/discovered"
while IFS= read -r rel; do
  dir="${rel#./}"
  for file in "$ROOT/backend/$dir"/*_test.go; do
    awk -v rel="$rel" -v file="${file##*/}" '
      /^func Test[A-Za-z0-9_]*\(/ { name = substr($0, 6); sub(/\(.*/, "", name); print rel "|" file "|" name }
    ' "$file"
  done
done < <(cut -d'|' -f1 "$WORK/discovered" | LC_ALL=C sort -u) |
  awk -F'|' 'NR == FNR { lane[$1 "|" $2] = 1; next } ($1 "|" $3) in lane' "$WORK/discovered" - > "$WORK/by-file"
if ! diff <(cut -d'|' -f1,3 "$WORK/by-file" | LC_ALL=C sort -u) "$WORK/discovered" > "$WORK/gap"; then
  echo "FAIL: grouping the lane's tests by file lost or added tests:"
  cat "$WORK/gap"
  exit 1
fi
awk -F'|' '
  { key = $1 "|" $2; if (key in tests) tests[key] = tests[key] "," $3; else { order[++n] = key; tests[key] = $3 } }
  END { for (i = 1; i <= n; i++) print order[i] "|" tests[order[i]] }
' "$WORK/by-file" | awk -v k="$SHARD_IDX" -v n="$SHARD_TOTAL" '(NR - 1) % n == k - 1' > "$WORK/groups"
echo "test-select-coverage: shard $SHARD runs $(wc -l < "$WORK/groups" | tr -d ' ') of $(cut -d'|' -f1,2 "$WORK/by-file" | LC_ALL=C sort -u | wc -l | tr -d ' ') test files"

export MARGINCE_MIGRATE_BIN="$BIN_DIR/migrate"
resolve_it_timeout
resolve_test_redis
resolve_test_blobstore
declare_lane_budget "$JOBS"
parse_test_dsn
[[ -n "${INTEGRATION_TEMPLATE_READY:-}" ]] || ensure_template
prepare_test_extension_manifest "$WORK"

# cover_one SLOT REL FILE TESTS: one test file on a clone of its own.
cover_one() {
  local slot="$1" rel="$2" file="$3" tests="$4"
  local dir="${rel#./}" key db pod log st=0 t0
  key="$(printf '%s__%s' "$dir" "${file%.go}" | tr '/.' '__')"
  # margince_it_, a prefix testdb lets a legacy fixture write to.
  db="margince_it_cover_${slot}_$$"
  pod="$WORK/pod-$slot"
  log="$OUT/$key.log"
  rm -rf "$pod" && mkdir -p "$pod"
  make_clone "$db"
  t0="$SECONDS"
  ( cd "$ROOT/backend/$dir" &&
      MARGINCE_ENV=dev MARGINCE_TEST_TEMPLATE="$TEMPLATE_NAME" \
      MARGINCE_TEST_DSN="$(owner_clone_dsn "$db")" MARGINCE_TEST_APP_DSN="$(app_clone_dsn "$db")" \
      MARGINCE_TEST_BLOBSTORE_BUCKET="$(bucket_for "cover$slot")" \
      "$BIN_DIR/$rel/integration.test" -test.count=1 -test.parallel="$LANE_TEST_PARALLEL" -test.timeout="$IT_TIMEOUT" \
        -test.run="^(${tests//,/|})\$" -test.gocoverdir="$pod" ) > "$log" 2>&1 || st=$?
  local seconds=$(( SECONDS - t0 ))
  drop_clone "$db" || { echo "FAIL: clone $db was not dropped" >> "$log"; st=1; }
  go tool covdata textfmt -i="$pod" -o="$pod.txt"
  awk 'NR > 1 && $NF > 0' "$pod.txt" | gzip -c > "$OUT/$key.cov.gz"
  printf '%s|%s|%s|%s|%s\n' "$dir" "$file" "$st" "$seconds" "$tests" > "$OUT/$key.res"
  [[ "$st" != 0 ]] || rm -f "$log"
  rm -rf "$pod" "$pod.txt"
}
export -f cover_one make_clone drop_clone owner_clone_dsn app_clone_dsn bucket_for db_admin
export ROOT OUT WORK BIN_DIR TEMPLATE_NAME LANE_TEST_PARALLEL IT_TIMEOUT

# Slot s takes every JOBS-th group, so each slot's clone name is its own. A
# slot that stops early leaves groups unmapped, so its failure fails the shard.
pids=()
for (( slot = 0; slot < JOBS; slot++ )); do
  awk -v s="$slot" -v j="$JOBS" '(NR - 1) % j == s' "$WORK/groups" | while IFS='|' read -r rel file tests; do
    cover_one "$slot" "$rel" "$file" "$tests"
  done &
  pids+=("$!")
done
slots_failed=0
for pid in "${pids[@]}"; do
  wait "$pid" || slots_failed=$((slots_failed + 1))
done
if (( slots_failed > 0 )); then
  echo "test-select-coverage: $slots_failed of $JOBS slots stopped early; their test files are not mapped" >&2
  exit 1
fi
covered="$(find "$OUT" -name '*.res' | wc -l | tr -d ' ')"
failed="$(find "$OUT" -name '*.res' -exec cat {} + | awk -F'|' '$3 != 0' | wc -l | tr -d ' ')"
echo "test-select-coverage: $covered test files covered, $failed failed (kept, and always picked)"
