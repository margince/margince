#!/usr/bin/env bash
# The frontend length gate's own test. Its refusals cannot be exercised against
# the real tree, where each would be a real failure, so the tree here is fake
# and the gate reads it through FE_FILE_LENGTH_ROOT and its siblings.
#
# The caps are lowered for the fixtures rather than writing thousand-line files:
# the gate takes them from the environment already, and a 12-line ceiling
# exercises the same comparisons a 500-line one does.
#
# Each property plants a defect the gate must catch, with a
# legitimate shape it must not:
#
#   1. A file under the cap passes.                (the control)
#   2. A product file over the cap fails.
#   3. A .test.tsx file over the PRODUCT cap passes — it has the wider one.
#   4. …and over the wider one fails, so 3 is not simply "tests are exempt".
#   5. All four fixture spellings take the wider ceiling.
#
# Usage: bash scripts/check-fe-file-length.test.sh
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
GATE="$SCRIPT_DIR/check-fe-file-length.sh"
FAILURES=0

fail() { echo "FAIL: $*" >&2; FAILURES=$((FAILURES + 1)); }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# lines writes a file of exactly n lines under the fake source root.
lines() {
  local path="$TMP/src/$1" count="$2"
  mkdir -p "$(dirname "$path")"
  : >"$path"
  for ((i = 0; i < count; i++)); do echo "const line$i = $i;" >>"$path"; done
}

# scriptlines writes one under the fake BUILD-SCRIPT root, the second tree the
# gate walks.
scriptlines() {
  local path="$TMP/scripts/$1" count="$2"
  mkdir -p "$(dirname "$path")"
  : >"$path"
  for ((i = 0; i < count; i++)); do echo "const line$i = $i;" >>"$path"; done
}

# report answers what the gate says over the fake tree, with its exit status.
report() {
  FE_FILE_LINE_CAP=10 FE_TEST_FILE_LINE_CAP=20 \
    FE_FILE_LENGTH_ROOT="$TMP/src" FE_FILE_LENGTH_SCRIPTS_ROOT="$TMP/scripts" \
    FE_FILE_LENGTH_E2E_ROOT="$TMP/e2e" \
    bash "$GATE" 2>&1
}

# run answers the exit status alone.
run() { report >/dev/null; }

# e2elines writes one under the fake browser-spec root, the third tree.
e2elines() {
  local path="$TMP/e2e/$1" count="$2"
  mkdir -p "$(dirname "$path")"
  : >"$path"
  for ((i = 0; i < count; i++)); do echo "const line$i = $i;" >>"$path"; done
}

reset() { rm -rf "$TMP/src" "$TMP/scripts" "$TMP/e2e"; mkdir -p "$TMP/src" "$TMP/scripts" "$TMP/e2e"; }

# 1. The control. Without it every refusal below could be the fixture failing
# to build a tree at all.
reset
lines "screens/small.tsx" 5
if ! run; then
  fail "a tree under the cap does not pass — the fixture is wrong, and every case below is meaningless"
fi

# 2. The plain cap on product code.
reset
lines "screens/big.tsx" 11
if run; then fail "a product file over the cap passed"; fi

# 3. A test file takes the WIDER ceiling: over the product cap, under the test
# cap, and therefore fine.
reset
lines "screens/big.test.tsx" 15
if ! run; then fail "a test file between the two caps was refused the wider ceiling"; fi

# 4. …but the wider one is a ceiling and not an exemption.
reset
lines "screens/huge.test.tsx" 21
if run; then fail "a test file over the TEST cap passed — the wider ceiling read as no ceiling"; fi

# 5. Every fixture spelling the tree uses. A predicate that knew only the
# dotted form would hand the other three the product cap.
for name in "screens/a.fixtures.ts" "screens/fixtures.ts" "screens/fixture.ts" "screens/test-fixtures.ts"; do
  reset
  lines "$name" 15
  if ! run; then fail "$name was not read as a fixture, so it took the product cap"; fi
done

# 5b. A test's sweep module is test code too.
reset
lines "screens/a.sweep.ts" 15
if ! run; then fail "a .sweep.ts was not read as test code, so it took the product cap"; fi

# 5c. Generated output is exempt like *_gen.go: its length is the generator's.
reset
lines "lib/table.gen.ts" 600
if ! run; then fail "a generated .gen.ts over the cap failed, though the generator owns its length"; fi

# 6. The build-script tree is counted at all. The gate read frontend/src and
# nothing else, so a file here grew to a thousand lines with no gate to say so.
reset
scriptlines "lib/layout.ts" 15
if run; then fail "a build script over the cap passed — the second tree is not being counted"; fi

# 7. Plain ESM, which is half of what the build scripts are written in.
reset
scriptlines "build-apps.mjs" 15
if run; then fail "an .mjs build script over the cap passed — the extension list missed it"; fi

# 8. A test spelled .mjs takes the wider ceiling, as its .ts twin does.
reset
scriptlines "fe-uat.test.mjs" 15
if ! run; then fail "a .mjs test between the two caps was refused the wider ceiling"; fi

# 9. A root that is not there is NAMED. `find` already refuses it, by erroring
# on the missing path and failing the pipeline, so the refusal is not what this
# asks about: an operator reading `find: no such file` has to work out that a
# census just went uncounted. The gate says which root it could not read.
reset
lines "screens/small.tsx" 5
rm -rf "$TMP/scripts"
# Captured rather than piped: the gate exits non-zero here, and under pipefail
# that status would be the pipeline's however the grep went.
said="$(report)"
if ! grep -q "is not a directory, so this census would read short" <<<"$said"; then
  fail "a missing root is refused without being named, leaving the reader to infer that a tree went uncounted"
fi

# 10. The browser-spec tree is counted at all: a spec there grew past four
# thousand lines with no gate to say so.
reset
e2elines "ac.spec.ts" 21
if run; then fail "a browser spec over the test cap passed: the third tree is not counted"; fi

# 11. A helper the specs share is test code too, so it takes the wider ceiling.
reset
e2elines "mockapi/routes.ts" 15
if ! run; then fail "a browser-spec helper between the two caps was refused the wider ceiling"; fi

if [[ "$FAILURES" -ne 0 ]]; then
  echo "" >&2
  echo "check-fe-file-length.test.sh: $FAILURES case(s) failed" >&2
  exit 1
fi

# Counted from the numbered properties below rather than written down, because
# a total somebody keeps in step by hand is a total that stops being true.
echo "PASS — check-fe-file-length.sh holds on all $(grep -c '^# [0-9][0-9]*[a-z]*\.' "$0") properties"
