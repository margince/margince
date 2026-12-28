#!/usr/bin/env bash
# ci-verdict.sh — one required check stands for the whole lane, and a SKIPPED job
# is not a passing one when the queue is what is asking.
#
# GitHub counts a skipped required check as PASSING. The diff classifier skips
# whole jobs, so a commit matching no scope reported green having run nothing —
# and that is how a broken tree twice got recorded as gated on main. Collapsing
# nine required contexts into one job would inherit that hole unless the
# aggregate refuses a skip, so this refuses it.
#
# WHAT THIS CATCHES: on `merge_group`, where the verdict IS the merge gate, any
# job that did not SUCCEED — skipped, failed, cancelled alike. Nothing merges on
# unproven ground.
#
# WHAT THIS ADMITS, deliberately: a skip on a pull request. There the classifier
# is doing its job, since diff-scoping is honest for author feedback. Refusing
# skips on both events would mean every docs PR booting twelve Postgres shards,
# which is the cost that produced the classifier in the first place.
#
# A draft skips every gate, and that skip is admitted only while the pull request
# is still a draft. The event payload is a snapshot: a push and "ready for
# review" seconds apart can leave a draft-snapshot run as the only run for the
# head commit, so CI_VERDICT_DRAFT_NOW carries the state read when the verdict runs.
#
# One skip passes on `merge_group`: a job named in CI_VERDICT_PROVEN, which an
# earlier run passed on this same tree (scripts/ci-integration-proven.sh).
#
# A lane with two call sites runs from one of them. CI_VERDICT_UNCHOSEN holds
# `skipped=ran` pairs, and the skipped call site passes only when the one that
# ran succeeded.
#
# Reads CI_VERDICT_NEEDS (a `toJSON(needs)` object), CI_VERDICT_EVENT
# (github.event_name), CI_VERDICT_PROVEN (job names, space-separated),
# CI_VERDICT_UNCHOSEN (`skipped=ran` pairs, space-separated),
# CI_VERDICT_DRAFT (the payload's draft flag) and CI_VERDICT_DRAFT_NOW. Env
# rather than argv: the JSON is multi-line, and quoting it through a shell
# argument is how a gate ends up judging an empty string.
set -euo pipefail

needs_json="${CI_VERDICT_NEEDS:-}"
event="${CI_VERDICT_EVENT:-}"
proven="${CI_VERDICT_PROVEN:-}"
unchosen="${CI_VERDICT_UNCHOSEN:-}"
draft="${CI_VERDICT_DRAFT:-}"
draft_now="${CI_VERDICT_DRAFT_NOW:-}"

if [[ -z "$event" ]]; then
	echo "FAIL: CI_VERDICT_EVENT is empty, so the verdict cannot tell whether a skip is admissible. Pass \${{ github.event_name }}." >&2
	exit 1
fi

if [[ -z "$needs_json" ]]; then
	echo "FAIL: CI_VERDICT_NEEDS is empty — there are no job results to judge. Pass \${{ toJSON(needs) }}. A verdict over zero jobs is not a pass." >&2
	exit 1
fi

# Derived from the object rather than a list maintained here, so a job added to
# the aggregate's `needs:` is judged the day it is added.
results="$(printf '%s' "$needs_json" | jq -r 'to_entries[] | "\(.key)\t\(.value.result)"')"
count="$(printf '%s\n' "$results" | grep -c . || true)"

if [[ "$count" -eq 0 ]]; then
	echo "FAIL: parsed zero job results out of CI_VERDICT_NEEDS — the aggregate's needs: list is empty or the payload changed shape, so this gate was about to pass without judging anything." >&2
	exit 1
fi

if [[ "$event" == "pull_request" && "$draft" == "true" && "$draft_now" != "true" ]]; then
	if [[ -z "$draft_now" ]]; then
		echo "FAIL: this run saw a draft, and the pull request's draft state now is unknown, so its skipped gates cannot be told apart from a ready pull request's. Pass CI_VERDICT_DRAFT_NOW." >&2
	else
		echo "FAIL: this run saw a draft and skipped every gate, but the pull request is ready now, so this green would stand for nothing. A re-run reads the same draft snapshot: mark the pull request draft and ready again (gh pr ready --undo, then gh pr ready), or push a commit." >&2
	fi
	exit 1
fi

case "$event" in
merge_group) admissible="success" ;;
*) admissible="success skipped" ;;
esac

failures=0
while IFS=$'\t' read -r job result; do
	[[ -n "$job" ]] || continue
	case " $admissible " in
	*" $result "*) continue ;;
	esac
	if [[ "$result" == "skipped" && " $proven " == *" $job "* ]]; then
		echo "OK: $job was skipped because an earlier run passed it on this tree."
		continue
	fi
	ran="$(printf '%s\n' $unchosen | awk -F= -v j="$job" '$1 == j { print $2 }')"
	if [[ "$result" == "skipped" && -n "$ran" ]]; then
		if [[ "$(printf '%s' "$needs_json" | jq -r --arg r "$ran" '.[$r].result')" == "success" ]]; then
			echo "OK: $job was skipped because its lane ran from $ran."
			continue
		fi
		echo "FAIL: $job was skipped for $ran, which did not succeed." >&2
		failures=$((failures + 1))
		continue
	fi
	if [[ "$result" == "skipped" ]]; then
		echo "FAIL: $job was SKIPPED, and on $event every job must run. A skipped gate is indistinguishable from a passing one — run it, or take it out of the aggregate's needs: list." >&2
	else
		echo "FAIL: $job reported '$result'." >&2
	fi
	failures=$((failures + 1))
done <<<"$results"

if [[ "$failures" -ne 0 ]]; then
	echo "FAIL: $failures of $count job(s) did not pass on $event." >&2
	exit 1
fi

echo "OK: all $count job(s) passed on $event"
