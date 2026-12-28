#!/usr/bin/env bash
# ci-gates-passed-before.sh — may this pull request run start the integration
# shards without waiting for its gates? Yes only when the pull request's last
# run that reached a gate verdict passed every gate.
#
# A push to a green pull request is most often a small fix, so its gates most
# often pass again; starting the shards beside them takes their wait off the
# verdict. A first run, or a run after a red gate, still waits, so a broken
# change does not hold a full lane of runners.
#
# The gate jobs are deterministic-gates and backend-lint. A run counts only
# once each of them that ran ended in success or failure. A run cancelled by
# the next push, and a draft or frontend-only run that skipped them all, say
# nothing and are passed over. At most LOOKBACK earlier runs are read.
#
# Prints `early=true` or `early=false` for $GITHUB_OUTPUT. A failed API read
# prints `early=false` with a warning: the shards then wait, as they always
# did.
#
# Reads REPO, RUN_ID, HEAD_REPO (owner/name of the pull request's head) and
# HEAD_BRANCH.
set -euo pipefail

repo="${REPO:?REPO is empty: pass github.repository}"
run_id="${RUN_ID:?RUN_ID is empty: pass github.run_id}"
head_repo="${HEAD_REPO:?HEAD_REPO is empty: pass github.event.pull_request.head.repo.full_name}"
head_branch="${HEAD_BRANCH:?HEAD_BRANCH is empty: pass github.head_ref}"

LOOKBACK=5

wait_for_gates() {
	echo "$1" >&2
	echo "early=false"
	exit 0
}

read_failed() {
	echo "::warning::$1 The shards wait for the gates." >&2
	echo "early=false"
	exit 0
}

# A branch name is only unique within its repository, so a fork's branch of
# the same name is filtered out by the head repository.
runs="$(gh api "repos/$repo/actions/workflows/ci.yml/runs?event=pull_request&branch=$head_branch&per_page=20" \
	--jq ".workflow_runs[] | select(.id < $run_id) | select(.head_repository.full_name == \"$head_repo\") | .id")" ||
	read_failed "Could not list the earlier runs of $head_repo:$head_branch."

read_runs=0
for run in $(printf '%s\n' "$runs" | sort -rn); do
	((read_runs++ < LOOKBACK)) || break
	# "<gate jobs> <gate jobs that passed> <gate jobs that reached no verdict>"
	verdict="$(gh api --paginate "repos/$repo/actions/runs/$run/jobs?per_page=100" \
		--jq '.jobs[] | select(.name | test("^(deterministic-gates|backend-lint) \\(")) | .conclusion // "pending"' |
		awk '$1 == "skipped" { next } { n++ } $1 == "success" { ok++ } $1 != "success" && $1 != "failure" { open++ }
			END { printf "%d %d %d", n, ok, open }')" ||
		read_failed "Could not read the jobs of run $run."
	read -r jobs passed open <<<"$verdict"
	[[ "$jobs" -gt 0 && "$open" -eq 0 ]] || continue
	if [[ "$passed" -eq "$jobs" ]]; then
		echo "Run $run passed all $jobs gate jobs, so the shards start with the build." >&2
		echo "early=true"
		exit 0
	fi
	wait_for_gates "Run $run failed $((jobs - passed)) of its $jobs gate jobs, so the shards wait for this run's gates."
done

wait_for_gates "No earlier run of $head_repo:$head_branch reached a gate verdict, so the shards wait for the gates."
