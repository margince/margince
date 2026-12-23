#!/usr/bin/env bash
# test-ci-verdict.sh — prove the single required check refuses a skip on the
# merge queue and admits one on a pull request.
#
# This runs beside the verdict for the reason `test-scheduled-report.sh` runs
# beside the reporter: the verdict can only be observed exiting 0, and "the check
# was green" is precisely the signal that was already untrustworthy. The case
# that matters most is the one that must FAIL — a skipped job on `merge_group` —
# because GitHub counts a skipped required check as a passing one, and that is
# the hole this script exists to close. A verdict that admitted a skip there
# would look identical to a working one on every dashboard.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
verdict="$root/scripts/ci-verdict.sh"
failures=0

# case_is <name> <event> <needs-json> <expected-exit> [substring the output must carry]
# PROVEN, UNCHOSEN, DRAFT and DRAFT_NOW, when set, are passed as
# CI_VERDICT_PROVEN, CI_VERDICT_UNCHOSEN, CI_VERDICT_DRAFT and CI_VERDICT_DRAFT_NOW.
case_is() {
	local name="$1" event="$2" needs="$3" want="$4" must_say="${5:-}"
	local out status=0
	out="$(CI_VERDICT_EVENT="$event" CI_VERDICT_NEEDS="$needs" CI_VERDICT_PROVEN="${PROVEN:-}" CI_VERDICT_UNCHOSEN="${UNCHOSEN:-}" \
		CI_VERDICT_DRAFT="${DRAFT:-}" CI_VERDICT_DRAFT_NOW="${DRAFT_NOW:-}" "$verdict" 2>&1)" || status=$?
	if [[ "$status" -ne "$want" ]]; then
		echo "FAIL: $name — expected exit $want, got $status" >&2
		printf '%s\n' "$out" >&2
		failures=$((failures + 1))
		return
	fi
	if [[ -n "$must_say" ]] && ! grep -qF -- "$must_say" <<<"$out"; then
		echo "FAIL: $name — exited $want but never named '$must_say'" >&2
		printf '%s\n' "$out" >&2
		failures=$((failures + 1))
		return
	fi
	echo "ok: $name"
}

# The job whose result each fixture varies — and therefore the one a failing
# verdict has to NAME. Asserting on the name is what proves the verdict points at
# the offender instead of merely exiting non-zero: nine legible checks were
# replaced by one, so "something failed" is not an acceptable answer.
probe_job=integration
readonly probe_job

# case_is treats an empty expectation as "assert nothing", which the cases that
# pass no fifth argument rely on — so an empty probe_job would turn five name
# assertions into silent no-ops and the suite would still report OK. Same rule
# the gates themselves follow: a check that can pass while comparing nothing
# fails instead.
if [[ -z "$probe_job" ]]; then
	echo "FAIL: probe_job is empty, so every name assertion below would assert nothing" >&2
	exit 1
fi

all_green='{"deterministic-gates":{"result":"success"},"integration":{"result":"success"}}'
one_skip='{"deterministic-gates":{"result":"success"},"integration":{"result":"skipped"}}'
one_fail='{"deterministic-gates":{"result":"success"},"integration":{"result":"failure"}}'
one_cancel='{"deterministic-gates":{"result":"success"},"integration":{"result":"cancelled"}}'

case_is "queue, all green" merge_group "$all_green" 0
case_is "pr, all green" pull_request "$all_green" 0

# The whole point. A skip is a verdict about nothing.
case_is "queue rejects a skip" merge_group "$one_skip" 1 "$probe_job"
case_is "pr admits a skip" pull_request "$one_skip" 0

# A skip an earlier run proved on the same tree passes; only for that job, and
# never a failure.
PROVEN="$probe_job" case_is "queue admits a proven skip" merge_group "$one_skip" 0 "$probe_job"
PROVEN="deterministic-gates" case_is "queue rejects a skip proven for another job" merge_group "$one_skip" 1 "$probe_job"
PROVEN="$probe_job" case_is "queue rejects a proven job's failure" merge_group "$one_fail" 1 "$probe_job"
# The lane and its build are two jobs, and one proof covers both.
two_skips='{"deterministic-gates":{"result":"success"},"integration-build":{"result":"skipped"},"integration":{"result":"skipped"}}'
PROVEN="integration-build $probe_job" case_is "queue admits two proven skips" merge_group "$two_skips" 0
PROVEN="$probe_job" case_is "queue rejects the skip the proof leaves out" merge_group "$two_skips" 1 "integration-build"

