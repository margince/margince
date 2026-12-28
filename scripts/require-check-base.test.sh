#!/usr/bin/env bash
# require-check-base.sh's own test: which clones have a base to be judged
# against, and that the command a refusal prints repairs the clone. The last
# cases run the shipped `make check` recipe, so a guard moved below a writer fails.
#
# Usage: bash scripts/require-check-base.test.sh
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$HERE/require-check-base.sh"
# shellcheck source=scripts/lib-git-fixture.sh
source "$HERE/lib-git-fixture.sh"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

FAILURES=0
fail() {
  echo "FAIL: $*" >&2
  FAILURES=$((FAILURES + 1))
}

commit() {
  git -C "$1" -c user.name=Fixture -c user.email=fixture@example.test commit --quiet --allow-empty -m "$2"
}

ORIGIN="$TMP/origin"
git init --quiet "$ORIGIN"
git -C "$ORIGIN" checkout --quiet -b main
commit "$ORIGIN" one
git -C "$ORIGIN" checkout --quiet -b feature
commit "$ORIGIN" feature
git -C "$ORIGIN" checkout --quiet main
commit "$ORIGIN" two

# expect_pass / expect_refusal CLONE BASE [TEXT...] run the guard in one clone.
expect_pass() {
  local out
  out="$(cd "$TMP/$1" && bash "$SCRIPT" "$2" 2>&1)" || fail "$1 with '$2': refused: $out"
  [[ -z "${out:-}" ]] || fail "$1 with '$2': a pass printed: $out"
}
expect_refusal() {
  local clone="$1" base="$2" status=0 text
  shift 2
  OUT="$(cd "$TMP/$clone" && bash "$SCRIPT" "$base" 2>&1)" || status=$?
  [[ "$status" -eq 1 ]] || fail "$clone with '$base': exit $status, want 1: $OUT"
  for text in "$@"; do
    [[ "$OUT" == *"$text"* ]] || fail "$clone with '$base': the message does not say '$text': $OUT"
  done
}
# expect_repair runs the fetch command the last refusal printed.
expect_repair() {
  local fetch
  fetch="$(sed -n 's/^ *\(git fetch .*\)$/\1/p' <<<"$OUT")"
  [[ -n "$fetch" ]] || { fail "$1: the refusal prints no fetch command: $OUT"; return; }
  (cd "$TMP/$1" && bash -c "$fetch" >/dev/null 2>&1) || fail "$1: the printed command fails: $fetch"
  expect_pass "$1" "$2"
}

git clone --quiet --branch feature "file://$ORIGIN" "$TMP/full"
expect_pass full origin/main
expect_pass full "$(git -C "$ORIGIN" rev-parse main)"
expect_refusal full upstream/main "there is no upstream/main in this clone" "CHECK_BASE_REF=<remote>/<branch> make check"
expect_refusal full "" "CHECK_BASE_REF is set to nothing"

git clone --quiet --single-branch --branch feature "file://$ORIGIN" "$TMP/onebranch"
expect_refusal onebranch origin/main "there is no origin/main in this clone"
expect_repair onebranch origin/main

git clone --quiet --depth=1 --no-single-branch --branch feature "file://$ORIGIN" "$TMP/shallow"
git -C "$TMP/shallow" rev-parse --verify -q origin/main >/dev/null || fail "shallow: the fixture holds no origin/main, so it does not test a base that resolves"
expect_refusal shallow origin/main "origin/main and HEAD share no commit in this clone" "--unshallow"
expect_repair shallow origin/main

# The shipped recipe, over a scripts/ folder where every other step leaves a trace.
RECIPE="$TMP/onerecipe"
git clone --quiet --branch feature "file://$ORIGIN" "$RECIPE"
mkdir "$RECIPE/scripts"
cp "$HERE/../Makefile" "$RECIPE/Makefile"
cp "$SCRIPT" "$HERE/composition-profile.mk" "$HERE/check-width.sh" "$RECIPE/scripts/"
for step in gate-slot phase-timer; do
  printf '#!/usr/bin/env bash\necho "%s $*" >>"%s/steps"\nexit 9\n' "$step" "$TMP" >"$RECIPE/scripts/$step.sh"
done
run_check() {
  : >"$TMP/steps"
  env -u MAKEFLAGS -u MFLAGS -u MAKELEVEL -u MAKEOVERRIDES make --no-print-directory -C "$RECIPE" "$@" 2>&1
}

if out="$(run_check check CHECK_BASE_REF=origin/gone)"; then
  fail "make check passed with a base that does not resolve"
fi
[[ "$out" == *"there is no origin/gone in this clone"* ]] || fail "make check does not print the guard's message: $out"
[[ ! -s "$TMP/steps" ]] || fail "make check ran a step before the guard ended it: $(cat "$TMP/steps")"

run_check check CHECK_BASE_REF=origin/main >/dev/null && fail "the traced step did not end the run, so the case above proves nothing"
[[ -s "$TMP/steps" ]] || fail "make check with a base never got past the guard"

if [[ "$FAILURES" -gt 0 ]]; then
  echo "require-check-base.test.sh: $FAILURES failure(s)" >&2
  exit 1
fi
echo "require-check-base.test.sh: all cases passed"
