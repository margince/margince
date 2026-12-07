#!/usr/bin/env bash
# Frontend file-length gate with a ratchet, the counterpart to
# scripts/check-go-file-length.sh. The craftsmanship ceilings CLAUDE.md states
# were enforced on the Go half of the product and on nothing else, so a screen
# could grow without limit while a package of the same size failed a push.
#
# The ratchet: scripts/fe-file-length-waivers.txt records each pre-existing
# offender with its frozen line count. A waived file may shrink but never grow
# past its recorded count; once it drops to the cap or below, its entry must be
# REMOVED so the file is back under the hard cap for good.
#
# THE CAPS ARE THE GO ONES — 500 for product code, 1000 for a test or a story.
# JSX is more verbose per unit of logic than Go, which is an argument for a
# higher number and not a good one: the ceiling asks how much a reader must hold
# at once, and that is a property of the reader. A 900-line component is 900
# lines to read whichever language wrote it. The waiver list is what admits the
# tree as it stands, and its length is the measure of the debt rather than an
# argument for a laxer cap.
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
# The tree and the ledger, overridable for the gate's own test. A ratchet that
# has never been shown to refuse a grown file is a ratchet nobody has tested —
# and it cannot be tested against the real tree, where every case it must catch
# would be a real failure. The defaults are the product's.
ROOT="${FE_FILE_LENGTH_ROOT:-frontend/src}"
# The build scripts take the same ceilings as the screens they build. They are
# read by the same colleagues, and a gate reading only the screens let one of
# them reach a thousand lines unremarked.
SCRIPTS_ROOT="${FE_FILE_LENGTH_SCRIPTS_ROOT:-frontend/scripts}"
# The browser specs and the helpers they share are test code, so every file
# there takes the test ceiling.
E2E_ROOT="${FE_FILE_LENGTH_E2E_ROOT:-frontend/e2e}"
WAIVERS="${FE_FILE_LENGTH_WAIVERS:-scripts/fe-file-length-waivers.txt}"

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
| awk -v cap="$CAP" -v testcap="$TEST_CAP" -v waivers="$WAIVERS" -v e2e="$E2E_ROOT/" '
# early-pipe-ok: this program exits only in END, after it has read all its input
BEGIN {
  while ((getline line < waivers) > 0) {
    if (line ~ /^[[:space:]]*#/ || line ~ /^[[:space:]]*$/) continue
    split(line, a, " ")
    waived[a[2]] = a[1] + 0
  }
  close(waivers)
}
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
  lines = $1 + 0
  file = $2
  limit = istest(file) ? testcap : cap
  if (file in waived) {
    seen[file] = 1
    if (lines > waived[file]) {
      printf "FAIL: %s grew to %d lines (waiver froze it at %d) — shrink it, never grow it\n", file, lines, waived[file]
      fail = 1
    } else if (lines <= limit) {
      printf "FAIL: %s is down to %d lines (<= %d) — remove its stale entry from %s so the cap re-arms\n", file, lines, limit, waivers
      fail = 1
    }
  } else if (lines > limit) {
    printf "FAIL: %s is %d lines (> %d) — split it into one concept per file\n", file, lines, limit
    fail = 1
  }
}
END {
  for (f in waived) if (!(f in seen)) {
    printf "FAIL: waiver entry for missing file %s — remove it from %s\n", f, waivers
    fail = 1
  }
  if (fail) {
    printf "FAIL: fe-file-length — the %d-LOC cap (%d for a test or story), ratcheted via %s\n", cap, testcap, waivers
    exit 1
  }
  n = 0; for (f in waived) n++
  printf "OK: fe-file-length — no frontend source file exceeds %d LOC (%d for a test or story) (waivers: %d)\n", cap, testcap, n
}
'
