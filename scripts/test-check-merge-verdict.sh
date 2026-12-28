#!/usr/bin/env bash
# test-check-merge-verdict.sh — prove the merge alarm still tells an ADVERSE
# verdict from an absent one.
#
# It runs beside the judge for the reason `test-ci-verdict.sh` runs beside the
# verdict: this thing is silent when it is working, so "the alarm did not go
# off" is exactly the signal that was already untrustworthy. Silence is now the
# answer to far more inputs than it used to be — every absent verdict — which
# makes the half of this suite that asserts exit 0 the half that matters. An
# alarm rewritten to say less is one keystroke from saying nothing, and only a
# case that FAILS when it goes quiet can tell those apart.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=scripts/lib-git-fixture.sh
source "$root/scripts/lib-git-fixture.sh"
judge="$root/scripts/check-merge-verdict.sh"
failures=0

# case_is <name> <pulls-json> <checks-json> <expected-exit> [substring the output must carry]
case_is() {
	local name="$1" pulls="$2" checks="$3" want="$4" must_say="${5:-}"
	local out status=0
	out="$(MERGE_VERDICT_SHA=abc1234 MERGE_VERDICT_PULLS="$pulls" MERGE_VERDICT_CHECKS="$checks" \
		"$judge" 2>&1)" || status=$?
	if [[ "$status" -ne "$want" ]]; then
		echo "FAIL: $name — expected exit $want, got $status" >&2
		printf '%s\n' "$out" >&2
		failures=$((failures + 1))
		return
	fi
	if [[ -n "$must_say" ]] && ! grep -qF -- "$must_say" <<<"$out"; then
		echo "FAIL: $name — exited $want but never said '$must_say'" >&2
		printf '%s\n' "$out" >&2
		failures=$((failures + 1))
		return
	fi
	echo "ok: $name"
}

merged='2026-08-24T02:48:19Z'
pr="[{\"number\":2516,\"merged_at\":\"$merged\"}]"
check() { printf '{"check_runs":[{"name":"ci","status":"completed","conclusion":"%s","completed_at":"%s"}]}' "$1" "$2"; }

# The shape every well-behaved merge has, and the one every case below is a
# departure from. Without it passing, a suite of failures proves only that the
# script exits non-zero.
case_is "green before the merge" "$pr" "$(check success 2026-08-24T02:29:56Z)" 0 "#2516"

# THE ONE FINDING THAT REMAINS about a check: it reported, and the answer was
# adverse. Merging past `ci` is a standing decision, so the alarm is silent about
# a verdict that is merely absent — but never about one that came back bad.
case_is "the required check reported red" "$pr" "$(check failure 2026-08-24T02:29:56Z)" 1 'reported `failure`'
case_is "the required check timed out" "$pr" "$(check timed_out 2026-08-24T02:29:56Z)" 1 'reported `timed_out`'

# Green, and green only afterwards. The merge was decided on an unfinished run;
# under a bypass that is the expected shape, not a finding.
case_is "green AFTER the merge landed" "$pr" "$(check success 2026-08-24T03:10:00Z)" 0 "merged behind a green"

# THE SILENT ARMS. Each is a way to have NO answer, and each must exit 0 — but
# each is asserted on its message too, so a judge that has stopped reading the
# verdict at all cannot pass this by falling through to a bare exit 0.
case_is "the required check never reported" "$pr" '{"check_runs":[]}' 0 "no \`ci\` verdict to read"
case_is "some other check reported, ci did not" "$pr" \
	'{"check_runs":[{"name":"deterministic-gates","status":"completed","conclusion":"success","completed_at":"2026-08-24T02:16:58Z"}]}' \
	0 "no \`ci\` verdict to read"
# Deleting the branch on merge cancels what was still running on it. That is the
# tidy-up, not the tree.
case_is "the required check was cancelled" "$pr" "$(check cancelled 2026-08-24T02:29:56Z)" 0 'is an absent answer'
case_is "the required check was skipped" "$pr" "$(check skipped 2026-08-24T02:29:56Z)" 0 'is an absent answer'
case_is "ci still running when read" "$pr" \
	'{"check_runs":[{"name":"ci","status":"in_progress","conclusion":null}]}' 0 'is an absent answer'

