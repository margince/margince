#!/usr/bin/env bash
# Shell file-length gate: every tracked .sh file has at most 500 lines, a test 1000.
# A script over its cap is held at its count in the baseline.
#
# Against the merge base, no count in the baseline rises and no script joins it.
# A renamed script takes its line along, at its old count or less.
#
# A count below the baseline fails when this branch changed either number since
# its merge base, and warns when the base already had it. Two branches that lower
# one count alike merge to such a gap, and that must not turn main red. The script
# may grow back up to its count until a branch closes the gap.
#
# A branch that merged main can meet main's gap in a pull request into develop.
# Writing the number the message gives settles it.
set -euo pipefail
cd "$(dirname "$0")/.."
lib="$PWD/scripts"

CAP="${SH_FILE_LINE_CAP:-500}"
TEST_CAP="${SH_TEST_FILE_LINE_CAP:-1000}"
ROOT="${SH_FILE_LENGTH_ROOT:-.}"
BASELINE="scripts/sh-file-length-baseline.txt"
# Near 85% of the tracked scripts, so a listing that stops early fails.
FLOOR="${SH_FILE_LENGTH_FLOOR:-220}"

refuse() {
  echo "FAIL: sh-file-length — $*" >&2
  exit 1
}

[[ -f "$ROOT/$BASELINE" ]] || refuse "the baseline $BASELINE is missing"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
listed="$work/listed"
git -C "$ROOT" ls-files -z -- '*.sh' >"$listed" ||
  refuse "git cannot list the tracked files of $ROOT"
census=""
files=0
while IFS= read -r -d '' path; do
  # The census has one line for each path.
  [[ "$path" != *[[:cntrl:]]* ]] || refuse "$(printf '%q' "$path") has a control character in its name — rename it"
  # A tracked file deleted in the working tree has no lines to count.
  [[ -f "$ROOT/$path" ]] || continue
  lines="$(wc -l <"$ROOT/$path")"
  census+="$((lines)) $path"$'\n'
  files=$((files + 1))
done <"$listed"
((files >= FLOOR)) ||
  refuse "read $files tracked .sh file(s) in $ROOT, under the floor of $FLOOR, so this census is short; lower FLOOR only when that many scripts are gone"

base_ref="${CHECK_BASE_REF:-$(cd "$ROOT" && "$lib/check-base-ref.sh")}"
base="$(git -C "$ROOT" merge-base "$base_ref" HEAD 2>/dev/null)" || base=""
baseline_then="$work/baseline-then"
held_then=0
if [[ -n "$base" ]] && git -C "$ROOT" show "$base:$BASELINE" >"$baseline_then" 2>/dev/null; then
  held_then=1
else
  : >"$baseline_then"
fi

# branch_caused answers whether the script's length or its baseline line differs from the merge base.
branch_caused() {
  local path="$1" lines="$2" pinned="$3" lines_then pinned_then
  lines_then="$(git -C "$ROOT" show "$base:$path" 2>/dev/null | wc -l)"
  pinned_then="$(awk -v path="$path" '$2 == path { print $1 + 0 }' "$baseline_then")"
  [[ $((lines_then)) -ne "$lines" || "$pinned_then" != "$pinned" ]]
}

fail=0
verdict="$(printf '%s' "$census" | awk -v cap="$CAP" -v testcap="$TEST_CAP" -v baseline="$BASELINE" -v ledger="$ROOT/$BASELINE" \
  -v ledgerthen="$baseline_then" -v heldthen="$held_then" '
# early-pipe-ok: this program exits only in END, after it has read all its input
function refuse(msg) {
  print "FAIL: " msg
  fail = 1
}
function lower(path, lines, how) {
  print "LOWER", lines, pinned[path], path, how
}
function largest(set, count,   path, best) {
  best = ""
  for (path in set)
    if (best == "" || count[path] > count[best] || (count[path] == count[best] && path < best)) best = path
  return best
}
# Largest first on both sides, so the most new lines find a renamed script that covers them.
function judgerises(   path, renamed) {
  for (path in pinned) {
    if (!(path in was)) added[path] = 1
    else if (pinned[path] > was[path]) refuse(path ": this branch raises its line in " baseline " from " was[path] " to " pinned[path] ", and a count there only falls — split the script")
  }
  for (path in was)
    if (!(path in pinned) && !(path in intree)) gone[path] = 1
  while ((path = largest(added, pinned)) != "") {
    renamed = largest(gone, was)
    if (renamed != "" && pinned[path] <= was[renamed]) delete gone[renamed]
    else refuse(path ": this branch adds a line for " pinned[path] " to " baseline ", which takes a new line only for a renamed script, at its old count or less — split the script")
    delete added[path]
  }
}
function istest(path,   name) {
  name = path
  sub(/.*\//, "", name)
  return name ~ /^test[-_].*\.sh$/ || name ~ /\.test\.sh$/
}
FILENAME == ledgerthen {
  if ($0 !~ /^[ \t]*(#|$)/) was[$2] = $1 + 0
  next
}
FILENAME == ledger {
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
  intree[path] = 1
  if (!(path in pinned)) {
    if (lines > limit) refuse(path " is " lines " lines (> " limit ") — split it; a new script is not added to the baseline")
    next
  }
  seen[path] = 1
  held++
  if (lines <= limit) lower(path, lines, "remove its line, the script is within the " limit " cap")
  else if (lines > pinned[path]) refuse(path " grew to " lines " lines, past its " pinned[path] " in " baseline " — it may not grow")
  else if (lines < pinned[path]) lower(path, lines, "write " lines " on its line")
}
END {
  for (path in pinned)
    if (!(path in seen)) refuse(path " is in " baseline " but is not a tracked .sh file — remove its line")
  if (heldthen) judgerises()
  if (fail) exit 1
  printf "OK: sh-file-length — %d script(s) within %d LOC (%d for a test), %d of them held by the baseline\n", files, cap, testcap, held
}
' "$baseline_then" "$ROOT/$BASELINE" -)" || fail=1

passed=""
while IFS= read -r line; do
  case "$line" in
  "LOWER "*)
    read -r _ lines pinned path how <<<"$line"
    gap="$path is $lines lines and $BASELINE says $pinned; $how"
    if [[ -n "$base" ]] && branch_caused "$path" "$lines" "$pinned"; then
      echo "FAIL: $gap"
      fail=1
    else
      echo "WARN: sh-file-length — $gap"
    fi
    ;;
  "OK: "*) passed="$line" ;;
  ?*) echo "$line" ;;
  esac
done <<<"$verdict"
if ((fail)); then
  echo "FAIL: sh-file-length — the $CAP-LOC cap ($TEST_CAP for a test)"
  exit 1
fi
echo "$passed"
