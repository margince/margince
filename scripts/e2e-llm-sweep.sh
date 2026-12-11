#!/usr/bin/env bash
# One lane of an e2e-llm sweep: every case it is given, in batches of one
# `make e2e-llm` each, so one boot, seed and search reindex serve the batch.
#
#   E2E_LLM_CANDIDATE=gemini E2E_LLM_VIA=cli \
#   E2E_LLM_STACK_PRESET=config/presets/openrouter_mistral_eu.yaml \
#   E2E_SWEEP_SINCE=<unix seconds the sweep began> \
#   E2E_SWEEP_WORKTREES="<this worktree> <the other lanes' worktrees>" \
#     scripts/e2e-llm-sweep.sh <slug> <case number>...
#
# A case is done when its verdict was written after E2E_SWEEP_SINCE in any
# worktree the sweep names, so lanes share the work and a restart skips what
# any lane finished. After each batch the lane runs again on what is left.
# A subscription limit makes it wait and go on. A case that stops the harness
# waits until the others have run, since the lane runs a batch in file order
# and stops at the first such case; once only such cases are left, they run
# one per batch, and when every one of them has had a batch that finished
# nothing, the lane stops, so that you read the log.
#
# Run each lane from its own worktree: a worktree owns one dev stack, and two
# lanes building in one would race. Lanes share the Postgres, Redis and object
# store containers, so each adds only its api, its worker and one database.
set -uo pipefail

slug="${1:?usage: e2e-llm-sweep.sh <slug> <case number>...}"
shift
root="$(git rev-parse --show-toplevel)"
since="${E2E_SWEEP_SINCE:?set E2E_SWEEP_SINCE to the unix second the sweep began}"
worktrees="${E2E_SWEEP_WORKTREES:-$root}"
wait_seconds="${E2E_SWEEP_WAIT:-900}"
logs="${E2E_SWEEP_LOGS:-$root/.tmp/sweep}"
mkdir -p "$logs"
cd "$root" || exit 1

folder="$(python3 - "${E2E_LLM_CANDIDATE:-claude}" "${E2E_LLM_VIA:-api}" "${E2E_LLM_MODEL:-}" "${E2E_LLM_FOLDER:-}" <<'PY'
import sys
sys.path.insert(0, "e2e/llm")
import candidates
print(candidates.resolve(*sys.argv[1:]).folder)
PY
)" || exit 1

names=()
for k in "$@"; do
  scenario=(e2e/llm/scenarios/case"$k"-*.yaml)
  [[ -f "${scenario[0]}" ]] || { echo "no scenario is case$k" >&2; exit 1; }
  names+=("$(python3 e2e/llm/check.py --field name "${scenario[0]}")")
done

finished() {
  local tree verdict
  for tree in $worktrees; do
    # E2E_LLM_VERDICTS moves a lane's verdicts out of the records tree, and the
    # sweep must look where the lane wrote.
    verdict="${E2E_LLM_VERDICTS:-$tree/backend/internal/compose/aicert/records/mcp_e2e/$folder}/$1.json"
    # GNU stat reads -f as file-system mode and prints "?", so -c goes first.
    [[ -f "$verdict" && $(stat -c %Y "$verdict" 2>/dev/null || stat -f %m "$verdict") -ge $since ]] && return 0
  done
  return 1
}

# What the sweep measures is worked out once, before the first batch, and every
# batch files it. A batch that worked it out again would compile the compose
# test package once a batch.
# shellcheck source=scripts/lib-e2e-llm-stamp.sh
. "$root/scripts/lib-e2e-llm-stamp.sh"
export E2E_LLM_STAMP_DIR="$logs/$slug.stamp"
rm -rf "$E2E_LLM_STAMP_DIR"
e2e_llm_stamp "$root" "${E2E_LLM_DOOR:-mcp}" "$E2E_LLM_STAMP_DIR" || exit 1

stalled=0
waits=0
max_waits="${E2E_SWEEP_MAX_WAITS:-8}"
batch=0
deferred=()
while :; do
  left=()
  for name in "${names[@]}"; do finished "$name" || left+=("$name"); done
  if [[ ${#left[@]} -eq 0 ]]; then
    echo "LANE DONE $slug"
    exit 0
  fi
  run=()
  for name in "${left[@]}"; do [[ " ${deferred[*]-} " == *" $name "* ]] || run+=("$name"); done
  # Once only stopped cases are left, one runs per batch, in turn: a batch
  # runs in file order and ends at the first stop, so a case that always stops
  # would otherwise keep every case after it from running.
  [[ ${#run[@]} -eq 0 ]] && run=("${left[$((batch % ${#left[@]}))]}")
  batch=$((batch + 1))
  log="$logs/$slug.batch$batch.log"
  echo "BATCH $slug #$batch: ${#run[@]} cases, log $log"
  E2E_LLM_SLUG="$slug" SCENARIO="${run[*]}" make e2e-llm > "$log" 2>&1
  grep -E '^  case[0-9]+_[a-z0-9_]+: (PASS|FAIL)' "$log" | sed "s/^ */$slug /"
  stopped="$(grep -m1 -oE '^HARNESS: case[0-9]+_[a-z0-9_]+' "$log" | cut -d' ' -f2)"
  limited=0
  # Only the harness block names a limit; a case's own answer may say "unavailable".
  harness_block="$(sed -n '/^HARNESS:/,/Nothing was scored/p' "$log")"
  grep -qE 'out of credits|usage limit|rate limit|hit your [0-9a-z-]* ?limit|[Qq]uota reached|RESOURCE_EXHAUSTED|UNAVAILABLE|code 503|answered HTTP 429' \
    <<<"$harness_block" && limited=1
  # The wait budget counts limits in a row: a batch that finished a case before
  # its limit made progress, however many waits came before it.
  grep -qE '^  case[0-9]+_[a-z0-9_]+: (PASS|FAIL)' "$log" && waits=0
  if [[ $limited -eq 1 ]]; then
    waits=$((waits + 1))
    if [[ $waits -gt $max_waits ]]; then
      echo "LANE STOPPED $slug: still limited after $max_waits waits; read $log" >&2
      exit 1
    fi
  fi
  # A limit stops the harness too, and the case it stopped is not at fault.
  if [[ -n "$stopped" && $limited -eq 1 ]]; then
    echo "LIMIT $slug: $stopped hit a limit; waiting ${wait_seconds}s ($waits/$max_waits)"
    sleep "$wait_seconds"
    continue
  fi
  if [[ -n "$stopped" ]]; then
    deferred+=("$stopped")
    echo "DEFERRED $slug $stopped"
  fi
  still=0
  for name in "${left[@]}"; do finished "$name" || still=$((still + 1)); done
  if [[ $still -lt ${#left[@]} ]]; then
    stalled=0
    waits=0
    continue
  fi
  if [[ $limited -eq 1 ]]; then
    echo "LIMIT $slug: waiting ${wait_seconds}s ($waits/$max_waits)"
    sleep "$wait_seconds"
    continue
  fi
  stalled=$((stalled + 1))
  echo "NO PROGRESS $slug ($stalled): $(grep -m1 '^HARNESS' "$log")"
  # Every case left gets its turn before the lane gives up, since only stopped
  # cases rotate one per batch and the one that would finish may be last.
  limit=$((${#left[@]} > 2 ? ${#left[@]} : 2))
  if [[ $stalled -ge $limit ]]; then
    echo "LANE STOPPED $slug: read $log" >&2
    exit 1
  fi
done
