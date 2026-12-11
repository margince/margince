#!/usr/bin/env bash
# test-ci-test-budget.sh — prove the `ci` job's budget run fetches earlier runs
# only when the gate asks for them, and that what it fetches decides a stale
# entry. `gh` is stubbed on PATH, so no case reaches the network.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
failures=0
fail() { echo "FAIL: $*" >&2; failures=$((failures + 1)); }

# The stub lists STUB_RUNS as this repository's runs and STUB_FORK_RUNS as a
# fork's, and serves each run's log from $STUB_LOGS/<run>.log. STUB_LIST=FAIL
# fails the listing; every call is recorded in $work/calls.
mkdir -p "$work/bin"
cat >"$work/bin/gh" <<'STUB'
#!/usr/bin/env bash
echo "$*" >>"$STUB_CALLS"
if [[ "$1" == api ]]; then
  [[ "${STUB_LIST:-}" != FAIL ]] || { echo "HTTP 502" >&2; exit 1; }
  filter="$4"
  body='{"artifacts":['
  sep=""
  for run in ${STUB_RUNS:-}; do body+="$sep{\"expired\":false,\"workflow_run\":{\"id\":$run,\"repository_id\":1,\"head_repository_id\":1}}"; sep=,; done
  for run in ${STUB_FORK_RUNS:-}; do body+="$sep{\"expired\":false,\"workflow_run\":{\"id\":$run,\"repository_id\":1,\"head_repository_id\":2}}"; sep=,; done
  jq -r "$filter" <<<"$body]}"
  exit
fi
# gh run download <run> --repo R --name N --dir D
# Run 7 extracts its log and then fails, as a checksum error after the write does.
if [[ "$3" == 7 ]]; then mkdir -p "$9" && cp "$STUB_LOGS/1.log" "$9/check-backend.log"; exit 1; fi
[[ -f "$STUB_LOGS/$3.log" ]] || { echo "no artifact" >&2; exit 1; }
mkdir -p "$9" && cp "$STUB_LOGS/$3.log" "$9/check-backend.log"
STUB
chmod +x "$work/bin/gh"
export PATH="$work/bin:$PATH" REPO=example/repo RUN_ID=100
export STUB_CALLS="$work/calls" STUB_LOGS="$work/earlier"
export TEST_PACKAGE_BUDGET=10 TEST_BUDGET_WAIVERS="$work/waivers.txt"
mkdir -p "$work/logs/check-backend-log-solo" "$STUB_LOGS"
printf '50 example.com/slow covered\n' >"$TEST_BUDGET_WAIVERS"

covered() { printf 'ok  \texample.com/slow\t%s\tcoverage: 19.5%% of statements in ./...\n' "$1"; }
this_run() { covered "$1" >"$work/logs/check-backend-log-solo/check-backend.log"; }
earlier_run() { covered "$2" >"$STUB_LOGS/$1.log"; }

# run answers the wrapper's exit status, with a fresh call record.
run() {
  : >"$STUB_CALLS"
  bash "$root/scripts/ci-test-budget.sh" "$work/logs" >/dev/null 2>&1
}

# Run 3 is the slow one: a fast run beside it does not speak for the package.
earlier_run 1 3.0s
earlier_run 2 3.5s
earlier_run 3 7.0s
earlier_run 4 2.0s
earlier_run 5 2.5s
earlier_run 100 3.0s

this_run 30.0s
if ! run; then fail "a waived package under its ceiling failed"; fi
if [[ -s "$STUB_CALLS" ]]; then fail "a run no entry was fast in fetched earlier runs"; fi

this_run 3.0s
STUB_RUNS="1 2 4" run && fail "a covered entry fast in four runs kept its stale entry"
grep -q 'run download 1 ' "$STUB_CALLS" || fail "the stale verdict did not fetch the earlier runs"

STUB_RUNS="1 2 3" run || fail "a covered entry was called stale though an earlier run needed its ceiling"

STUB_RUNS="1 2" run || fail "two earlier runs were enough to call an entry stale"

STUB_RUNS="5 1" STUB_FORK_RUNS="2" run || fail "a fork's run counted toward a stale verdict"
grep -q 'run download 2 ' "$STUB_CALLS" && fail "a fork's run was downloaded"

STUB_LIST=FAIL run || fail "a failed listing called the entry stale, or failed the gate"

STUB_RUNS="1 2 6" run || fail "a run whose download failed counted toward a stale verdict"

STUB_RUNS="1 2 7" run || fail "a download that failed after writing its log counted toward a stale verdict"

STUB_RUNS="1 2 100" run || fail "this run's own log counted as an earlier run"

this_run 50.1s
STUB_RUNS="1 2 4" run && fail "a waived package past its ceiling passed"
[[ -s "$STUB_CALLS" ]] && fail "a ceiling failure fetched earlier runs"

if [[ "$failures" -gt 0 ]]; then
  echo "FAIL: test-ci-test-budget.sh — $failures case(s)" >&2
  exit 1
fi
echo "OK: test-ci-test-budget.sh"