# A re-run after the merge must not clear the record of the merge it was absent
# for, so the OLDEST run is the one judged.
case_is "a later re-run does not overwrite the verdict at merge time" "$pr" \
	'{"check_runs":[{"name":"ci","status":"completed","conclusion":"failure","completed_at":"2026-08-24T02:29:56Z"},{"name":"ci","status":"completed","conclusion":"success","completed_at":"2026-08-25T09:00:00Z"}]}' \
	1 'reported `failure`'

# THE OTHER SIDE OF THAT RULE, and the case it was missing: BOTH runs before the
# merge. A red lane cleared by a re-run and then merged by a human is the
# ordinary way a flake is repaired, and the required check was green at the
# moment the merge was made — the red is the run the merger looked at and
# correctly disregarded. Judging the oldest accused that merge of landing over a
# verdict that had already been superseded, which is the alarm firing on the
# repair rather than on anything.
case_is "a re-run BEFORE the merge is the verdict the merger saw" "$pr" \
	'{"check_runs":[{"name":"ci","status":"completed","conclusion":"failure","completed_at":"2026-08-24T02:29:56Z"},{"name":"ci","status":"completed","conclusion":"success","completed_at":"2026-08-24T02:40:00Z"}]}' \
	0 "merged behind a green"

# And the pair either side of it, which is the shape that must still accuse: red
# before, green only after. The merge was made over the red one.
case_is "a re-run after the merge cannot clear a red the merger saw" "$pr" \
	'{"check_runs":[{"name":"ci","status":"completed","conclusion":"failure","completed_at":"2026-08-24T02:29:56Z"},{"name":"ci","status":"completed","conclusion":"success","completed_at":"2026-08-24T03:10:00Z"}]}' \
	1 'reported `failure`'

# The other finding, and the loudest: nothing reviewed this at all.
case_is "no pull request at all" '[]' '{"check_runs":[]}' 1 "no pull request naming it"

# A commit with no pull request and a lookup that did not happen are different
# facts, and reporting the second as the first is how an alarm gets switched
# off. Exit 2, not 1: this is the script failing, not a finding.
out=''
status=0
out="$(MERGE_VERDICT_SHA=abc1234 MERGE_VERDICT_PULLS='' "$judge" 2>&1)" || status=$?
if [[ "$status" -ne 2 ]] || ! grep -qF "the lookup did not happen" <<<"$out"; then
	echo "FAIL: an unset lookup is reported as a finding rather than as a broken alarm" >&2
	printf '%s\n' "$out" >&2
	failures=$((failures + 1))
else
	echo "ok: an unset lookup fails the alarm rather than accusing the merge"
fi

status=0
out="$(MERGE_VERDICT_PULLS='[]' "$judge" 2>&1)" || status=$?
if [[ "$status" -ne 2 ]]; then
	echo "FAIL: a missing commit sha is judged rather than refused" >&2
	failures=$((failures + 1))
else
	echo "ok: a missing commit sha is refused"
fi

# --- which pull request carried the commit ----------------------------------------
#
# scripts/merge-pull-request.sh, over a fake `gh` whose answers are files.
fake="$(mktemp -d)"
trap 'rm -rf "$fake"' EXIT
mkdir "$fake/bin"
cat >"$fake/bin/gh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1" == api ]]
case "$2" in
"repos/owner/repo/commits/$COMMIT_SHA/pulls")
	echo link >>"$FAKE/reads"
	[[ "$LINK" != fail ]] || { echo '{"status":"502"}'; echo 'gh: Bad Gateway (HTTP 502)' >&2; exit 1; }
	answer='[]'
	if [[ "$LINK" != never ]] && (( $(grep -c link "$FAKE/reads") >= LINK )); then
		answer='[{"number":31,"merged_at":"2026-08-24T02:48:19Z","head":{"sha":"head31"}},{"number":30,"merged_at":"2026-08-24T02:48:19Z","head":{"sha":"head30"}}]'
	fi
	jq -c "$4" <<<"$answer"
	;;
repos/owner/repo/pulls/40)
	echo claim >>"$FAKE/reads"
	(( $(grep -c claim "$FAKE/reads") > ${CLAIM_FAILS:-0} )) ||
		{ echo '{"status":"502"}'; echo 'gh: Bad Gateway (HTTP 502)' >&2; exit 1; }
	jq -nc --argjson merged "${MERGED:-true}" --arg sha "${MERGED_AS:-$COMMIT_SHA}" \
		'{number: 40, merged: $merged, merged_at: "2026-08-24T02:48:19Z", merge_commit_sha: $sha, head: {sha: "head40"}}'
	;;
