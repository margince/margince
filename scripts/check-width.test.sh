#!/usr/bin/env bash
# check-width.sh's own test: the width follows memory, stays within 1..<most>,
# and refuses input it cannot read.
#
# Usage: bash scripts/check-width.test.sh
set -euo pipefail

WIDTH="$(cd "$(dirname "$0")" && pwd)/check-width.sh"
FAILURES=0
fail() { echo "FAIL: $*" >&2; FAILURES=$((FAILURES + 1)); }

expect() {
	local gib="$1" most="$2" want="$3" got
	got="$(MEM_GIB="$gib" bash "$WIDTH" "$most")"
	[[ "$got" == "$want" ]] || fail "$gib GiB, at most $most: want $want, got $got"
}

expect 8 5 1
expect 16 5 1
expect 18 5 1
expect 24 5 2
expect 32 5 3
expect 64 5 5
expect 64 4 4
expect 0 5 1
expect 024 5 2
expect 08 5 1
expect 09 5 1

for bad in "" 0 -1 two; do
	if MEM_GIB=16 bash "$WIDTH" $bad >/dev/null 2>&1; then
		fail "accepted <most> '$bad'"
	fi
done
if MEM_GIB=16GB bash "$WIDTH" 4 >/dev/null 2>&1; then
	fail "accepted memory '16GB'"
fi

machine="$(bash "$WIDTH" 4)"
[[ "$machine" =~ ^[1-4]$ ]] || fail "this machine's width is not 1..4: '$machine'"
# A reader that finds no memory says 0, and every size built on it falls to its floor.
read_gib="$(env -u MEM_GIB bash "$(dirname "$WIDTH")/mem-gib.sh")"
((read_gib >= 1)) || fail "mem-gib.sh read no memory on this machine: '$read_gib'"

((FAILURES == 0)) || { echo "check-width.test.sh: $FAILURES failure(s)" >&2; exit 1; }
echo "OK: check-width — memory sets the width, within 1..<most>"
