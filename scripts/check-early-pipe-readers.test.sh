#!/usr/bin/env bash
# Plants good and bad scripts and holds check-early-pipe-readers.sh to a verdict
# on each, and to a failing verdict on an empty census.
# No pipefail here, and no pipe below: the planted bad cases are text in this
# file, and a pipefail script holding them would fail the gate it tests.
set -eu

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
gate="$root/scripts/check-early-pipe-readers.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

failures=0

# verdict <want: pass|fail> <name> <script body>
verdict() {
  local want="$1" name="$2" body="$3" got=pass
  printf '#!/usr/bin/env bash\nset -euo pipefail\n%s\n' "$body" >"$work/$name.sh"
  bash "$gate" "$work/$name.sh" >/dev/null 2>&1 || got=fail
  if [[ "$got" != "$want" ]]; then
    echo "FAIL: $name should $want, the gate said $got" >&2
    failures=$((failures + 1))
  fi
}

verdict fail grep-q 'if git ls-tree -r HEAD | grep -qx x; then :; fi'
verdict fail grep-q-split-flags 'if producer | grep -E -q x; then :; fi'
verdict fail grep-m 'v="$(producer | grep -m1 x)"'
verdict fail head 'v="$(producer | head -1)"'
verdict fail head-n 'v="$(producer | head -n 3)"'
verdict fail awk-exit 'v="$(producer | awk "/x/ { print; exit }")"'
verdict fail sed-quit 'v="$(producer | sed -n "/x/q;p")"'
verdict fail continuation 'v="$(producer \
  | head -1)"'
verdict fail trailing-pipe 'v="$(producer |
  head -1)"'

verdict fail awk-exit-on-later-line "v=\"\$(producer | awk '
  /x/ { print; exit }
')\""
verdict fail tar-extract 'git archive HEAD | tar -x -C /tmp/x'
verdict pass awk-exit-in-end-waived "v=\"\$(producer | awk '
  # early-pipe-ok: exit only in END
  END { exit 1 }
')\""

verdict pass here-string 'out="$(producer)"; grep -q x <<<"$out"'
verdict pass reads-to-end 'v="$(producer | sed -n 1p)"; w="$(producer | grep x >/dev/null)"'
verdict pass awk-no-exit 'v="$(producer | awk "NR <= 3 { print }")"'
verdict pass or-operator 'producer || head -1 file'
verdict pass comment-only '# producer | head -1'
verdict pass waived 'v="$(producer | head -1)" # early-pipe-ok: producer prints one line'

