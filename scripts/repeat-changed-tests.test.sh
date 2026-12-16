#!/usr/bin/env bash
# The repeat job's own test, for the parts a wrong answer hides: a scope that
# misses a test file skips the job green, a log reader that misses a failure
# names no attempt, and a run outside the make profile fails every integration
# test before its body. backend/tools/changed-tests tests the plan.
#
# Usage: bash scripts/repeat-changed-tests.test.sh

set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/repeat-changed-tests.sh"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

FAILURES=0
fail() { echo "FAIL: $*" >&2; FAILURES=$((FAILURES + 1)); }

scope_of() { printf '%s\n' "$@" | GITHUB_OUTPUT="" bash "$SCRIPT" scope -; }

for path in backend/internal/thing/thing_test.go frontend/src/a.test.tsx frontend/scripts/b.spec.ts; do
  [[ "$(scope_of README.md "$path")" == *"run=true"* ]] || fail "a diff with $path skipped the job"
done
for path in backend/internal/thing/thing.go frontend/src/a.tsx docs/x.md extensions/unit/thing_test.go; do
  [[ "$(scope_of "$path")" == *"run=false"* ]] || fail "a diff with only $path ran the job"
done

# Two rounds of a parallel test and a subtest; TestFlaky fails on round two.
cat >"$TMP/go.log" <<'EOF'
=== RUN   TestFlaky
=== PAUSE TestFlaky
=== RUN   TestSteady
=== RUN   TestSteady/case
--- PASS: TestSteady (0.00s)
    --- PASS: TestSteady/case (0.00s)
=== CONT  TestFlaky
--- PASS: TestFlaky (0.00s)
=== RUN   TestFlaky
=== PAUSE TestFlaky
=== RUN   TestSteady
=== RUN   TestSteady/case
    --- FAIL: TestSteady/case (0.00s)
--- FAIL: TestSteady (0.00s)
=== CONT  TestFlaky
--- FAIL: TestFlaky (0.00s)
FAIL
EOF
named="$(bash "$SCRIPT" attempts 20 "$TMP/go.log")"
want="FAIL: TestSteady on attempt 2 of 20
FAIL: TestFlaky on attempt 2 of 20"
[[ "$named" == "$want" ]] || fail "the log reader named '$named', want '$want'"

# A -timeout panic names the tests it found running, and the attempt each was on.
printf '%b\n' '=== RUN   TestSeed' '--- PASS: TestSeed (1.00s)' '=== RUN   TestSeed' '=== RUN   TestSeed/case' \
  'panic: test timed out after 5m0s' '\trunning tests:' '\t\tTestSeed (4m59s)' '\t\tTestSeed/case (4m58s)' '' \
  'goroutine 1 [running]:' '\t\tTestNotRunning (0s)' >"$TMP/timeout.log"
named="$(bash "$SCRIPT" attempts 3 "$TMP/timeout.log")"
want="FAIL: TestSeed on attempt 2 of 3 ran past the 5m0s timeout"
[[ "$named" == "$want" ]] || fail "the log reader named '$named' for a timeout, want '$want'"

# Each integration package runs one round under three times its planned rounds,
# at least the floor and never past the lane's deadline. The other rounds get
# three times what that round took, or what the plan priced if that is more.
mkdir -p "$TMP/fakemake"
# The fake make passes the count it got, and says a round took FAKE_ROUND s.
cat >"$TMP/fakemake/make" <<'EOF'
#!/bin/sh
count="${IT_ARGS#-count=}"
echo "timeout=$INTEGRATION_TIMEOUT"
echo "it_args=$IT_ARGS"
for _ in $(seq "$count"); do echo "--- PASS: TestThing (${FAKE_ROUND:-1}.00s)"; done
printf 'ok  \texample/thing\t%d.25s\n' "$((count * ${FAKE_ROUND:-1}))"
EOF
chmod +x "$TMP/fakemake/make"
printf 'go-integration\t2\tbackend/internal/%s\t^(TestThing)$\t%s\n' quick 10 priced 100 slow 200 >"$TMP/it.tsv"
PATH="$TMP/fakemake:$PATH" COMPOSITION_FLAGS="" REPEAT_LOGS="$TMP/logs" REPEAT_IT_SECONDS=1000 INTEGRATION_TIMEOUT="" \
  bash "$SCRIPT" run "$TMP/it.tsv" origin/main >/dev/null || fail "the integration lane with a fake make failed"
[[ "$(grep -cx 'it_args=-count=1' "$TMP/logs/backend_internal_quick.go-integration.log")" -eq 2 ]] ||
  fail "the plan's two rounds did not run as one and then one more: $(cat "$TMP/logs/backend_internal_quick.go-integration.log")"
[[ "$(grep -cx 'timeout=300s' "$TMP/logs/backend_internal_quick.go-integration.log")" -eq 2 ]] ||
  fail "a quick package did not get the floor: $(cat "$TMP/logs/backend_internal_quick.go-integration.log")"