repos/owner/repo/pulls/500) echo '{"status":"500"}'; echo 'gh: Server Error (HTTP 500)' >&2; exit 1 ;;
repos/owner/repo/pulls/*) echo '{"status":"404"}'; echo 'gh: Not Found (HTTP 404)' >&2; exit 1 ;;
*) echo "unexpected gh call: $*" >&2; exit 90 ;;
esac
STUB
printf '#!/bin/sh\n' >"$fake/bin/sleep"
chmod +x "$fake/bin/gh" "$fake/bin/sleep"
git init -q "$fake/repo"
commit_with() { git -C "$fake/repo" -c user.name=t -c user.email=t@example.test -c commit.gpgsign=false commit -q --allow-empty --cleanup=verbatim -F -; }

# carried_by <name> <expected-exit> <expected number and head> <commit message> [env...]
carried_by() {
	local name="$1" want_status="$2" want="$3" message="$4" out status=0
	shift 4
	: >"$fake/reads"
	commit_with <<<"$message"
	out="$(cd "$fake/repo" && env PATH="$fake/bin:$PATH" FAKE="$fake" LINK=never GH_TOKEN=stub REPO=owner/repo \
		COMMIT_SHA="$(git rev-parse HEAD)" "$@" "$root/scripts/merge-pull-request.sh" 2>"$fake/err")" || status=$?
	if [[ "$status" -eq 0 ]]; then out="$(jq -r 'map("\(.number) \(.head_sha)") | join(",")' <<<"$out")"; fi
	if [[ "$status" -ne "$want_status" || "$out" != "$want" ]]; then
		echo "FAIL: $name — want exit $want_status '$want', got exit $status '$out'" >&2
		cat "$fake/err" >&2
		failures=$((failures + 1))
		return
	fi
	echo "ok: $name"
}
carried_by "the link names the pull request, the oldest of several" 0 "30 head30" "fix: a thing (#40)" LINK=1
carried_by "a link written between two reads is found" 0 "30 head30" "fix: a thing" LINK=3
carried_by "a squash subject answers for a link GitHub has not written" 0 "40 head40" $'fix: a thing (#40)\n\nbody (#77)'
carried_by "a merge commit's subject answers too" 0 "40 head40" "Merge pull request #40 from owner/branch"
carried_by "a revert is carried by its own number" 0 "40 head40" 'Revert "fix: a thing (#77)" (#40)'
carried_by "a number whose pull request merged as another commit names none" 0 "" "fix: a thing (#40)" MERGED_AS=def5678
carried_by "a number whose pull request is not merged names none" 0 "" "fix: a thing (#40)" MERGED=false
carried_by "a number that is no pull request names none" 0 "" "fix: a thing (#99)"
carried_by "a number inside the subject is no claim" 0 "" "fix: what #40 broke"
carried_by "a number in the body is no claim" 0 "" $'fix: a thing\n\nas in (#40)'
carried_by "a subject is text, never a command" 0 "" 'fix: $(touch '"$fake"'/ran) `touch '"$fake"'/ran` (#x)'
[[ ! -e "$fake/ran" ]] || { echo "FAIL: the commit subject ran as a command" >&2; failures=$((failures + 1)); }
carried_by "a message longer than one environment value is read" 0 "40 head40" \
	"fix: a thing (#40)"$'\n\n'"$(printf 'x%.0s' {1..200000})"
carried_by "a commit the checkout does not hold is no answer" 128 "" "fix: a thing (#40)" COMMIT_SHA=0000000000000000000000000000000000000001
carried_by "a failed link read is no answer" 1 "" "fix: a thing (#40)" LINK=fail
carried_by "a failed pull request read is no answer" 1 "" "fix: a thing (#500)"
carried_by "the link still answers after a failed pull request read" 0 "30 head30" "fix: a thing (#40)" LINK=3 CLAIM_FAILS=5
carried_by "a failed pull request read is tried again" 0 "40 head40" "fix: a thing (#40)" CLAIM_FAILS=1
carried_by "the last answer counts, not an earlier failed read" 0 "" "fix: a thing (#40)" CLAIM_FAILS=1 MERGED=false

if [[ "$failures" -ne 0 ]]; then
	echo "test-check-merge-verdict: $failures case(s) failed" >&2
	exit 1
fi
echo "merge verdict alarm: every case holds"
