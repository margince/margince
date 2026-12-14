#!/usr/bin/env bash
# The test-budget gate's own test. The gate runs only on CI, against CI's own
# log, so a refusal that stopped firing would show as a green CI run and
# nothing else. Each case feeds a fake `go test` log and a fake waiver ledger.
#
#   1. Packages under the budget pass.               (the control)
#   2. A package over the budget fails.
#   3. A coverage tail does not hide the time.
#   4. A waived package under its ceiling passes.
#   5. A waived package past its ceiling FAILS.     (the ratchet)
#   6. A waived package back under the budget asks for earlier runs (exit 3),
#      FAILS once three earlier runs agree (the stale entry), and passes when
#      one of them needed its ceiling or too few ran it.
#   7. A waiver for a package the log never ran FAILS.
#   8. A waived package the log replayed from cache passes.
#   9. A log with no timed line FAILS.               (the short census)
#  10. A waived package whose tests failed FAILS, and is not called stale.
#  11. A `covered` waiver measured fast without coverage passes.
#  12. A `covered` waiver measured fast with coverage FAILS over four runs,
#      and passes when an earlier covered run needed its ceiling.
#  13. A `covered` waiver past its ceiling without coverage FAILS.
#  14. A plain waiver measured fast with coverage FAILS.     (as before)
#  15. A `covered` waiver the log never ran FAILS.
#
# Usage: bash scripts/check-test-budget.test.sh
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
GATE="$SCRIPT_DIR/check-test-budget.sh"
FAILURES=0

fail() { echo "FAIL: $*" >&2; FAILURES=$((FAILURES + 1)); }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
LOG="$TMP/go-test.log"
WAIVERS="$TMP/waivers.txt"
EARLIER="$TMP/earlier"

# run answers the gate's exit status over $LOG, with the waiver ledger built
# from the arguments ("<ceiling> <pkg> [covered]" each) and a budget of 10 s.
run() {
  printf '%s\n' "$@" >"$WAIVERS"
  TEST_PACKAGE_BUDGET=10 TEST_BUDGET_WAIVERS="$WAIVERS" \
    bash "$GATE" "$LOG" >/dev/null 2>&1
}

# stale_status answers the gate's exit status with $EARLIER as its earlier
# runs; it takes the waiver ledger as run does.
stale_status() {
  printf '%s\n' "$@" >"$WAIVERS"
  TEST_PACKAGE_BUDGET=10 TEST_BUDGET_WAIVERS="$WAIVERS" TEST_BUDGET_EARLIER="$EARLIER" \
    bash "$GATE" "$LOG" >/dev/null 2>&1
}

# earlier writes one earlier run per argument, each the slow package's time
# with a coverage tail.
earlier() {
  rm -rf "$EARLIER" && mkdir -p "$EARLIER"
  local n=0
  for secs in "$@"; do
    n=$((n + 1))
    printf 'ok  \texample.com/slow\t%s\tcoverage: 19.5%% of statements\n' "$secs" >"$EARLIER/run-$n.log"
  done
}

# log writes go test's own line shape: "ok", two spaces, a tab, the package.
log() { printf 'ok  \t%s\t%s\n' "$@" >"$LOG"; }

log example.com/fast 3.200s example.com/slow 9.900s
if ! run; then
  fail "packages under the budget do not pass — the fixture is wrong, and every case below is meaningless"
fi

log example.com/fast 3.200s example.com/slow 10.500s
if run; then fail "a package over the budget passed"; fi

# The fast line keeps the census honest, so only the tail decides this case.
log example.com/fast 3.200s
printf 'ok  \texample.com/slow\t10.500s\tcoverage: 71.0%% of statements\n' >>"$LOG"
if run; then fail "a coverage tail hid a package over the budget"; fi

log example.com/fast 3.200s example.com/slow 40.000s
if ! run "50 example.com/slow"; then fail "a waived package under its ceiling failed"; fi

log example.com/fast 3.200s example.com/slow 50.100s
if run "50 example.com/slow"; then fail "a waived package past its ceiling passed"; fi

# Clear of the budget by the removal margin: the package is genuinely fast,
# so the ceiling goes.
log example.com/fast 3.200s example.com/slow 3.000s
run "50 example.com/slow"
if [[ $? -ne 3 ]]; then fail "a waived package back under the budget did not ask for earlier runs"; fi
earlier 3.000s 2.000s 3.500s
stale_status "50 example.com/slow"
if [[ $? -ne 1 ]]; then fail "a waived package fast in four runs kept its stale entry"; fi

