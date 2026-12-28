#!/usr/bin/env bash
# Shell file-length gate: every tracked .sh file has at most 500 lines, a test 1000.
# A script over its cap is held at its count in the baseline.
#
# A count below the baseline only warns: two branches that lower one count alike
# merge to a baseline above the tree. So a script may grow back up to its count.
set -euo pipefail
cd "$(dirname "$0")/.."

CAP="${SH_FILE_LINE_CAP:-500}"
TEST_CAP="${SH_TEST_FILE_LINE_CAP:-1000}"
ROOT="${SH_FILE_LENGTH_ROOT:-.}"
BASELINE="${SH_FILE_LENGTH_BASELINE:-scripts/sh-file-length-baseline.txt}"
# Near 85% of the tracked scripts, so a listing that stops early fails.
FLOOR="${SH_FILE_LENGTH_FLOOR:-220}"

refuse() {
  echo "FAIL: sh-file-length — $*" >&2
  exit 1
}

[[ -f "$BASELINE" ]] || refuse "the baseline $BASELINE is missing"

listed="$(git -C "$ROOT" -c core.quotepath=off ls-files -- '*.sh')" ||
  refuse "git cannot list the tracked files of $ROOT"
census=""
files=0
while IFS= read -r path; do
  # A tracked file deleted in the working tree has no lines to count.
  [[ -f "$ROOT/$path" ]] || continue
  lines="$(wc -l <"$ROOT/$path")"
  census+="$((lines)) $path"$'\n'
  files=$((files + 1))
done <<<"$listed"
((files >= FLOOR)) ||
  refuse "read $files tracked .sh file(s) in $ROOT, under the floor of $FLOOR, so this census is short; lower FLOOR only when that many scripts are gone"

printf '%s' "$census" | awk -v cap="$CAP" -v testcap="$TEST_CAP" -v baseline="$BASELINE" '
# early-pipe-ok: this program exits only in END, after it has read all its input
function refuse(msg) {
  print "FAIL: " msg
  fail = 1
}
function lower(path, lines, how) {
  print "WARN: sh-file-length — " path " is " lines " lines and " baseline " says " pinned[path] "; " how
}
function istest(path,   name) {
  name = path
  sub(/.*\//, "", name)
  return name ~ /^test[-_].*\.sh$/ || name ~ /\.test\.sh$/
}
FILENAME == baseline {
  if ($0 ~ /^[ \t]*(#|$)/) next
  if (NF != 2 || $1 !~ /^[0-9]+$/) refuse(baseline " line " FNR " is not \"<lines> <path>\": " $0)
  else if ($2 in pinned) refuse(baseline " lists " $2 " twice")
  else pinned[$2] = $1 + 0
  next
}
{
  lines = $1 + 0
  path = substr($0, length($1) + 2)
  limit = istest(path) ? testcap : cap
  files++
  if (!(path in pinned)) {
    if (lines > limit) refuse(path " is " lines " lines (> " limit ") — split it; a new script is not added to the baseline")
    next
  }
  seen[path] = 1
  held++
  if (lines <= limit) lower(path, lines, "within the " limit " cap: remove its line")
  else if (lines > pinned[path]) refuse(path " grew to " lines " lines, past its " pinned[path] " in " baseline " — it may not grow")
  else if (lines < pinned[path]) lower(path, lines, "write " lines " on its line")
}
END {
  for (path in pinned)
    if (!(path in seen)) refuse(path " is in " baseline " but is not a tracked .sh file — remove its line")
  if (fail) {
    printf "FAIL: sh-file-length — the %d-LOC cap (%d for a test)\n", cap, testcap
    exit 1
  }
  printf "OK: sh-file-length — %d script(s) within %d LOC (%d for a test), %d of them held by the baseline\n", files, cap, testcap, held
}
' "$BASELINE" -
