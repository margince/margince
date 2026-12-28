#!/usr/bin/env bash
# The shell length gate's own test, over a planted repository read through
# SH_FILE_LENGTH_ROOT, with the ceilings and the floor lowered.
#
# Usage: bash scripts/check-sh-file-length.test.sh
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
GATE="$SCRIPT_DIR/check-sh-file-length.sh"
# shellcheck source=scripts/lib-git-fixture.sh
. "$SCRIPT_DIR/lib-git-fixture.sh"
FAILURES=0

fail() { echo "FAIL: $*" >&2; FAILURES=$((FAILURES + 1)); }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
REPO="$TMP/repo"
BASELINE="$REPO/scripts/sh-file-length-baseline.txt"

# lines writes a tracked file of exactly n lines in the planted repository.
lines() {
  local path="$REPO/$1" count="$2"
  mkdir -p "$(dirname "$path")"
  : >"$path"
  for ((i = 0; i < count; i++)); do echo "# line $i" >>"$path"; done
  git -C "$REPO" add -- "$1"
}

# reset plants two small scripts, the floor of these cases, and an empty baseline.
reset() {
  rm -rf "$REPO"
  mkdir -p "$REPO"
  git -C "$REPO" init -q -b main
  git -C "$REPO" config user.name Fixture
  git -C "$REPO" config user.email fixture@example.test
  lines scripts/small.sh 2
  lines frontend/scripts/small.sh 2
  echo "# comment" >"$BASELINE"
}

# commit_all records the planted tree; branch does so and leaves main for a new branch.
commit_all() {
  git -C "$REPO" add -A
  git -C "$REPO" commit -qm "$1"
}
branch() {
  commit_all base
  git -C "$REPO" switch -qc work
}

said=""
status=0
run() {
  said="$(SH_FILE_LINE_CAP=10 SH_TEST_FILE_LINE_CAP=20 SH_FILE_LENGTH_FLOOR=2 \
    SH_FILE_LENGTH_ROOT="$REPO" CHECK_BASE_REF="${1:-no-such-ref}" bash "$GATE" 2>&1)"
  status=$?
}
passes() {
  run "${2:-}"
  [[ $status -eq 0 ]] || fail "$1: $said"
}
warns() {
  passes "$2" "${3:-}"
  grep -q -- "$1" <<<"$said" || fail "$2: passed without saying '$1': $said"
}
refuses() {
  run "${3:-}"
  if [[ $status -eq 0 ]]; then
    fail "$2: the gate passed"
  elif ! grep -q -- "$1" <<<"$said"; then
    fail "$2: refused without saying '$1': $said"
  fi
}

# 1. The control, with a script at each cap.
reset; lines scripts/at.sh 10; lines scripts/at.test.sh 20
passes "a tree at the caps did not pass"

# 2. A script over the cap fails, wherever it is in the tree.
for path in big.sh scripts/lib/big.sh frontend/scripts/big.sh e2e/llm/big.sh .claude/hooks/big.sh; do
  reset; lines "$path" 11
  refuses "$path is 11 lines" "$path was not judged"
done

# 3. Each test spelling takes the wider cap.
for name in test-a.sh test_a.sh a.test.sh; do
  reset; lines "scripts/$name" 15
  passes "$name took the product cap"
done

# 4. A name that only mentions a test takes the product cap.
for name in check-test-a.sh lib-testdb.sh; do
  reset; lines "scripts/$name" 15
  refuses "$name is 15 lines" "$name was read as a test"
done

# 5. The wider cap is still a cap.
reset; lines scripts/test-huge.sh 21
refuses "test-huge.sh is 21 lines" "a test over the test cap"

# 6. A listed script at its count passes.
reset; lines scripts/old.sh 15; echo "15 scripts/old.sh" >>"$BASELINE"
passes "a script at its baseline count was refused"

# 7. A listed script may not grow.
reset; lines scripts/old.sh 16; echo "15 scripts/old.sh" >>"$BASELINE"
refuses "grew to 16 lines" "a listed script grew"

# 8. With no merge base, a listed script that shrank and is still over the cap warns.
reset; lines scripts/old.sh 14; echo "15 scripts/old.sh" >>"$BASELINE"
warns "WARN: .*scripts/old.sh is 14 lines and .* says 15; write 14" "a listed script that shrank"

# 9. With no merge base, a listed script now within the cap warns.
reset; lines scripts/old.sh 10; echo "15 scripts/old.sh" >>"$BASELINE"
warns "WARN: .*scripts/old.sh is 10 lines and .* says 15; .*remove its line" "a listed script within the cap"

# 10. A listed script that is gone loses its line, tracked or deleted on disk.
reset; echo "15 scripts/gone.sh" >>"$BASELINE"
refuses "scripts/gone.sh is in" "a listed script that never existed"
reset; lines scripts/gone.sh 15; rm "$REPO/scripts/gone.sh"; echo "15 scripts/gone.sh" >>"$BASELINE"
refuses "scripts/gone.sh is in" "a listed script deleted from disk"

# 11. A malformed line and a repeated path are refused.
reset; echo "scripts/small.sh" >>"$BASELINE"
refuses "is not" "a baseline line with no count"
reset; lines scripts/old.sh 15; printf '15 scripts/old.sh\n15 scripts/old.sh\n' >>"$BASELINE"
refuses "twice" "a path listed twice"

# 12. A missing baseline is refused.
reset; rm "$BASELINE"
refuses "is missing" "no baseline file"

# 13. A census under the floor is refused, whatever lies untracked.
reset; git -C "$REPO" rm -q --cached -- scripts/small.sh
refuses "read 1 tracked .sh file(s) .* under the floor of 2" "a census one script short"