printf 'v="$(producer | head -1)"\n' >"$work/lib-early.sh"
verdict fail sourced-library '. "$root/lib-early.sh"'
verdict fail sourced-by-dirname 'source "$(dirname "$0")/lib-early.sh"'
verdict fail sourced-by-bash-source 'source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib-early.sh"'
verdict fail sourced-from-toplevel '. "$(git rev-parse --show-toplevel)/scripts/lib-early.sh"'
verdict fail sourced-after-test '[[ -f x ]] && . lib-early.sh'
verdict fail sourced-by-variable-only '. "$lib"'
verdict fail sourced-missing-file '. "$root/lib-missing.sh"'
verdict pass sourced-data-waived '. "$state" # source-ok: assignments only'
printf 'v="$(producer | sed -n 1p)"\n' >"$work/lib-clean.sh"
verdict pass sourced-clean-library 'source "$(dirname "$0")/lib-clean.sh"'
verdict pass sourced-clean-after-test '[[ -f x ]] && . lib-clean.sh'
verdict fail sourced-second-by-variable '. "$root/lib-clean.sh"; . "$lib"'
cp "$work/lib-clean.sh" "$work/lib clean.sh"
cp "$work/lib-early.sh" "$work/lib early.sh"
verdict pass sourced-quoted-path-with-space 'source "$(dirname "$0")/lib clean.sh"'
verdict pass sourced-escaped-space '. lib\ clean.sh'
verdict pass sourced-single-quoted-space ". 'lib clean.sh'"
cp "$work/lib-clean.sh" "$work/lib's.sh"
verdict pass sourced-apostrophe-in-double-quotes '. "lib'"'"'s.sh"'
cp "$work/lib-clean.sh" "$work/lib\\q.sh"
verdict pass sourced-kept-backslash-in-double-quotes '. "lib\q.sh"'
verdict pass sourced-escaped-backslash-in-double-quotes '. "lib\\q.sh"'
mkdir "$work/\$(dirname \$0)"
cp "$work/lib-early.sh" "$work/\$(dirname \$0)/lib clean.sh"
verdict fail sourced-escaped-dollar-is-a-directory '. "\$(dirname \$0)/lib clean.sh"'
verdict fail sourced-single-quoted-dollar-is-a-directory ". '\$(dirname \$0)/lib clean.sh'"
cp "$work/lib-early.sh" "$work/lib"$'\x01'"clean.sh"
cp "$work/lib-clean.sh" "$work/lib\$clean.sh"
verdict fail sourced-path-holding-the-marker-byte ". \"lib"$'\x01'"clean.sh\""
verdict pass sourced-argument-holding-the-marker-byte ". lib-clean.sh 'x"$'\x01'"y'"
mkdir "$work/a"$'\x01'"b" "$work/a\$b"
cp "$work/lib-early.sh" "$work/a"$'\x01'"b/lib.sh"
cp "$work/lib-clean.sh" "$work/a\$b/lib.sh"
verdict fail "a"$'\x01'"b/sourced-from-a-directory-holding-the-marker-byte" '. "$(dirname "$0")/lib.sh"'
cp "$work/lib-early.sh" "$work/lib [1].sh"
cp "$work/lib-clean.sh" "$work/lib 1.sh"
pushd "$work" >/dev/null
verdict fail sourced-path-holding-a-glob '. "./lib [1].sh"'
popd >/dev/null
verdict fail sourced-quoted-path-with-space-followed '. "$(dirname "$0")/lib early.sh"'
verdict fail sourced-variable-after-named-test '[[ -f lib-clean.sh ]] && . "$lib"'
verdict fail sourced-in-if-test 'if source lib-early.sh; then :; fi'
verdict fail sourced-in-elif-test 'if false; then :; elif . lib-early.sh; then :; fi'
verdict fail sourced-in-while-test 'while source lib-early.sh; do break; done'
verdict fail sourced-in-until-test 'until . lib-early.sh; do :; done'
verdict fail sourced-negated '! source lib-early.sh'
verdict fail sourced-after-then 'if true; then . lib-early.sh; fi'
verdict fail sourced-after-else 'if false; then :; else . lib-early.sh; fi'
verdict fail sourced-in-group '{ . lib-early.sh; }'
verdict fail sourced-in-subshell '( . lib-early.sh )'
verdict fail sourced-after-do 'for x in 1; do source lib-early.sh; done'
verdict fail sourced-after-or 'true || . lib-early.sh'
mkdir "$work/a" "$work/b"
printf 'v="$(producer | sed -n 1p)"\n' >"$work/a/shared.sh"
printf 'v="$(producer | head -1)"\n' >"$work/b/shared.sh"
verdict fail a/sourced-as-written-not-beside '. ../b/shared.sh'
verdict fail sourced-in-case-branch 'case "$mode" in boot) source lib-early.sh ;; esac'
verdict fail sourced-span-ends-at-semicolon '. "$lib"; echo lib-clean.sh'
verdict fail sourced-span-ends-at-and '. "$lib" && echo lib-clean.sh'
verdict pass dot-in-a-string 'echo "(see the notes). Then go on"'
verdict pass dot-in-a-heredoc "$(printf 'cat <<EOF\nIt ends here). A line\nEOF')"
verdict fail sourced-after-a-heredoc "$(printf 'cat <<EOF\ntext\nEOF\n. lib-early.sh')"
verdict fail quote-never-closed 'echo "never closed'
verdict fail sourced-in-substitution 'v="$(. lib-clean.sh; echo x)"'
verdict fail sourced-later-in-substitution 'v="$(true; source lib-clean.sh)"'
verdict fail sourced-on-a-substitution-line "$(printf 'v="$(\n  . lib-clean.sh\n)"')"
verdict pass sourced-in-substitution-waived 'v="$(. "$state")" # source-ok: assignments only'
verdict pass sourced-on-continued-line "$(printf '. \\\n  lib-clean.sh')"
verdict fail sourced-on-continued-line-bad "$(printf 'source \\\n  lib-early.sh')"
verdict pass sourced-two-named '. lib-clean.sh; source "$(dirname "$0")/lib-clean.sh"'
verdict fail sourced-process-substitution 'source <(producer)'
verdict fail sourced-process-substitution-dot '. <(producer)'
verdict fail source-ok-only-in-a-string "printf 'source-ok:'; . lib-early.sh"
verdict fail source-ok-marker-in-a-string "printf ' # source-ok: example'; . lib-early.sh"
verdict pass source-ok-after-a-separator '. "$state";# source-ok: assignments only'

printf '#!/usr/bin/env bash\nproducer | head -1\n' >"$work/no-pipefail.sh"
if bash "$gate" "$work/no-pipefail.sh" >/dev/null 2>&1; then
  echo "FAIL: a census of zero pipefail scripts passed" >&2
  failures=$((failures + 1))
fi

if [[ "$failures" -gt 0 ]]; then
  echo "$failures check-early-pipe-readers case(s) failed" >&2
  exit 1
fi
echo "check-early-pipe-readers.test: all cases held"