grep -qx 'timeout=600s' "$TMP/logs/backend_internal_priced.go-integration.log" ||
  fail "a package did not get three times its priced rounds: $(cat "$TMP/logs/backend_internal_priced.go-integration.log")"
grep -qxE 'timeout=(99[0-9]|1000)s' "$TMP/logs/backend_internal_slow.go-integration.log" ||
  fail "a slow package ran past the lane's deadline: $(cat "$TMP/logs/backend_internal_slow.go-integration.log")"
# The plan prices a round at 10 s and the round takes 120.25 s: ten rounds need
# far more than the 300 s the plan alone gives them.
printf 'go-integration\t10\tbackend/internal/unlisted\t^(TestThing)$\t10\n' >"$TMP/unlisted.tsv"
PATH="$TMP/fakemake:$PATH" COMPOSITION_FLAGS="" REPEAT_LOGS="$TMP/unlisted" REPEAT_IT_SECONDS=5000 INTEGRATION_TIMEOUT="" \
  FAKE_ROUND=120 bash "$SCRIPT" run "$TMP/unlisted.tsv" origin/main >/dev/null || fail "a package of ten slow rounds failed"
unlisted="$(grep -E '^(timeout|it_args)=' "$TMP/unlisted/backend_internal_unlisted.go-integration.log" | tr '\n' ' ')"
[[ "$unlisted" == "timeout=300s it_args=-count=1 timeout=3267s it_args=-count=9 " ]] ||
  fail "the rounds after the first were not timed by it: $unlisted"
late="$(PATH="$TMP/fakemake:$PATH" COMPOSITION_FLAGS="" REPEAT_IT_SECONDS=30 INTEGRATION_TIMEOUT="" \
  bash "$SCRIPT" run "$TMP/it.tsv" origin/main 2>&1)" && fail "a lane with no time left passed"
[[ "$late" == *"backend/internal/quick did not run"* ]] || fail "a lane with no time left ran a package: $late"
PATH="$TMP/fakemake:$PATH" COMPOSITION_FLAGS="" REPEAT_LOGS="$TMP/named" INTEGRATION_TIMEOUT=42s \
  bash "$SCRIPT" run "$TMP/it.tsv" origin/main >/dev/null || fail "the integration lane with a named timeout failed"
grep -qx 'timeout=42s' "$TMP/named/backend_internal_slow.go-integration.log" ||
  fail "a named INTEGRATION_TIMEOUT did not reach make: $(cat "$TMP/named/backend_internal_slow.go-integration.log")"

# The template holds the examples' ledgers; a composition without them makes
# every clone refuse its test, so the run stops before it composes.
printf 'go-unit\t3\tbackend/internal/thing\t^(TestThing)$\n' >"$TMP/plan.tsv"
status=0
outside="$(env -u COMPOSITION_FLAGS bash "$SCRIPT" run "$TMP/plan.tsv" origin/main 2>&1)" || status=$?
[[ "$status" -eq 2 && "$outside" == *"make repeat-changed-tests"* ]] ||
  fail "a run outside the make profile went on (status $status): $outside"

mkdir "$TMP/bin"
printf '#!/bin/sh\nexit 0\n' >"$TMP/bin/pnpm"
chmod +x "$TMP/bin/pnpm"
printf 'vitest\t1\tsrc/example.test.ts\t\n' >"$TMP/vitest.tsv"
for base in origin/main origin/develop; do
  replay="$(PATH="$TMP/bin:$PATH" TEST_SHUFFLE_SEED=22413 \
    bash "$SCRIPT" run "$TMP/vitest.tsv" "$base")"
  [[ "$replay" == *"replay: make repeat-changed-tests REPEAT_BASE=$base TEST_SHUFFLE_SEED=22413"* ]] ||
    fail "the replay dropped the base $base or the seed: $replay"
done

root="$(cd "$(dirname "$SCRIPT")/.." && pwd)"
shuffle_note() {
  make --no-print-directory --dry-run -o composition -C "$1" "$2" TEST_SHUFFLE_SEED=22413 |
    sed -n '/^echo ".*test order.*replay:/p'
}
for target in test-cached test-solo test-uncached test-extensions; do
  note="$(shuffle_note "$root/backend" "$target")"
  [[ "$note" == *"or cd backend && GOWORK="*"/build/composition/go.work go test -shuffle=22413 <package>"* ]] ||
    fail "$target package replay lost the composed workspace or working directory: $note"
done
note="$(shuffle_note "$root" fe-test-ext)"
[[ "$note" == *"TEST_SHUFFLE_SEED=22413 MARGINCE_COMPOSITION_FRONTEND=../build/composition/frontend pnpm test:ext <file>"* ]] ||
  fail "the extension file replay lost its composed registry or test config: $note"
note="$(shuffle_note "$root" fe-unit)"
[[ "$note" == *"TEST_SHUFFLE_SEED=22413 pnpm exec vitest run <file>"* ]] ||
  fail "the core file replay changed configs: $note"

if ((FAILURES > 0)); then
  echo "repeat-changed-tests.test: $FAILURES failure(s)" >&2
  exit 1
fi
echo "OK: repeat-changed-tests scope and attempt names"