# One earlier run needed the ceiling, so the fast one is the runner, not the
# package. The spread of a covered package's runs reaches 3.5x.
earlier 3.000s 9.000s 3.500s
if ! stale_status "50 example.com/slow"; then fail "a fast run called an entry stale that an earlier run needed"; fi

earlier 3.000s 2.000s
if ! stale_status "50 example.com/slow"; then fail "three runs were enough to call an entry stale"; fi

# Under the budget, but not by that margin. One noisy run puts it over again,
# and a gate that demanded the ceiling here failed whichever way the next run
# landed: stale entry with it, over budget without.
log example.com/fast 3.200s example.com/slow 6.000s
if ! run "50 example.com/slow"; then
  fail "a waived package a hair under the budget was told to drop its ceiling, which the next run needs"
fi

log example.com/fast 3.200s
if run "50 example.com/renamed"; then fail "a waiver for a package the log never ran passed"; fi

log example.com/fast 3.200s example.com/slow "(cached)"
if ! run "50 example.com/slow"; then fail "a waived package replayed from cache failed as missing"; fi

printf '?   \texample.com/empty\t[no test files]\n' >"$LOG"
if run; then fail "a log with no timed package line passed"; fi

# A failed package prints no `ok` line. Telling its author to drop the waiver
# would send them to delete a ceiling the next green run still needs.
log example.com/fast 3.200s
printf 'FAIL\texample.com/slow\t97.377s\n' >>"$LOG"
if run "50 example.com/slow"; then fail "a waived package whose tests failed passed"; fi
budget_out="$(TEST_PACKAGE_BUDGET=10 TEST_BUDGET_WAIVERS="$WAIVERS" bash "$GATE" "$LOG" 2>&1 || true)"
if grep -q 'never ran' <<<"$budget_out"; then
  fail "a waived package whose tests failed was reported as never run"
fi

# CI runs a package with or without coverage by PR, and the uncovered run is
# the faster one, so it cannot speak for a ceiling set under coverage.
log example.com/fast 3.200s example.com/slow 3.000s
if ! run "50 example.com/slow covered"; then
  fail "a covered waiver was called stale from a run without coverage"
fi

log example.com/fast 3.200s
printf 'ok  \texample.com/slow\t3.000s\tcoverage: 19.5%% of statements in ./...\n' >>"$LOG"
earlier 3.000s 2.000s 3.500s
stale_status "50 example.com/slow covered"
if [[ $? -ne 1 ]]; then fail "a covered waiver measured fast under coverage kept its stale entry"; fi
earlier 3.000s 9.000s 3.500s
if ! stale_status "50 example.com/slow covered"; then
  fail "a covered waiver was called stale though an earlier covered run needed its ceiling"
fi
# An uncovered earlier run is fast for another reason, so it is not one of the four.
earlier 3.000s 2.000s
printf 'ok  \texample.com/slow\t2.000s\n' >"$EARLIER/run-plain.log"
if ! stale_status "50 example.com/slow covered"; then
  fail "an earlier run without coverage counted toward a covered entry's stale verdict"
fi

log example.com/fast 3.200s example.com/slow 50.100s
if run "50 example.com/slow covered"; then fail "a covered waiver past its ceiling without coverage passed"; fi

log example.com/fast 3.200s
printf 'ok  \texample.com/slow\t3.000s\tcoverage: 19.5%% of statements in ./...\n' >>"$LOG"
earlier 3.000s 2.000s 3.500s
stale_status "50 example.com/slow"
if [[ $? -ne 1 ]]; then fail "a plain waiver measured fast under coverage kept its stale entry"; fi

log example.com/fast 3.200s
if run "50 example.com/renamed covered"; then fail "a covered waiver for a package the log never ran passed"; fi

if [[ "$FAILURES" -gt 0 ]]; then
  echo "FAIL: check-test-budget.test.sh — $FAILURES case(s)" >&2
  exit 1
fi
# Counted from the fixtures below rather than written down, because a total
# kept in step by hand stops being true.
echo "OK: check-test-budget.test.sh — $(grep -c '^log \|^printf .ok' "$0") cases"
