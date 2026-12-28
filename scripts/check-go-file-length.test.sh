#!/usr/bin/env bash
# The Go length gate's own test, over a planted repository read through
# GO_FILE_LENGTH_ROOT, with both ceilings lowered.
#
# Usage: bash scripts/check-go-file-length.test.sh
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
GATE="$SCRIPT_DIR/check-go-file-length.sh"
# shellcheck source=scripts/lib-git-fixture.sh
. "$SCRIPT_DIR/lib-git-fixture.sh"
unset CHECK_BASE_REF
FAILURES=0

fail() { echo "FAIL: $*" >&2; FAILURES=$((FAILURES + 1)); }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
REPO="$TMP/repo"

# lines writes a file of exactly n lines under the planted root.
lines() {
  local path="$REPO/backend/$1" count="$2"
  mkdir -p "$(dirname "$path")"
  : >"$path"
  for ((i = 0; i < count; i++)); do echo "// line $i" >>"$path"; done
}

commit() {
  git -C "$REPO" add -A
  git -C "$REPO" -c user.name=t -c user.email=t@example.invalid commit -qm "$1"
}

# reset starts an empty repository; based commits it and names that commit origin/main.
reset() {
  rm -rf "$REPO"
  mkdir -p "$REPO/backend"
  git -C "$REPO" init -q
}
based() {
  commit base
  git -C "$REPO" update-ref refs/remotes/origin/main HEAD
}

said=""
status=0
run() {
  said="$(GO_FILE_LINE_CAP=10 GO_FILE_LINE_WARN=6 GO_FILE_LENGTH_ROOT="${1:-$REPO/backend}" bash "$GATE" 2>&1)"
  status=$?
}
says() { grep -q -- "$1" <<<"$said"; }

# 1. Below the warning: OK and silent.
reset; lines a/small.go 6; based; run
[[ $status -eq 0 ]] || fail "a tree under the warning did not pass: $said"
says '^OK: go-file-length' || fail "the OK line is gone: $said"
if says 'WARN'; then fail "a file at the warning line was warned about: $said"; fi

# 2. In the band and touched since the base: named, and the gate passes.
reset; lines a/band.go 5; based; lines a/band.go 8; commit grow; run
[[ $status -eq 0 ]] || fail "a warning failed the gate: $said"
says 'WARN: .*/a/band.go is 8 lines' || fail "a touched file in the band was not named: $said"
says 'WARN: go-file-length — 1 file' || fail "the summary count is missing: $said"

# 3. An uncommitted edit and an untracked file are part of the change.
reset; lines a/edited.go 5; based; lines a/edited.go 8; lines a/new.go 9; run
says '/a/edited.go is 8' || fail "an uncommitted edit was not named: $said"
says '/a/new.go is 9' || fail "an untracked file was not named: $said"

# 4. In the band and not touched: counted, not named.
reset; lines a/old.go 8; based; lines a/other.go 2; commit other; run
[[ $status -eq 0 ]] || fail "an untouched file in the band failed the gate: $said"
if says '/a/old.go'; then fail "an untouched file was named: $said"; fi
says 'WARN: go-file-length — 1 file' || fail "an untouched file left the count: $said"

# 5. Over the cap still fails, touched or not.
reset; lines a/big.go 11; based; run
[[ $status -ne 0 ]] || fail "a file over the cap passed"
says 'FAIL: .*/a/big.go is 11 lines (> 10)' || fail "the FAIL line for the file is gone: $said"
says '^FAIL: go-file-length — the 10-LOC cap' || fail "the FAIL summary is gone: $said"

# 6. A test file and generated files are exempt from both ceilings.
reset; lines a/x_test.go 20; lines a/x_gen.go 20; lines a/x.gen.go 8; based; run
if [[ $status -ne 0 ]] || says 'WARN'; then fail "an exempt file was judged: $said"; fi

# 7. A missing root is refused by name.
reset; run "$REPO/absent"
[[ $status -ne 0 ]] || fail "a missing root passed"
says 'is not a directory, so this census would read short' || fail "a missing root was not named: $said"

# 8. No origin/main: the count alone.
reset; lines a/band.go 8; commit only; run
[[ $status -eq 0 ]] || fail "a repository with no base failed: $said"
if says '/a/band.go'; then fail "a file was named with no base to compare: $said"; fi
says 'WARN: go-file-length — 1 file' || fail "the count is missing with no base: $said"

# 9. A shallow clone whose base shares no commit with HEAD: the count alone.
reset; lines a/band.go 8; commit one
git -C "$REPO" switch -qc topic
lines a/band.go 9; commit two
git -C "$REPO" switch -q -
lines a/other.go 2; commit three
main="$(git -C "$REPO" branch --show-current)"
rm -rf "$TMP/shallow"
git clone -q --depth 1 --branch topic "file://$REPO" "$TMP/shallow"
git -C "$TMP/shallow" fetch -q --depth 1 origin "+refs/heads/$main:refs/remotes/origin/main"
run "$TMP/shallow/backend"
[[ $status -eq 0 ]] || fail "a shallow clone failed: $said"
if says '/a/band.go'; then fail "a file was named with no merge base: $said"; fi
says 'WARN: go-file-length — 1 file' || fail "the count is missing on a shallow clone: $said"

# 10. A tree outside any repository still gets its verdict and the count.
rm -rf "$TMP/bare"; mkdir -p "$TMP/bare"
for ((i = 0; i < 8; i++)); do echo "// $i"; done >"$TMP/bare/band.go"
run "$TMP/bare"
if [[ $status -ne 0 ]] || says '/band.go'; then fail "a tree outside git was not judged quietly: $said"; fi
if says 'fatal'; then fail "git's complaint leaked from a tree outside git: $said"; fi

# 11. A change list past the size Linux allows one environment string (128 KiB).
reset; lines a/old.go 2; based; lines a/band.go 8
pad="$(printf '%0220d' 0)"
for ((i = 0; i < 700; i++)); do : >"$REPO/backend/a/$pad$i.go"; done
listed="$(git -C "$REPO" ls-files --others | wc -c)"
((listed > 131072)) || fail "the planted list is only $listed bytes, so this case proves nothing"
run
[[ $status -eq 0 ]] || fail "a long change list failed the gate: ${said:0:300}"
says '^OK: go-file-length' || fail "the verdict is missing with a long change list: ${said:0:300}"
says 'WARN: .*/a/band.go is 8 lines' || fail "a file in the band was lost in a long change list: ${said:0:300}"

if [[ "$FAILURES" -ne 0 ]]; then
  echo "check-go-file-length.test.sh: $FAILURES case(s) failed" >&2
  exit 1
fi
echo "PASS — check-go-file-length.sh holds on all $(grep -c '^# [0-9][0-9]*\.' "$0") properties"
