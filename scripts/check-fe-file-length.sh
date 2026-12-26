#!/usr/bin/env bash
# Frontend file-length gate, the counterpart to
# scripts/check-go-file-length.sh. The craftsmanship ceilings CLAUDE.md states
# were enforced on the Go half of the product and on nothing else, so a screen
# could grow without limit while a package of the same size failed a push.
#
# THE CAPS ARE THE GO ONES — 500 for product code, 1000 for a test or a story.
# JSX is more verbose per unit of logic than Go, which is an argument for a
# higher number and not a good one: the ceiling asks how much a reader must hold
# at once, and that is a property of the reader. A 900-line component is 900
# lines to read whichever language wrote it.
#
# EXEMPT, and why each is not a loophole:
#   *.d.ts, *.gen.ts and src/api/public-events.ts — generated, the same
#     exemption *_gen.go carries. Splitting them would be splitting the
#     generator's output.
#   src/i18n/{en,de,vi}.ts — message catalogs. They are DATA: one entry per key,
#     read by lookup and never top to bottom, and cutting them by size would
#     scatter a translation across files a translator has to find.
set -euo pipefail
cd "$(dirname "$0")/.."

CAP="${FE_FILE_LINE_CAP:-500}"
TEST_CAP="${FE_TEST_FILE_LINE_CAP:-1000}"
# The tree, overridable for the gate's own test: against the real one, every
# case the gate must catch would be a real failure.
ROOT="${FE_FILE_LENGTH_ROOT:-frontend/src}"
# The build scripts take the same ceilings as the screens they build. They are
# read by the same colleagues, and a gate reading only the screens let one of
# them reach a thousand lines unremarked.
SCRIPTS_ROOT="${FE_FILE_LENGTH_SCRIPTS_ROOT:-frontend/scripts}"
# The browser specs and the helpers they share are test code, so every file
# there takes the test ceiling.
E2E_ROOT="${FE_FILE_LENGTH_E2E_ROOT:-frontend/e2e}"

# A missing root is refused rather than walked past. `find` answers nothing for
# a directory that is not there, and nothing is what a clean census looks like:
# a renamed tree would report PASS over the half it could still see.
for root in "$ROOT" "$SCRIPTS_ROOT" "$E2E_ROOT"; do
  if [[ ! -d "$root" ]]; then
    echo "FAIL: fe-file-length — $root is not a directory, so this census would read short" >&2
    exit 1
  fi
done

find "$ROOT" "$SCRIPTS_ROOT" "$E2E_ROOT" \( -name "*.ts" -o -name "*.tsx" -o -name "*.mjs" \) \
    ! -name "*.d.ts" \
    ! -name "*.gen.ts" \
    ! -path "$ROOT/api/public-events.ts" \
    ! -path "$ROOT/i18n/en.ts" \
    ! -path "$ROOT/i18n/de.ts" \
    ! -path "$ROOT/i18n/vi.ts" \
    -exec wc -l {} + \
| awk -v cap="$CAP" -v testcap="$TEST_CAP" -v e2e="$E2E_ROOT/" '
# early-pipe-ok: this program exits only in END, after it has read all its input
# A test, a story or a fixture reads as a spec and carries its own data, so it
# takes the wider ceiling — the same split the Go gate makes.
#
# The tree spells fixtures FOUR ways: `x.fixtures.ts`, a bare `fixtures.ts`, a
# singular `fixture.ts` and a hyphenated `test-fixtures.ts`. A predicate that
# knew only the dotted form would hand the other three the product cap, which
# is a rule nobody wrote applied to files nobody meant.
# The build scripts are written in plain ESM as well as TypeScript, and
# fe-uat.test.mjs is a test by every reading but the extension. A `.sweep.ts`
# is test code too, moved out of its test so it can run in a worker thread.
function istest(f) {
  return index(f, e2e) == 1 ||
         f ~ /\.test\.(tsx?|mjs)$/ ||
         f ~ /\.sweep\.ts$/ ||
         f ~ /\.stories\.(tsx?|mjs)$/ ||
         f ~ /\.testkit\.(tsx?|mjs)$/ ||
         f ~ /(^|[\/.-])fixtures?\.(tsx?|mjs)$/
}
$2 == "total" { next }
{
  limit = istest($2) ? testcap : cap
  if ($1 + 0 > limit) {
    printf "FAIL: %s is %d lines (> %d) — split it into one concept per file\n", $2, $1, limit
    fail = 1
  }
}
END {
  if (fail) {
    printf "FAIL: fe-file-length — the %d-LOC cap (%d for a test or story)\n", cap, testcap
    exit 1
  }
  printf "OK: fe-file-length — no frontend source file exceeds %d LOC (%d for a test or story)\n", cap, testcap
}
'
