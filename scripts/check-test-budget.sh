#!/usr/bin/env bash
# Unit-test time budget per package, read from the `ok <pkg> <secs>s` lines a
# `go test` run prints. Every package on that run's critical path costs each PR
# its wall time, and nothing else notices a package that grows.
#
# CI-only, by design: the log it reads is CI's own `make check-backend` output.
# A laptop running other sessions reports CPU contention as test time, so a
# local budget would fail for the machine rather than the change.
#
# The ratchet mirrors check-go-file-length.sh: scripts/test-budget-waivers.txt
# gives each pre-existing slow package its own ceiling. Once a waived package
# finishes inside the default budget with the margin below to spare, its entry
# must be REMOVED so the budget re-arms. An entry marked `covered` had its
# ceiling set under coverage, so only a run with a coverage tail calls it stale.
# A ceiling is set from several runs, and so is a stale verdict: one fast run
# cannot speak for a package whose runs spread wider than the margin.
# A waived package missing from the log fails too, because a renamed package
# would otherwise keep a ceiling nobody checks.
#
# Usage: check-test-budget.sh <go-test-log>...
#
# TEST_BUDGET_EARLIER names a folder of earlier runs' logs, read only to judge a
# stale entry. Exit status 3 means a waived package came in fast and the gate
# needs that folder to judge it; scripts/ci-test-budget.sh fetches it.
set -euo pipefail

if [[ "$#" -eq 0 ]]; then
  echo "usage: $0 <go-test-log>..." >&2
  exit 2
fi

BUDGET="${TEST_PACKAGE_BUDGET:-120}"
WAIVERS="${TEST_BUDGET_WAIVERS:-$(dirname "$0")/test-budget-waivers.txt}"
# The margin a measurement must clear the budget by before its waiver is
# called stale, named in the waiver file's own header.
#
# Without it, one fast sample decides. A package whose time straddles the
# budget is told to drop its waiver on a lucky run and told it is too slow on
# the next, and neither state is green. The spread of one package on one
# runner, not the ceilings' 1.2x headroom, sets how big the margin must be.
REMOVAL_MARGIN="${TEST_BUDGET_REMOVAL_MARGIN:-2.5}"
# How many runs, this one included, must each clear the margin: as many as a
# ceiling is set from, named in the waiver file's header.
STALE_RUNS="${TEST_BUDGET_STALE_RUNS:-4}"
EARLIER="${TEST_BUDGET_EARLIER:-}"

earlier_logs=()
if [[ -n "$EARLIER" && -d "$EARLIER" ]]; then
  while IFS= read -r -d '' f; do earlier_logs+=("$f"); done < <(find "$EARLIER" -type f -name '*.log' -print0)
fi

awk -v budget="$BUDGET" -v waivers="$WAIVERS" -v margin="$REMOVAL_MARGIN" \
  -v needruns="$STALE_RUNS" -v earlier="$EARLIER" -v nearlier="${#earlier_logs[@]}" '
function measure(key, secs) {
  runs[key]++
  if (secs > slowest[key]) slowest[key] = secs
}
BEGIN {
  while ((getline line < waivers) > 0) {
    if (line ~ /^[[:space:]]*#/ || line ~ /^[[:space:]]*$/) continue
    split(line, a, " ")
    waived[a[2]] = a[1] + 0
    if (a[3] == "covered") covered[a[2]] = 1
  }
  close(waivers)
  for (i = 1; i <= nearlier; i++) isEarlier[ARGV[ARGC - i]] = 1
}
# An earlier run counts only toward a stale verdict: its time is never held to
# a ceiling, and a package it ran is not one this run must have run.
FILENAME in isEarlier {
  if ($1 == "ok" && $3 ~ /^[0-9.]+s$/) {
    secs = substr($3, 1, length($3) - 1) + 0
    measure("any" SUBSEP $2, secs)
    if ($4 == "coverage:") measure("cov" SUBSEP $2, secs)
  }
  next
}
# `ok  <pkg>  12.345s` with an optional coverage tail. A `(cached)` line carries
# no time: the package ran, but this log did not measure it.
$1 == "ok" && $3 == "(cached)" { cached[$2] = 1 }
# `FAIL  <pkg>  12.345s`: the package ran and failed, so it has no time to judge.
$1 == "FAIL" && NF >= 3 { failed[$2] = 1 }
$1 == "ok" && $3 ~ /^[0-9.]+s$/ {
  secs = substr($3, 1, length($3) - 1) + 0
  if (!($2 in took) || secs > took[$2]) took[$2] = secs
  if ($4 == "coverage:" && (!($2 in tookCovered) || secs > tookCovered[$2])) tookCovered[$2] = secs
}
END {
  for (pkg in took) {
    timed++
    secs = took[pkg]
    if (pkg in waived) {
      if (secs > waived[pkg]) {
        printf "FAIL: %s took %.1fs (its ceiling is %ds) — make it faster, never raise the ceiling\n", pkg, secs, waived[pkg]
        fail = 1
      } else if (!(pkg in covered) || (pkg in tookCovered)) {
        key = ((pkg in covered) ? "cov" : "any") SUBSEP pkg
        stale = (pkg in covered) ? tookCovered[pkg] : secs
        if (slowest[key] > stale) stale = slowest[key]
        if (stale * margin > budget) continue
        measured = runs[key] + 1
        if (measured < needruns) {
          if (earlier == "") {
            printf "NOTE: %s is down to %.1fs; earlier runs decide whether its entry is stale (TEST_BUDGET_EARLIER)\n", pkg, stale
            needEarlier = 1
          } else {
            printf "NOTE: %s is down to %.1fs in %d of the %d runs a stale verdict needs; its entry stays for now\n", pkg, stale, measured, needruns
          }
          continue
        }
        printf "FAIL: %s is down to %.1fs over %d runs (<= %ds with %.1fx to spare) — remove its stale entry from %s so the budget re-arms\n", pkg, stale, measured, budget, margin, waivers
        fail = 1
      }
    } else if (secs > budget) {
      printf "FAIL: %s took %.1fs (> %ds) — find its slow test with `go test -v` and make it faster\n", pkg, secs, budget
      fail = 1
    }
  }
  if (timed == 0) {
    print "FAIL: the log holds no timed `ok <pkg> <secs>s` line — the wrong file, or go test changed its format"
    fail = 1
  }
  for (pkg in waived) if (!(pkg in took) && !(pkg in cached)) {
    if (pkg in failed)
      printf "FAIL: %s failed its tests, so the log has no time to hold to its ceiling — fix that failure; keep its waiver\n", pkg
    else
      printf "FAIL: waiver entry for %s, which the log never ran — remove it from %s\n", pkg, waivers
    fail = 1
  }
  if (fail) {
    printf "FAIL: test-budget — the %ds per-package budget (ratcheted via %s)\n", budget, waivers
    exit 1
  }
  if (needEarlier) exit 3
  n = 0; for (pkg in waived) n++
  printf "OK: test-budget — %d packages, none past %ds (waivers: %d)\n", timed, budget, n
}
' "$@" ${earlier_logs[@]+"${earlier_logs[@]}"}