# 14. Two branches that each cut the same count merge to a baseline above the tree, seen from main.
reset; lines scripts/old.sh 18; echo "18 scripts/old.sh" >>"$BASELINE"
commit_all base
for cut in 1,2 17,18; do
  git -C "$REPO" switch -qc "cut-$cut" main
  sed "${cut}d" "$REPO/scripts/old.sh" >"$TMP/cut.sh" && cp "$TMP/cut.sh" "$REPO/scripts/old.sh"
  sed 's/^18 /16 /' "$BASELINE" >"$TMP/cut.txt" && cp "$TMP/cut.txt" "$BASELINE"
  commit_all "cut $cut"
done
git -C "$REPO" switch -q main
for cut in 1,2 17,18; do
  git -C "$REPO" merge -q --no-ff -m merge "cut-$cut" >/dev/null || fail "the two cuts did not merge cleanly"
done
warns "old.sh is 14 lines and .* says 16; write 14" "two equal cuts, merged" main

# 15. A root outside git lists nothing, and says so.
reset; rm -rf "$REPO/.git"
refuses "git cannot list" "a tree outside git"

# 16. A branch that cuts a script and leaves its line fails, over the cap and within it.
for count in 14 9; do
  reset; lines scripts/old.sh 15; echo "15 scripts/old.sh" >>"$BASELINE"; branch
  lines scripts/old.sh "$count"
  refuses "FAIL: scripts/old.sh is $count lines and .* says 15" "a branch that cut to $count lines and left the line" main
done

# 17. A branch that lowers both passes with no warning.
reset; lines scripts/old.sh 15; echo "15 scripts/old.sh" >>"$BASELINE"; branch
lines scripts/old.sh 14; echo "14 scripts/old.sh" >"$BASELINE"
passes "a branch that lowered both was refused" main
[[ "$said" != *WARN* ]] || fail "a branch that lowered both was warned: $said"

# 18. A baseline line raised above its script by hand fails.
reset; lines scripts/old.sh 15; echo "15 scripts/old.sh" >>"$BASELINE"; branch
echo "17 scripts/old.sh" >"$BASELINE"
refuses "FAIL: scripts/old.sh is 15 lines and .* says 17; write 15" "a line raised by hand" main

# 19. A gap the merge base already has warns on a branch that changes something else.
reset; lines scripts/old.sh 14; echo "15 scripts/old.sh" >>"$BASELINE"; branch
lines scripts/small.sh 3
warns "WARN: .*old.sh is 14 lines and .* says 15" "a gap from the base" main

# 20. A baseline the merge base does not have passes when it matches the tree, and not above it.
reset; lines scripts/old.sh 15; rm "$BASELINE"; branch
echo "15 scripts/old.sh" >"$BASELINE"
passes "a new baseline that matches was refused" main
echo "16 scripts/old.sh" >"$BASELINE"
refuses "says 16; write 15" "a new baseline above the tree" main

# 21. A name git would quote is judged, and one with a control character is refused by name.
for name in 'a"b.sh' 'a\b.sh' 'a b.sh'; do
  reset; lines "scripts/$name" 11
  run
  [[ $status -ne 0 && "$said" == *"scripts/$name is 11 lines"* ]] || fail "$name was not judged: $said"
done
reset; lines $'scripts/a\tb.sh' 2
refuses "control character" "a tab in a name"

# 22. A script that grew with its baseline line fails.
reset; lines scripts/old.sh 15; echo "15 scripts/old.sh" >>"$BASELINE"; branch
lines scripts/old.sh 16; echo "16 scripts/old.sh" >"$BASELINE"
refuses "scripts/old.sh: this branch raises its line in .* from 15 to 16.*split the script" "both numbers raised" main

# 23. A new script does not join the baseline, not even for a line whose script stays.
reset; lines scripts/old.sh 15; echo "15 scripts/old.sh" >>"$BASELINE"; branch
lines scripts/new.sh 12; echo "12 scripts/new.sh" >>"$BASELINE"
refuses "scripts/new.sh: this branch adds a line for 12 to .*split the script" "a new script with a new line" main
lines scripts/old.sh 9; echo "12 scripts/new.sh" >"$BASELINE"
refuses "scripts/new.sh: this branch adds a line" "a new line paid by a script that stays" main

# 24. A renamed script keeps its number, and one renamed script pays for one line.
reset; lines scripts/old.sh 15; echo "15 scripts/old.sh" >>"$BASELINE"; branch
git -C "$REPO" mv scripts/old.sh scripts/moved.sh; echo "15 scripts/moved.sh" >"$BASELINE"
passes "a renamed script at its number was refused" main
lines scripts/new.sh 12; echo "12 scripts/new.sh" >>"$BASELINE"
refuses "scripts/new.sh: this branch adds a line for 12" "one renamed script, two new lines" main

# 25. A script that was renamed and grew fails.
reset; lines scripts/old.sh 15; echo "15 scripts/old.sh" >>"$BASELINE"; branch
git -C "$REPO" mv scripts/old.sh scripts/moved.sh; lines scripts/moved.sh 16; echo "16 scripts/moved.sh" >"$BASELINE"
refuses "scripts/moved.sh: this branch adds a line for 16" "a renamed script that grew" main

if [[ "$FAILURES" -ne 0 ]]; then
  echo "check-sh-file-length.test.sh: $FAILURES case(s) failed" >&2
  exit 1
fi
echo "PASS — check-sh-file-length.sh holds on all $(grep -c '^# [0-9][0-9]*\.' "$0") properties"
