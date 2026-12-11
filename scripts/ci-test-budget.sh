#!/usr/bin/env bash
# ci-test-budget.sh — the `ci` job's run of scripts/check-test-budget.sh over
# every deterministic-gates leg's log, each in its own check-backend-log-<leg>
# folder under LOGS_DIR.
#
# The gate judges a ceiling from this run alone. When it exits 3, a waived
# package came in fast and earlier runs decide whether its entry is stale.
# Only then does this fetch the newest logs that other runs uploaded under the
# same artifact names, and run the gate again over both. A run from a fork
# could upload any times, so only runs of this repository's own branches count.
#
# A failed fetch leaves fewer earlier runs, which keeps the entry: a stale
# verdict waits for a later run, and the ceiling still holds on this one.
#
# Reads REPO and RUN_ID; EARLIER_PER_LEG bounds the logs fetched per leg.
set -euo pipefail

logs_dir="${1:?usage: $0 <logs-dir>}"
here="$(cd "$(dirname "$0")" && pwd)"
logs=("$logs_dir"/*/check-backend.log)

status=0
"$here/check-test-budget.sh" "${logs[@]}" || status=$?
[[ "$status" -eq 3 ]] || exit "$status"

repo="${REPO:?REPO is empty: pass github.repository}"
run_id="${RUN_ID:?RUN_ID is empty: pass github.run_id}"
per_leg="${EARLIER_PER_LEG:-15}"
earlier="$(mktemp -d)"
trap 'rm -rf "$earlier"' EXIT

for leg_dir in "$logs_dir"/*/; do
  name="$(basename "$leg_dir")"
  runs="$(gh api "repos/$repo/actions/artifacts?name=$name&per_page=$per_leg" \
    --jq ".artifacts[] | select(.expired | not) | .workflow_run
      | select(.id != $run_id and .head_repository_id == .repository_id) | .id")" || {
    echo "::warning::Could not list the earlier $name artifacts; a stale verdict waits for a later run." >&2
    continue
  }
  for run in $runs; do
    if ! gh run download "$run" --repo "$repo" --name "$name" --dir "$earlier/$run-$name"; then
      echo "::warning::Could not download $name of run $run; it does not count toward a stale verdict." >&2
      rm -rf "${earlier:?}/$run-$name"
    fi
  done
done

TEST_BUDGET_EARLIER="$earlier" "$here/check-test-budget.sh" "${logs[@]}"
