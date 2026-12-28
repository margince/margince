#!/usr/bin/env bash
# Runs require-check-base.sh and the fetch command its refusal prints, then the
# shipped `make check` recipe, so a guard moved below a writer fails.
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
git -C "$ORIGIN" branch 'release(2026)'

# The fork's feature branch holds commits that the origin lacks.
FORK="$TMP/fork"
git clone --quiet --branch feature "file://$ORIGIN" "$FORK"
commit "$FORK" fork-one
commit "$FORK" fork-two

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
# expect_repair runs every fetch command the last refusal printed, in order.
expect_repair() {
  local fetch
  fetch="$(sed -n 's/^ *\(git fetch .*\)$/\1/p' <<<"$OUT")"
  [[ -n "$fetch" ]] || { fail "$1: the refusal prints no fetch command: $OUT"; return; }
  (cd "$TMP/$1" && bash -ec "$fetch" >/dev/null 2>&1) || fail "$1: the printed commands fail: $fetch"
  expect_pass "$1" "$2"
}

git clone --quiet --branch feature "file://$ORIGIN" "$TMP/full"
expect_pass full origin/main
expect_pass full "$(git -C "$ORIGIN" rev-parse main)"
expect_refusal full upstream/main "there is no upstream/main in this clone" "CHECK_BASE_REF=<remote>/<branch> make check"
expect_refusal full "" "CHECK_BASE_REF is set to nothing"
expect_refusal full --octopus "there is no --octopus in this clone"

git clone --quiet --single-branch --branch feature "file://$ORIGIN" "$TMP/onebranch"
expect_refusal onebranch origin/main "there is no origin/main in this clone"
expect_repair onebranch origin/main
expect_refusal onebranch 'origin/release(2026)' "there is no origin/release(2026) in this clone"
expect_repair onebranch 'origin/release(2026)'

git clone --quiet --depth=1 --no-single-branch --branch feature "file://$ORIGIN" "$TMP/shallow"
git -C "$TMP/shallow" rev-parse --verify -q origin/main >/dev/null || fail "shallow: the fixture holds no origin/main, so it does not test a base that resolves"
expect_refusal shallow origin/main "origin/main and HEAD share no commit in this clone" "git fetch --unshallow origin +refs/heads/main:"
expect_repair shallow origin/main

git clone --quiet --depth=1 --branch feature --origin mine "file://$FORK" "$TMP/tracked"
git -C "$TMP/tracked" remote add origin "file://$ORIGIN"
expect_refusal tracked origin/main "git fetch --unshallow mine" "git fetch origin +refs/heads/main:"
expect_repair tracked origin/main

git clone --quiet --depth=1 --branch feature "file://$FORK" "$TMP/detached"
git -C "$TMP/detached" checkout --quiet --detach
git -C "$TMP/detached" remote add upstream "file://$ORIGIN"
expect_refusal detached upstream/main "git fetch --unshallow origin" "git fetch upstream +refs/heads/main:"
expect_repair detached upstream/main

git clone --quiet --depth=1 --branch feature --origin mine "file://$FORK" "$TMP/noorigin"
git -C "$TMP/noorigin" checkout --quiet --detach
git -C "$TMP/noorigin" remote add up "file://$ORIGIN"
expect_refusal noorigin up/main "git fetch --unshallow <remote>" "git fetch up +refs/heads/main:"
OUT="${OUT//<remote>/mine}"
expect_repair noorigin up/main

# A local branch records no remote, so the guard's guess can name the wrong one.
git clone --quiet --depth=1 --branch feature --origin mine "file://$FORK" "$TMP/untracked"
git -C "$TMP/untracked" remote add origin "file://$ORIGIN"
git -C "$TMP/untracked" checkout --quiet --no-track -b local
expect_refusal untracked origin/main "git fetch --unshallow origin +refs/heads/main:" "run this next: git fetch --unshallow <remote>"
OUT="${OUT/run this next: /$'\n'}"
OUT="${OUT//<remote>/mine}"
expect_repair untracked origin/main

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
