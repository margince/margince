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
cd "$(dirname "$0")/.."

CAP="${GO_FILE_LINE_CAP:-500}"

find backend -name "*.go" \
    ! -name "*_test.go" ! -name "*_gen.go" ! -name "*.gen.go" -exec wc -l {} + \
| awk -v cap="$CAP" '
# early-pipe-ok: this program exits only in END, after it has read all its input
$2 == "total" { next }
$1 + 0 > cap {
  printf "FAIL: %s is %d lines (> %d) — split into one-concept-per-file packages\n", $2, $1, cap
  fail = 1
}
END {
  if (fail) {
    printf "FAIL: go-file-length — the %d-LOC cap\n", cap
    exit 1
  }
  printf "OK: go-file-length — no hand-written Go file exceeds %d LOC\n", cap
}
'
