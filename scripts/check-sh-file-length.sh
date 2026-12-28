#!/usr/bin/env bash
# Shell file-length gate: a tracked script has at most 500 lines, a test 1000.
# A script already over its cap is pinned at its count in the baseline.
set -euo pipefail
cd "$(dirname "$0")/.."

CAP="${SH_FILE_LINE_CAP:-500}"
TEST_CAP="${SH_TEST_FILE_LINE_CAP:-1000}"
ROOT="${SH_FILE_LENGTH_ROOT:-.}"
BASELINE="${SH_FILE_LENGTH_BASELINE:-scripts/sh-file-length-baseline.txt}"

refuse() {
  echo "FAIL: sh-file-length — $*" >&2
  exit 1
}

[[ -f "$BASELINE" ]] || refuse "the baseline $BASELINE is missing"

census=""
for dir in scripts frontend/scripts; do
  [[ -d "$ROOT/$dir" ]] || refuse "$ROOT/$dir is not a directory, so this census would read short"
  listed="$(git -C "$ROOT" -c core.quotepath=off ls-files -- "$dir/*.sh")" ||
    refuse "git cannot list the tracked files of $ROOT/$dir"
  [[ -n "$listed" ]] || refuse "$ROOT/$dir holds no tracked .sh file, so this census would read short"
  while IFS= read -r path; do
    # A tracked file deleted in the working tree has no lines to count.
    [[ -f "$ROOT/$path" ]] || continue
    lines="$(wc -l <"$ROOT/$path")"
    census+="$((lines)) $path"$'\n'
  done <<<"$listed"
done

printf '%s' "$census" | awk -v cap="$CAP" -v testcap="$TEST_CAP" -v baseline="$BASELINE" '
# early-pipe-ok: this program exits only in END, after it has read all its input
function refuse(msg) {
  print "FAIL: " msg
  fail = 1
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
  if (lines <= limit) refuse(path " is " lines " lines, within the " limit " cap — remove its line from " baseline)
  else if (lines > pinned[path]) refuse(path " grew to " lines " lines, past its " pinned[path] " in " baseline " — it may not grow")
  else if (lines < pinned[path]) refuse(path " is down to " lines " lines — write " lines " for it in " baseline " so it cannot grow back")
}
END {
  for (path in pinned)
    if (!(path in seen)) refuse(path " is in " baseline " but is not a tracked script — remove its line")
  if (fail) {
    printf "FAIL: sh-file-length — the %d-LOC cap (%d for a test)\n", cap, testcap
    exit 1
  }
  printf "OK: sh-file-length — %d script(s) within %d LOC (%d for a test), %d of them held by the baseline\n", files, cap, testcap, held
}
' "$BASELINE" -