# The lane runs from one of two call sites; the other's skip passes only when the
# one that ran succeeded.
early_ran='{"deterministic-gates":{"result":"success"},"integration":{"result":"skipped"},"integration-early":{"result":"success"}}'
early_red='{"deterministic-gates":{"result":"success"},"integration":{"result":"skipped"},"integration-early":{"result":"failure"}}'
both_skipped='{"deterministic-gates":{"result":"success"},"integration":{"result":"skipped"},"integration-early":{"result":"skipped"}}'
UNCHOSEN="$probe_job=integration-early" case_is "queue admits the unchosen call site's skip" merge_group "$early_ran" 0 "$probe_job"
UNCHOSEN="$probe_job=integration-early" case_is "queue rejects a skip whose other call site failed" merge_group "$early_red" 1 "$probe_job"
UNCHOSEN="$probe_job=integration-early" case_is "queue rejects both call sites skipped" merge_group "$both_skipped" 1 "integration-early"
UNCHOSEN="$probe_job=integration-early" case_is "pr rejects the chosen call site's failure" pull_request "$early_red" 1 "integration-early"
UNCHOSEN="deterministic-gates=integration-early" case_is "queue rejects an unchosen skip named for another job" merge_group "$early_ran" 1 "$probe_job"
# A proof skips both call sites, so it covers both.
proven_all='{"deterministic-gates":{"result":"success"},"integration-build":{"result":"skipped"},"integration":{"result":"skipped"},"integration-early":{"result":"skipped"}}'
PROVEN="integration-build integration integration-early" UNCHOSEN="integration-early=integration" case_is "queue admits a proof over both call sites" merge_group "$proven_all" 0
PROVEN="integration-build integration" UNCHOSEN="integration-early=integration" case_is "queue rejects a proof that leaves a call site out" merge_group "$proven_all" 1 "integration-early"

case_is "queue rejects a failure" merge_group "$one_fail" 1 "$probe_job"
case_is "pr rejects a failure" pull_request "$one_fail" 1 "$probe_job"

# A cancelled job proved nothing either, on either event.
case_is "queue rejects a cancellation" merge_group "$one_cancel" 1 "$probe_job"
case_is "pr rejects a cancellation" pull_request "$one_cancel" 1 "$probe_job"

# A draft skips every gate. The payload's draft flag is a snapshot, so the skip
# passes only while the pull request is still a draft when the verdict runs.
all_skipped='{"changes":{"result":"skipped"},"deterministic-gates":{"result":"skipped"}}'
DRAFT=true DRAFT_NOW=true case_is "pr admits a draft's skips" pull_request "$all_skipped" 0
DRAFT=true DRAFT_NOW=true case_is "pr rejects a draft's failure" pull_request "$one_fail" 1 "$probe_job"
DRAFT=true DRAFT_NOW=false case_is "pr rejects a draft run once the pr is ready" pull_request "$all_skipped" 1 "ready now"
DRAFT=true case_is "pr rejects a draft run whose state now is unknown" pull_request "$all_skipped" 1 "CI_VERDICT_DRAFT_NOW"
DRAFT=false case_is "pr ready at the event needs no second read" pull_request "$all_skipped" 0
DRAFT=true DRAFT_NOW=false case_is "queue ignores the pull request draft flags" merge_group "$all_green" 0

# A verdict over zero jobs is the failure mode this repo already guards against
# in check-ci-doc-parity.sh: it passes while comparing nothing.
case_is "empty needs fails" merge_group "" 1 "CI_VERDICT_NEEDS"
case_is "empty object fails" merge_group '{}' 1 "zero job results"
case_is "empty event fails" "" "$all_green" 1 "CI_VERDICT_EVENT"

if [[ "$failures" -ne 0 ]]; then
	echo "FAIL: $failures case(s) failed" >&2
	exit 1
fi
echo "OK: ci-verdict holds the line on skips"
