#!/usr/bin/env bash
# Go file-length gate. A hand-written Go
# file above the cap is a god-file split candidate; generated (*_gen.go /
# *.gen.go) and test (*_test.go) files are exempt. The search root is backend/,
# so only product Go is in scope.
#
# THE COUNT IS `wc -l`. The craftsmanship gate's large-file check holds this same
# cap over these same files, and its own line counter is written to answer the
# number this awk reads. Two gates over one cap that cannot share a
# helper across bash and Go, so each names the other: a file at exactly the cap
# must pass BOTH, which holds only while both count alike.
set -euo pipefail
lib="$(cd "$(dirname "$0")" && pwd)"
cd "$lib/.."

CAP="${GO_FILE_LINE_CAP:-500}"
WARN="${GO_FILE_LINE_WARN:-450}"
ROOT="${GO_FILE_LENGTH_ROOT:-backend}"
ROOT="${ROOT%/}"

if [[ ! -d "$ROOT" ]]; then
  echo "FAIL: go-file-length — $ROOT is not a directory, so this census would read short" >&2
  exit 1
fi

# Paths under ROOT that differ from the merge base. No base means no names, never a failure.
touched_files() (
  cd "$ROOT"
  git rev-parse --is-inside-work-tree >/dev/null 2>&1 || exit 0
  base_ref="${CHECK_BASE_REF:-$("$lib/check-base-ref.sh")}"
  base="$(git merge-base "$base_ref" HEAD 2>/dev/null)" || exit 0
  git -c core.quotepath=off diff --name-only --relative "$base" -- '*.go' &&
    git -c core.quotepath=off ls-files --others --exclude-standard -- '*.go'
)

# A file, because Linux caps one argument or environment string at 128 KiB.
touched="$(mktemp)"
trap 'rm -f "$touched"' EXIT
touched_files >"$touched" || echo "WARN: go-file-length — the changed files could not all be listed" >&2

find "$ROOT" -name "*.go" \
    ! -name "*_test.go" ! -name "*_gen.go" ! -name "*.gen.go" -exec wc -l {} + \
| awk -v cap="$CAP" -v warn="$WARN" -v root="$ROOT" '
# early-pipe-ok: this program exits only in END, after it has read all its input
# Not FNR == NR: an empty list would make the counts read as names.
FILENAME == ARGV[1] { touched[root "/" $0] = 1; next }
$2 == "total" { next }
$1 + 0 > cap {
  printf "FAIL: %s is %d lines (> %d) — split into one-concept-per-file packages\n", $2, $1, cap
  fail = 1
  next
}
$1 + 0 > warn {
  near++
  if ($2 in touched) printf "WARN: %s is %d lines (> %d, cap %d) — split it before it reaches the cap\n", $2, $1, warn, cap
}
END {
  if (near) printf "WARN: go-file-length — %d file(s) in the tree are over %d lines and within the %d cap\n", near, warn, cap
  if (fail) {
    printf "FAIL: go-file-length — the %d-LOC cap\n", cap
    exit 1
  }
  printf "OK: go-file-length — no hand-written Go file exceeds %d LOC\n", cap
}
' "$touched" -
