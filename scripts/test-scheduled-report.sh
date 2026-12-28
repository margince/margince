#!/usr/bin/env bash
# test-scheduled-report.sh — prove scheduled-report.sh files ONE issue per
# failing check, however long the tracker has grown.
#
# It runs beside the reporter in the scheduled lane for the same reason
# `test-reap-build-caches.sh` runs beside the reaper: the reporter can only be
# observed succeeding, and "it filed something" is not evidence it filed the
# right thing. A dedupe that reads a first page of open issues reports success
# on the day it starts duplicating — the tracker outgrows the page, the
# long-lived issue falls off the end of it, and a second one is filed under a
# title that already had one.
#
# `gh` is stubbed on PATH, so no case reaches the network or the tracker.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
stub_dir="$(mktemp -d)"
trap 'rm -rf "$stub_dir"' EXIT
failures=0

# The stub answers the open-issue read from OPEN_TITLES — one `number<TAB>title`
# per line, with a third field when someone else opened it — as the paginated API
# answers it: a stream of JSON arrays, newest first, one per page. Everything the reporter then does to the tracker is
# recorded rather than performed, so a case asserts on the action taken.
cat >"$stub_dir/gh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
case "$1 ${2:-}" in
"api --paginate")
	if [[ "$3 ${4:-}" == "--slurp repos/owner/repo/commits/head"*"/check-runs?per_page=100&filter=all" ]]; then
		# RED_JOBS names a pull request's failed checks, `;` between them. Each page
		# holds one, so a read of the first page alone misses the rest.
		pr="${4#*/commits/head}"
		pr="${pr%%/*}"
		[[ " ${READ_FAILS:-} " != *" checks-$pr "* ]] || exit 1
		jq -nc --arg red "${RED_JOBS-integration / integration shard (2/8)}" --arg as "${CONCLUDED:-failure}" '
			def check(name; conclusion; suite): {name: name, conclusion: conclusion, app: {slug: "github-actions"}, check_suite: {id: suite}};
			[{check_runs: [check("ci"; "failure"; 1), check("license gate"; "success"; 1), check("cla"; "failure"; 2)]}]
			+ [$red | split(";")[] | select(. != "") | {check_runs: [check(.; $as; 1)]}]'
		exit
	fi
	# Paginate at 100 so a case can put its match beyond the first page, which
	# is the whole failure being tested.
	#
	# Counted with `n` rather than NR, and blank records skipped, because a
	# here-string always delivers ONE line: an empty tracker arrives as a single
	# blank record with NR == 1, and keyed on NR this emitted
	# `[{"number":,"title":""}]`. jq refused it and nothing said so — errexit is
	# suppressed inside a function called as `report ... || unreported=1`, so the
	# reporter read the empty output of a FAILED read as "no issue open" and filed
	# regardless. Every case here passing `""` was asserting over a parse error
	# rather than over an empty tracker.
	awk -F'\t' '
		$0 == "" { next }
		{ items[++n] = "{\"number\":" $1 ",\"title\":\"" $2 "\",\"user\":{\"login\":\"" ($3 == "" ? "github-actions[bot]" : $3) "\"}}" }
		END {
			if (n == 0) { print "[]"; exit }
			for (i = 1; i <= n; i++) {
				page = page (page == "" ? "" : ",") items[i]
				if (i % 100 == 0) { print "[" page "]"; page = "" }
			}
			if (page != "") print "[" page "]"
		}' <<<"$OPEN_TITLES"
	;;
"api repos/owner/repo/pulls/"*)
	# Pull request N merged as commit `mergeN`; one named in NOT_MERGED did not.
	pr="${2##*/}"
	[[ " ${READ_FAILS:-} " != *" pull-$pr "* ]] || exit 1
	merged=true
	[[ " ${NOT_MERGED:-} " != *" $pr "* ]] || merged=false
	jq -nr --argjson merged "$merged" --arg sha "merge$pr" "{merged: \$merged, merge_commit_sha: \$sha, head: {sha: \"head$pr\"}} | $4"
	;;
"api repos/owner/repo/compare/"*)
	range="${2##*/}"
	range="${range%%\?*}"
	[[ "${range#*...}" == "$GITHUB_SHA" ]] || { echo "compared with ${range#*...}" >&2; exit 1; }
	pr="${range%%...*}"
	pr="${pr#merge}"
	[[ " ${READ_FAILS:-} " != *" compare-$pr "* ]] || exit 1
	status=ahead
	[[ " ${NEWER:-} " != *" $pr "* ]] || status=behind
	[[ " ${TIP:-} " != *" $pr "* ]] || status=identical
	jq -nr --arg status "$status" "{status: \$status} | $4"
	;;
"issue comment") echo "comment $3" >>"$ACTION_LOG" ;;
"issue close")
	[[ "$3" == "${CLOSE_FAILS:-}" ]] && exit 1
	echo "close $3" >>"$ACTION_LOG"
	;;
"issue create")
	for i in $(seq 1 $#); do
		if [ "${!i}" = "--title" ]; then j=$((i + 1)); echo "create ${!j}" >>"$ACTION_LOG"; fi
		# The body is recorded, not just the title: an arm that files the right
		# issue with the wrong contents is indistinguishable from a working one
		# unless something reads what it wrote.
		if [ "${!i}" = "--body" ] && [ -n "${BODY_LOG:-}" ]; then j=$((i + 1)); printf '%s' "${!j}" >>"$BODY_LOG"; fi
		# And the labels, for the same reason: the static census over the reporter
		# proves the SOURCE names its axes, and cannot prove report() hands them
		# to `gh`. A build that dropped label_args would satisfy the census.
		if [ "${!i}" = "--label" ] && [ -n "${LABEL_LOG:-}" ]; then j=$((i + 1)); echo "${!j}" >>"$LABEL_LOG"; fi
	done
	;;
*) echo "unexpected gh call: $*" >&2; exit 1 ;;
esac
STUB
chmod +x "$stub_dir/gh"
export PATH="$stub_dir:$PATH"
# Every case runs as the default branch unless it says otherwise.
export GITHUB_REF=refs/heads/main DEFAULT_BRANCH=main GITHUB_SHA=tested

readonly GATE_TITLE="SonarCloud quality gate is not green on main"

# expect_actions <name> <expected-actions> <open-issues-tsv> <env assignment>...
#
# The general driver: run the reporter under a given set of lane results and
# assert on the comma-joined list of things it did to the tracker. Every case
# below is one of these, because "it filed something" is not evidence it filed
# the right thing — and now that a green check CLOSES an issue, "it did nothing"
# is a distinct and testable answer that used to be indistinguishable from a
# run that never reached the arm.
expect_actions() {
	local name="$1" want="$2" open="$3"
	shift 3
	local out status got
	export ACTION_LOG="$stub_dir/actions"
	: >"$ACTION_LOG"
	set +e
	out="$(env OPEN_TITLES="$open" GH_TOKEN=stub REPO=owner/repo \
		RUN_URL=https://example.test/run/1 "$@" \
		"$root/scripts/scheduled-report.sh" 2>&1)"
	status=$?
	set -e
	got="$(paste -sd, - <"$ACTION_LOG")"

	if [[ "$status" -ne 0 ]] || [[ "$got" != "$want" ]]; then
		echo "FAIL: $name"
		echo "  exit    want 0 got $status"
		echo "  actions want '$want' got '$got'"
		printf '  output: %s\n' "$out" | sed -n 1,5p
		failures=$((failures + 1))
		return
	fi
	echo "ok: $name"
}

# expect <name> <expected-actions> <open-issues-tsv>
#
# Only the quality gate is reported failing, so the expected action is exactly
# one line naming what the reporter did about GATE_TITLE.
expect() {
	expect_actions "$1" "$2" "$3" GATE_RESULT=failure GATE_STATUS=ERROR
}

# expect_llm <name> <LLM_OUTCOME> <expected-title>
#
# The model lane splits one job result into two findings, and the split is the
# part worth testing: a lane that could not run must NEVER file "a use case is
# failing when driven by a real model". That issue sends somebody reading
# transcripts for a defect that does not exist, which is the exact failure this
# lane keeps re-learning — its first local run had a dead passport presenting
# itself as six scenarios of bad answers.
expect_llm() {
	local name="$1" outcome="$2" want_title="$3" out status got
	export ACTION_LOG="$stub_dir/actions"
	: >"$ACTION_LOG"
	set +e
	out="$(OPEN_TITLES="" GH_TOKEN=stub REPO=owner/repo RUN_URL=https://example.test/run/1 \
		LLM_RESULT=failure LLM_OUTCOME="$outcome" \
		"$root/scripts/scheduled-report.sh" 2>&1)"
	status=$?
	set -e
	got="$(paste -sd, - <"$ACTION_LOG")"

	if [[ "$status" -ne 0 ]] || [[ "$got" != "create $want_title" ]]; then
		echo "FAIL: $name"
		echo "  exit    want 0 got $status"
		echo "  actions want 'create $want_title' got '$got'"
		printf '  output: %s\n' "$out" | sed -n 1,5p
		failures=$((failures + 1))
		return
	fi
	echo "ok: $name"
}

LLM_LANE_TITLE="the model-driven use cases could not run"
LLM_CASE_TITLE="a use case is failing when driven by a real model"

expect_llm "a model lane that never drove a scenario is not reported as a bad answer" \
	"lane-failed" "$LLM_LANE_TITLE"
expect_llm "a scenario that drove and failed is reported as the use case failing" \
	"scenario-failed" "$LLM_CASE_TITLE"
expect_llm "a shard that ran out of time is reported as cut off, not as a bad answer" \
	"cut-off" "the model-driven use cases were cut off"
expect_actions "a model lane the runner cancelled is reported as cut off" \
	"create the model-driven use cases were cut off" "" LLM_RESULT=cancelled
expect_actions "a finished run retracts an open cut-off issue" \
	"close 10" "$(printf '10\t%s\n' "the model-driven use cases were cut off")" LLM_RESULT=success

# The body told a reader that case 6 was a known standing failure and to file a
# case 6 red away as the existing finding. #6298 fixed case 6 — it passes 3 of 3
# on the lane's default model — so that sentence pointed the one reader who was
# looking straight past a regression. Asserted in BOTH directions: the new claim
# is present, and the retired one is gone rather than reworded around.
expect_llm_body() {
	local name="$1" body
	export ACTION_LOG="$stub_dir/actions"
	export BODY_LOG="$stub_dir/body"
	: >"$ACTION_LOG"
	: >"$BODY_LOG"
	OPEN_TITLES="" GH_TOKEN=stub REPO=owner/repo RUN_URL=https://example.test/run/1 \
		LLM_RESULT=failure LLM_OUTCOME=scenario-failed \
		"$root/scripts/scheduled-report.sh" >/dev/null 2>&1
	body="$(cat "$BODY_LOG" 2>/dev/null || true)"

	if grep -qiF -- "known standing failure" <<<"$body"; then
		echo "FAIL: $name — the body still calls a failure standing, and case 6 is fixed"
		failures=$((failures + 1))
		return
	fi
	if ! grep -qF -- "REGRESSION" <<<"$body"; then
		echo "FAIL: $name — the body no longer tells a reader a case 6 red is a regression"
		failures=$((failures + 1))
		return
	fi
	echo "ok: $name"
}

expect_llm_body "a failing use case is reported as a regression, not a known finding"

# A tracker of `n` open issues, none of them the reported one, newest first.
noise() {
	local n="$1" i
	for ((i = n; i >= 1; i--)); do printf '%s\t%s\n' "$i" "an unrelated finding $i"; done
}

expect "an empty tracker gets the issue" \
	"create $GATE_TITLE" ""

expect "an open issue under the same title is commented, not re-filed" \
	"comment 40" \
	"$(printf '99\ta later finding\n40\t%s\n' "$GATE_TITLE")"

# The defect: 150 open issues, the match at the far end. A read capped at the
# first 100 files a duplicate here and calls it a clean run.
expect "an open issue past the first page is still found" \
	"comment 7" \
	"$(noise 150 | sed "s/^7\t.*/7\t$GATE_TITLE/")"

# Two issues already carry the title — the state the capped read produced. The
# repeat belongs on the one holding the triage, which is the older number.
expect "an outsider's issue under the same title does not take the alarm over" \
	"create $GATE_TITLE" \
	"$(printf '12\t%s\tsomeone\n' "$GATE_TITLE")"
expect_actions "a green check leaves an outsider's issue alone" \
	"close 40" "$(printf '12\t%s\tsomeone\n40\t%s\n' "$GATE_TITLE" "$GATE_TITLE")" GATE_RESULT=success

expect "duplicates already filed: the oldest keeps the discussion" \
	"comment 12" \
	"$(printf '300\t%s\n12\t%s\n' "$GATE_TITLE" "$GATE_TITLE")"

# Exact titles only: a near miss is a different finding, and folding it into
# this one would hide it behind an issue nobody opened for it.
expect "a similar title is a different finding" \
	"create $GATE_TITLE" \
	"$(printf '55\tSonarCloud quality gate is not green on staging\n')"

# --- retraction: what a check that came back GREEN does -------------------------
#
# The other half of the reporter, and the half that did not exist. A finding was
# filed when a lane went red and never withdrawn when it went green, so the
# tracker reported a red main over a green tree for as long as it took somebody
# to close the issue by hand. margince/margince#5118 is the worked example:
# filed 05:35Z, fixed on main at 06:49Z, still open hours after.
#
# The cases below are written around the ONE direction this must not fail in.
# Filing a finding wrongly is loud — somebody reads the issue and says so.
# Retracting one wrongly is silent: the issue closes, the red stays, and nothing
# ever asks again. So a result that is not a pass must reach neither half.

expect_actions "a green check closes the issue it filed" \
	"close 40" \
	"$(printf '99\ta later finding\n40\t%s\n' "$GATE_TITLE")" \
	GATE_RESULT=success

# Nothing to retract is not a failure, and not a reason to say anything.
expect_actions "a green check with no open issue does nothing" \
	"" "" GATE_RESULT=success

# THE ONE THAT MATTERS. A skipped job is the ABSENCE of a verdict, not a passing
# one: the weekly perf lanes are skipped on the daily cron, and the daily lane's
# arms are unset entirely when main-health runs the same reporter. Reading any
# of those as green would close a finding that nothing re-examined.
expect_actions "a skipped check neither files nor closes" \
	"" "$(printf '40\t%s\n' "$GATE_TITLE")" \
	GATE_RESULT=skipped

expect_actions "a cancelled check neither files nor closes" \
	"" "$(printf '40\t%s\n' "$GATE_TITLE")" \
	GATE_RESULT=cancelled

# An unset result is how EVERY arm of the other workflow arrives. main-health and
# scheduled.yml run one reporter and each passes only its own lanes, so on any
# given run most arms see nothing at all.
expect_actions "an unset check neither files nor closes" \
	"" "$(printf '40\t%s\n' "$GATE_TITLE")" \
	GATE_STATUS=ERROR

# The same rule the filing side follows: the oldest open match is the one
# carrying the discussion, so it is the one that gets closed.
expect_actions "duplicates already filed: the oldest is the one closed" \
	"close 12" \
	"$(printf '300\t%s\n12\t%s\n' "$GATE_TITLE" "$GATE_TITLE")" \
	GATE_RESULT=success

STORIES_TITLE="a story does not render clean on main"
expect_actions "a red all-stories render files its issue" \
	"create $STORIES_TITLE" "" STORIES_RESULT=failure
expect_actions "a green all-stories render closes it" \
	"close 40" "$(printf '40\t%s\n' "$STORIES_TITLE")" STORIES_RESULT=success

SECONDARY_TITLE="a smoke flow fails in WebKit or Firefox on main"
expect_actions "a red secondary-browser smoke run files its issue" \
	"create $SECONDARY_TITLE" "" SECONDARY_RESULT=failure
expect_actions "a green secondary-browser smoke run closes it" \
	"close 41" "$(printf '41\t%s\n' "$SECONDARY_TITLE")" SECONDARY_RESULT=success

SPEED_TITLE="the speed records pull request could not be opened"
MCP_RECORDS_TITLE="the MCP verdicts pull request could not be opened"
expect_actions "records/a failed render or proposal files its part's issue" \
	"create $SPEED_TITLE" "" SPEED_RECORDS_RESULT=failure SPEED_RECORDS_PR_RESULT=
expect_actions "records/an opened pull request closes its part's issue" \
	"close 41" "$(printf '41\t%s\n' "$SPEED_TITLE")" SPEED_RECORDS_RESULT=success SPEED_RECORDS_PR_RESULT=success
expect_actions "records/nothing proposed neither files nor closes" \
	"" "$(printf '41\t%s\n' "$SPEED_TITLE")" SPEED_RECORDS_RESULT=success SPEED_RECORDS_PR_RESULT=
expect_actions "records/a green speed proposal leaves the MCP part's issue open" \
	"" "$(printf '42\t%s\n' "$MCP_RECORDS_TITLE")" SPEED_RECORDS_RESULT=success SPEED_RECORDS_PR_RESULT=success
expect_actions "records/a failed MCP proposal files its own issue" \
	"create $MCP_RECORDS_TITLE" "" MCP_RECORDS_RESULT=failure MCP_RECORDS_PR_RESULT=
expect_actions "records/an opened MCP pull request closes its issue" \
	"close 42" "$(printf '42\t%s\n' "$MCP_RECORDS_TITLE")" MCP_RECORDS_RESULT=success MCP_RECORDS_PR_RESULT=success

# --- retraction where ONE job result feeds TWO titles ---------------------------
#
# Three lanes split their result into "could not run" and "the thing it measures
# is bad", and a mirrored else is wrong for them: the middle case — a lane that
# ran and measured something bad — is a FAILURE that nonetheless retracts "could
# not run". Getting this wrong leaves a permanent "could not complete" issue open
# on a lane that completes every week, which is the stale-issue defect in a new
# costume.
#
# Parameterised over the three, because each is its own pair of titles and a copy
# of one case would pass on the day another arm's spelling drifted.

# expect_split <lane> <result-var> <outcome-var> <measured-value> <ran-title> <bad-title>
expect_split() {
	local lane="$1" res="$2" out="$3" measured="$4" ran_title="$5" bad_title="$6"
	local open
	open="$(printf '10\t%s\n20\t%s\n' "$ran_title" "$bad_title")"

	# It ran and what it measured was bad: retract "could not run", report the bad
	# measurement. Both, in the order the reporter's arms appear.
	expect_actions "$lane/a measured failure retracts 'could not run' and files what it measured" \
		"close 10,comment 20" "$open" "$res=failure" "$out=$measured"

	# It ran and everything held: both titles are false, so both go.
	expect_actions "$lane/a green run retracts both of its findings" \
		"close 10,close 20" "$open" "$res=success"

	# It never ran: the honest report, and the bad-measurement title untouched
	# because nothing measured anything.
	expect_actions "$lane/a lane that never ran files only 'could not run'" \
		"comment 10" "$open" "$res=failure"
}

expect_split growth GROWTH_RESULT GROWTH_OUTCOME breach \
	"the nightly Home growth bench could not complete" \
	"a Home growth budget is breaching on main"
expect_split plans PLANS_RESULT PLANS_OUTCOME breach \
	"the nightly read-plan bench could not complete" \
	"a read-plan test fails at volume on main"
expect_split perf PERF_RESULT PERF_OUTCOME breach \
	"the weekly PERF-3/PERF-7 run could not complete" \
	"a PERF-3/PERF-7 budget is breaching on main"
expect_split perf-mid-market PERF_MM_RESULT PERF_MM_OUTCOME breach \
	"the weekly PERF-3/PERF-7 run on the mid-market tier could not complete" \
	"a PERF-3/PERF-7 budget is breaching on main (mid-market tier)"

# A measure-only dispatch runs with the gate off. Its green is no verdict and its
# lane failure is not the weekly lane's, so no outcome may open or close an issue,
# on either tier.
perf_open="$(printf '10\t%s\n20\t%s\n30\t%s\n40\t%s\n' \
	"the weekly PERF-3/PERF-7 run on the mid-market tier could not complete" \
	"a PERF-3/PERF-7 budget is breaching on main (mid-market tier)" \
	"the weekly PERF-3/PERF-7 run could not complete" \
	"a PERF-3/PERF-7 budget is breaching on main")"
expect_actions "perf measure-only/a green run closes nothing" "" "$perf_open" \
	PERF_MEASURE_ONLY=true PERF_MM_RESULT=success PERF_MM_OUTCOME=ok PERF_RESULT=success
expect_actions "perf measure-only/a breach files nothing" "" "$perf_open" \
	PERF_MEASURE_ONLY=true PERF_MM_RESULT=failure PERF_MM_OUTCOME=breach
expect_actions "perf measure-only/a lane failure files nothing" "" "$perf_open" \
	PERF_MEASURE_ONLY=true PERF_MM_RESULT=failure PERF_MM_OUTCOME=lane-failed

expect_split renovate RENOVATE_RESULT RENOVATE_OUTCOME quiet \
	"the Renovate liveness check could not run" \
	"Renovate has stopped running against main"

# Renovate's measured verdict has two titles, and each is false once the other is
# measured: a stalled bot is running, and a stopped one is not stalled. A STALLED
# filed under "stopped" would send somebody to the Mend account over a bot that
# works.
renovate_open="$(printf '10\t%s\n20\t%s\n30\t%s\n' \
	"the Renovate liveness check could not run" \
	"Renovate has stopped running against main" \
	"Renovate is running but opens no pull requests")"
expect_actions "renovate/a stall retracts 'stopped' and files under its own title" \
	"close 10,close 20,comment 30" "$renovate_open" \
	RENOVATE_RESULT=failure RENOVATE_OUTCOME=quiet RENOVATE_STATUS=STALLED
expect_actions "renovate/a stop retracts 'stalled' and files under its own title" \
	"close 10,close 30,comment 20" "$renovate_open" \
	RENOVATE_RESULT=failure RENOVATE_OUTCOME=quiet RENOVATE_STATUS=QUIET
expect_actions "renovate/a live bot retracts all three" \
	"close 10,close 20,close 30" "$renovate_open" \
	RENOVATE_RESULT=success

# A tracker that refuses one close must not cost the report after it. Under
# `set -e` a failed retraction ahead of the STALLED filing ended the run, so the
# stall went unreported; the run still exits red because the close did not land.
: >"$stub_dir/actions"
set +e
ACTION_LOG="$stub_dir/actions" OPEN_TITLES="$renovate_open" CLOSE_FAILS=20 GH_TOKEN=stub \
	REPO=owner/repo RUN_URL=https://example.test/run/1 RENOVATE_RESULT=failure \
	RENOVATE_OUTCOME=quiet RENOVATE_STATUS=STALLED "$root/scripts/scheduled-report.sh" >/dev/null 2>&1
close_failed_status=$?
set -e
if [[ "$close_failed_status" -ne 1 ]] || [[ "$(paste -sd, - <"$stub_dir/actions")" != "close 10,comment 30" ]]; then
	echo "FAIL: renovate/a failed close still lets the stall be filed, and fails the run"
	echo "  want exit 1 actions 'close 10,comment 30'"
	echo "  got  exit $close_failed_status actions '$(paste -sd, - <"$stub_dir/actions")'"
	failures=$((failures + 1))
else
	echo "ok: renovate/a failed close still lets the stall be filed, and fails the run"
fi

expect_split mobile MOBILE_RESULT MOBILE_OUTCOME breach \
	"the weekly MOBILE-AC-2 run could not complete" \
	"PERF-1's perceived budget is breaching on main"

expect_split llm LLM_RESULT LLM_OUTCOME scenario-failed \
	"the model-driven use cases could not run" \
	"a use case is failing when driven by a real model"

expect_split backend-clock BACKEND_CLOCK_RESULT BACKEND_CLOCK_OUTCOME calendar \
	"the backend clock-drift lane could not complete" \
	"the backend suite's verdict depends on the calendar"

# --- main-health arms ----------------------------------------------------------
#
# The health check's whole value is the SUSPECT RANGE it carries: "main is red" was
# already knowable from any other pull request going red. So the assertion is not
# just that an issue is filed — it is that the range reaches the body. A reporter
# that filed the issue and dropped MAIN_SUSPECTS would look identical from the
# outside and be worth nothing.

readonly GATES_TITLE="main is red: the backend gate fails on the tip"
readonly INTEGRATION_TITLE="main is red: the integration lane fails on the tip"
readonly FRONTEND_TITLE="main is red: the frontend lane fails on the tip"
readonly UAT_TITLE="main is red: the screen-acceptance UAT fails on the tip"
readonly SONAR_TITLE="main's SonarCloud analysis was not published"
readonly SUSPECTS="- \`deadbeef\` Some Author — the commit that did it"

# What the cases below actually exercised, recorded as they run rather than
# listed by hand. The census at the end of this file reads it: a list kept
# beside the arms is a list that stops being true the day somebody adds one,
# which is exactly how MAIN_GATES_RESULT went uncovered while a comment above
# claimed every arm carried both of its cases.
covered_with_range=""
covered_no_range=""

# expect_health <name> <lane-result-variable> <expected-title> <suspects>
#
# The lane is a parameter rather than baked in, so an arm added to the reporter
# is covered by asking for it here instead of by copying this function. A copy
# would pass on the day the shared assertion below stopped holding.
expect_health() {
	local name="$1" lane="$2" title="$3" suspects="$4" out status got body
	local want="create $title"
	export ACTION_LOG="$stub_dir/actions"
	export BODY_LOG="$stub_dir/body"
	: >"$ACTION_LOG"
	: >"$BODY_LOG"
	set +e
	out="$(env OPEN_TITLES="" GH_TOKEN=stub REPO=owner/repo RUN_URL=https://example.test/run/1 \
		"$lane=failure" MAIN_SUSPECTS="$suspects" \
		"$root/scripts/scheduled-report.sh" 2>&1)"
	status=$?
	set -e
	got="$(paste -sd, - <"$ACTION_LOG")"
	body="$(cat "$BODY_LOG" 2>/dev/null || true)"

	if [[ "$status" -ne 0 ]] || [[ "$got" != "$want" ]]; then
		echo "FAIL: $name"
		echo "  exit    want 0 got $status"
		echo "  actions want '$want' got '$got'"
		printf '  output: %s\n' "$out" | sed -n 1,5p
		failures=$((failures + 1))
		return
	fi
	if [[ -n "$suspects" ]] && ! grep -qF -- "deadbeef" <<<"$body"; then
		echo "FAIL: $name — the issue was filed but the suspect range never reached its body"
		failures=$((failures + 1))
		return
	fi
	# The degraded path asserts its own text, not merely that an issue exists.
	# Without this the no-range cases pass for free: an arm that dropped the
	# fallback would still file, and "a red lane with no range still files"
	# would go on reporting ok over a body that says nothing about the window.
	if [[ -z "$suspects" ]] && ! grep -qF -- "no suspect range was computed" <<<"$body"; then
		echo "FAIL: $name — filed without saying the suspect range is unknown"
		failures=$((failures + 1))
		return
	fi
	if [[ -n "$suspects" ]]; then
		covered_with_range="$covered_with_range $lane"
	else
		covered_no_range="$covered_no_range $lane"
	fi
	echo "ok: $name"
}

expect_health "a red backend gate on main is filed with its suspect range" \
	MAIN_GATES_RESULT "$GATES_TITLE" "$SUSPECTS"

expect_health "a red backend gate with no range still files" \
	MAIN_GATES_RESULT "$GATES_TITLE" ""

expect_health "a red integration lane on main is filed with its suspect range" \
	MAIN_INTEGRATION_RESULT "$INTEGRATION_TITLE" "$SUSPECTS"

# No range computed is a degraded report, not a silent one: the issue still has to
# exist, because "main is red" is worth filing even when the window is unknown.
expect_health "a red integration lane with no range still files" \
	MAIN_INTEGRATION_RESULT "$INTEGRATION_TITLE" ""

# The frontend arm. It carries a second obligation the other two do not: while it
# is red main's SonarCloud analysis is deliberately not refreshed, so the issue is
# the only place a reader learns the quality gate's verdict has stopped moving.
expect_health "a red frontend lane on main is filed with its suspect range" \
	MAIN_FRONTEND_RESULT "$FRONTEND_TITLE" "$SUSPECTS"

# Every arm owes the degraded path a case of its own, not only the first one
# written: the fallback is per-arm text, so a missing one is missing for that arm
# alone and the other arms' cases go on passing over it. The census at the end of
# this file is what holds that, rather than this comment.
expect_health "a red frontend lane with no range still files" \
	MAIN_FRONTEND_RESULT "$FRONTEND_TITLE" ""

# The screen-acceptance arm. It is the only lane that answers whether the pages
# RENDER — the SPA lane above it passes over code that builds and never mounts —
# and on a pull request it is classifier-gated, so the tip is the one place it is
# asked unconditionally.
expect_health "a red uat lane on main is filed with its suspect range" \
	MAIN_UAT_RESULT "$UAT_TITLE" "$SUSPECTS"

expect_health "a red uat lane with no range still files" \
	MAIN_UAT_RESULT "$UAT_TITLE" ""

# The publisher, which is the arm that exists because its failure is invisible:
# a stale analysis reads exactly like a current one, so nothing but this issue
# would say the verdict stopped moving.
expect_health "a failed publish of main's analysis is filed with its suspect range" \
	MAIN_SONAR_RESULT "$SONAR_TITLE" "$SUSPECTS"

expect_health "a failed publish with no range still files" \
	MAIN_SONAR_RESULT "$SONAR_TITLE" ""

# --- merge-attest.yml -------------------------------------------------------------
#
# The push-time arm. It carries no suspect range and does not want one: it names
# the offending pull request exactly, which is the whole difference between this
# alarm and the two-hourly one above.

# The REASON is a parameter, not a constant, because the two findings do not
# share one: a commit no pull request names is reported before any verdict
# exists. Pinning the failing-verdict sentence onto both cases would test the
# no-pull-request arm against a reason the judge never emits for it.
expect_merge() {
	local name="$1" pr="$2" want_title="$3" must_say="$4" out status got body
	local why="${5:-pull request #2516 landed, and its required \`ci\` check then reported \`failure\`}"
	export ACTION_LOG="$stub_dir/actions"
	export BODY_LOG="$stub_dir/body"
	: >"$ACTION_LOG"
	: >"$BODY_LOG"
	set +e
	out="$(env OPEN_TITLES="" GH_TOKEN=stub REPO=owner/repo RUN_URL=https://example.test/run/1 \
		MERGE_VERDICT_RESULT=failure MERGE_VERDICT_PR="$pr" \
		MERGE_VERDICT_WHY="$why" MERGE_VERDICT_LANE="${6:-ci}" \
		"$root/scripts/scheduled-report.sh" 2>&1)"
	status=$?
	set -e
	got="$(paste -sd, - <"$ACTION_LOG")"
	body="$(cat "$BODY_LOG" 2>/dev/null || true)"

	if [[ "$status" -ne 0 ]] || [[ "$got" != "create $want_title" ]]; then
		echo "FAIL: $name"
		echo "  exit    want 0 got $status"
		echo "  actions want 'create $want_title' got '$got'"
		printf '  output: %s\n' "$out" | sed -n 1,5p
		failures=$((failures + 1))
		return
	fi
	# The reason has to REACH the issue. An arm that files under the right title
	# and then explains nothing sends the reader back to the run log, which is
	# the trip this alarm exists to save.
	if ! grep -qF -- "$must_say" <<<"$body"; then
		echo "FAIL: $name — filed, but the body never said '$must_say'"
		failures=$((failures + 1))
		return
	fi
	echo "ok: $name"
}

# One issue per offending pull request, so the number is IN the title. A standing
# title would collect every case under one issue, be closed once, and go stale —
# which is the dedupe above working exactly as designed against a subject it does
# not fit.
#
# It still LEADS with the state of main and the lane that broke, matching the
# health check's own titles. Six of these fired for one outage and read as six
# unrelated merges, because a reader scanning open issues saw the pull request
# and not the tree.
expect_merge "a merge over a red check is filed against its pull request" \
	2516 "main is red: \`ci\` failed on the tree merged by #2516" \
	'its required `ci` check then reported `failure`'

# A commit with no pull request has no number to name, and the title must still
# be a title rather than one ending in an empty parenthesis.
# The OTHER finding, and it must not borrow the first one's title: a commit no
# pull request names is reported before any verdict exists, so "against a failing
# verdict" would describe a check that never ran.
expect_merge "a merge with no pull request is titled for what it found" \
	"" "A merge landed on main with no pull request behind it" \
	"no pull request naming it" \
	"abc1234 landed on main with no pull request naming it, so no review and no required check ever applied to it"

# --- a green health check closes the red merges it measured ----------------------

NO_PR_TITLE="A merge landed on main with no pull request behind it"
red_merge() { printf 'main is red: `%s` failed on the tree merged by #%s' "$1" "$2"; }
health_lanes=(MAIN_GATES_RESULT MAIN_INTEGRATION_RESULT MAIN_FRONTEND_RESULT MAIN_UAT_RESULT MAIN_SONAR_RESULT)
green=()
for lane in "${health_lanes[@]}"; do green+=("$lane=success"); done
red_merges="$(printf '%s\t%s\n' 70 "$(red_merge ci 700)" 71 "$(red_merge 'the required check' 710)")"

expect_actions "a green health check closes every red merge it contains" \
	"close 70,close 71" "$red_merges" "${green[@]}" TIP=710
expect_actions "a merge newer than the measured commit stays open" \
	"close 70" "$red_merges" "${green[@]}" NEWER=710
expect_actions "a pull request that did not merge keeps its issue open" \
	"close 70" "$red_merges" "${green[@]}" NOT_MERGED=710
expect_actions "a red merge filed by hand stays open" \
	"" "$(printf '70\t%s\tsomeone\n' "$(red_merge ci 700)")" "${green[@]}"

# closes_on <name> <expected-actions> <failed checks>
closes_on() {
	expect_actions "$1" "$2" "$(printf '70\t%s\n' "$(red_merge ci 700)")" "${green[@]}" RED_JOBS="$3" "${@:4}"
}
shards='integration / integration shard (2/8);integration / integration shard (3/8);integration / integration (isolation + erasure + HTTP e2e)'
closes_on "a red merge whose integration shards failed is answered" "close 70" "$shards"
closes_on "a red license gate is not answered" "" "license gate"
closes_on "a story-plays failure beside the shards is not answered" "" "$shards;story-plays"
closes_on "a red ci that names no failed job is not answered" "" ""
closes_on "a failed job nobody listed is not answered" "" "$shards;a new job"
closes_on "a timed-out license gate is not answered" "" "license gate" CONCLUDED=timed_out
closes_on "a cancelled license gate is not answered" "" "license gate" CONCLUDED=cancelled
expect_actions "a merge with no pull request behind it is never closed" \
	"" "$(printf '72\t%s\n' "$NO_PR_TITLE")" "${green[@]}"
expect_actions "a title that only resembles a red merge stays open" \
	"" "$(printf '73\t%s, again\n74\tRe: %s\n' "$(red_merge ci 700)" "$(red_merge ci 700)")" "${green[@]}"
for lane in "${health_lanes[@]}"; do
	for result in skipped cancelled ''; do
		expect_actions "a health check whose $lane is '$result' closes no red merge" \
			"" "$red_merges" "${green[@]}" "$lane=$result"
	done
done
expect_actions "another workflow's green lane closes no red merge" "" "$red_merges" GATE_RESULT=success

# The title the reporter files is the title it closes.
export ACTION_LOG="$stub_dir/actions"
: >"$ACTION_LOG"
env OPEN_TITLES="" GH_TOKEN=stub REPO=owner/repo RUN_URL=https://example.test/run/1 MERGE_VERDICT_RESULT=failure \
	MERGE_VERDICT_PR=700 MERGE_VERDICT_LANE=ci "$root/scripts/scheduled-report.sh" >/dev/null
expect_actions "the title one run files is the title a green run closes" \
	"close 70" "$(printf '70\t%s\n' "$(sed 's/^create //' "$stub_dir/actions")")" "${green[@]}"

# expect_unreported <name> <expected-actions> <env>... — over red_merges, all green.
expect_unreported() {
	local name="$1" want="$2" status=0 got
	shift 2
	: >"$ACTION_LOG"
	env OPEN_TITLES="$red_merges" GH_TOKEN=stub REPO=owner/repo RUN_URL=https://example.test/run/1 \
		"${green[@]}" "$@" "$root/scripts/scheduled-report.sh" >/dev/null 2>&1 || status=$?
	got="$(paste -sd, - <"$ACTION_LOG")"
	if [[ "$status" -ne 1 || "$got" != "$want" ]]; then
		echo "FAIL: $name — want exit 1 actions '$want', got exit $status actions '$got'"
		failures=$((failures + 1))
		return
	fi
	echo "ok: $name"
}
expect_unreported "a failed read of the merge commit leaves its issue open and fails the run" "close 71" READ_FAILS=pull-700
expect_unreported "a failed containment read leaves its issue open and fails the run" "close 71" READ_FAILS=compare-700
expect_unreported "a failed read of the failed jobs leaves its issue open and fails the run" "close 71" READ_FAILS=checks-700
expect_unreported "a failed close of a red merge fails the run" "close 71" CLOSE_FAILS=70

# --- the jobs a green health check answers for ------------------------------------
#
# Taken from the workflows: every job of ci.yml fails beside a shard, and the
# issue may close only if ci's verdict does not wait for it, or main-health runs it.
flows="$root/.github/workflows"
# job_field <workflow> <job> <field> — a key of the job, its matrix entries included.
job_block() { awk -v job="  $2:" '$0 == job { inside=1; next } inside && /^  [^ #]/ { exit } inside && !/^ *#/' "$flows/$1"; }
job_field() { job_block "$1" "$2" | sed -nE "s/^    $3: //p"; }
job_ids() { awk '/^jobs:/ { jobs=1; next } jobs && /^  [A-Za-z_][A-Za-z0-9_-]*:/ { gsub(/[ :]/, ""); print }' "$flows/$1"; }
# shown_as <workflow> <job> — the names its check runs carry, and the matrix part of each.
shown_as() {
	local name key value
	name="$(job_field "$1" "$2" name)"
	name="${name:-$2}"
	if [[ "$name" == *'${{ matrix.'* ]]; then
		key="$(sed -E 's/.*\$\{\{ matrix\.([a-z-]+) \}\}.*/\1/' <<<"$name")"
		for value in $(job_block "$1" "$2" | sed -nE "s/^ +(- )?$key: //p" | tr -d '[],'); do
			sed -E "s/\\$\\{\\{ matrix\\.$key \\}\\}/$value/; s/\\$\\{\\{[^}]*\\}\\}/8/; s/\$/\t$value/" <<<"$name"
		done
	else
		printf '%s\t\n' "$name"
	fi
}
health_blocks="$(for job in $(job_ids main-health.yml); do job_block main-health.yml "$job"; done)"
# answered_there <job> <shown name> <matrix part> — main-health runs the same thing.
answered_there() {
	local uses legs run
	# These also judge the pull request's own diff, or steps main-health has not.
	case "$2" in deterministic-gates* | 'backend-lint (strict)' | 'frontend / fe-quality'*) return 1 ;; esac
	uses="$(job_field ci.yml "$1" uses)"
	if [[ -n "$uses" ]]; then
		grep -qxF "    uses: $uses" <<<"$health_blocks"
		return
	fi
	legs="$(job_block ci.yml "$1" | grep -A1 -E ": $3\$" | sed -nE 's/^ +legs: //p')"
	run="$(job_block ci.yml "$1" | grep -E '^ +run: make ')" || true
	if [[ -n "$legs" ]]; then
		grep -qE "^ +legs: $legs\$" <<<"$health_blocks"
	else
		[[ -n "$run" ]] && grep -qxF "$run" <<<"$health_blocks"
	fi
}
ci_needs="$(job_block ci.yml ci | awk '/^    needs:/ { inside=1; next } inside && /^    [a-z]/ { exit } inside { print $2 }')"
checked=0
answered=0
while IFS=$'\t' read -r job shown part; do
	want=""
	if ! grep -qxF "$job" <<<"$ci_needs"; then
		want="close 70"
	elif answered_there "$job" "$shown" "$part"; then
		want="close 70"
		answered=$((answered + 1))
	fi
	checked=$((checked + 1))
	closes_on "ci.yml's '$shown' failing beside a shard: '${want:-stays open}'" "$want" "integration / integration shard (2/8);$shown"
done < <(for job in $(job_ids ci.yml); do
	[[ "$job" != ci ]] || continue
	uses="$(job_field ci.yml "$job" uses)"
	if [[ -z "$uses" ]]; then
		shown_as ci.yml "$job" | sed "s/^/$job	/"
		continue
	fi
	called="$(job_field ci.yml "$job" name)"
	for inner in $(job_ids "${uses##*/}"); do
		shown_as "${uses##*/}" "$inner" | sed "s|^|$job	${called:-$job} / |"
	done
done)
if [[ "$(grep -c . <<<"$ci_needs")" -lt 10 || "$checked" -lt 40 || "$answered" -lt 20 ]]; then
	echo "FAIL: the census read $(grep -c . <<<"$ci_needs") needs and $checked check names of ci.yml, $answered of them answered; the workflow's shape moved"
	failures=$((failures + 1))
fi

# --- the census -----------------------------------------------------------------
#
# Derived from the reporter, not from a list here. Every MAIN_*_RESULT arm it
# carries owes both cases, and the obligation is checked rather than asserted in a
# comment — a comment claiming full coverage is what stood over the uncovered
# MAIN_GATES_RESULT arm until a reviewer read both files side by side.
#
# The health arms only. The daily lane's arms (VULN_RESULT, GATE_RESULT, …) carry
# no suspect range and are covered by the `expect` cases above, so a rule about
# the fallback text does not apply to them.
#
# What is matched is the ARM — an `if [ "${…:-}" = "failure" ]` line at column
# zero — rather than a bare identifier anywhere in the file. A bare match reads
# prose: a single explanatory comment in the reporter naming an arm would invent
# a lane that does not exist, and the census would both demand cases for it and
# count it towards the no-arm check below, so a reporter carrying no real arm
# could satisfy that check on a comment alone. Nothing in the tree does this
# today; the anchored pattern is what keeps it that way.
#
# `[A-Z0-9_]`, and the digit is the point: a census that silently drops a subject
# reports the same "nothing missing" as one that checked it, so a future
# MAIN_SHARD2_RESULT would be exempt from the rule by spelling alone. The count
# below is the same argument one level up — a pattern that matches nothing reads
# as total coverage, which is the loudest way this file could lie.
#
# `|| true` so the empty case reaches the message below: grep exits 1 on no match
# and this script runs under `set -e`, so without it the suite dies at this line
# having printed thirteen `ok:` lines and no reason — a gate that fails without
# saying what it found is barely better than one that passes without looking.
lanes="$(grep -oE '^if \[\[ "\$\{MAIN_[A-Z0-9_]+_RESULT:-\}" = "failure" \]\]' \
	"$root/scripts/scheduled-report.sh" |
	grep -oE 'MAIN_[A-Z0-9_]+_RESULT' | sort -u || true)"
if [[ -z "$lanes" ]]; then
	echo "FAIL: the census found no MAIN_*_RESULT arm in the reporter — the pattern stopped matching, it did not stop mattering"
	failures=$((failures + 1))
fi
for lane in $lanes; do
	case " ${health_lanes[*]} " in
	*" $lane "*) ;;
	*)
		echo "FAIL: the reporter has a $lane arm, but no case asks that a skipped $lane closes no red merge"
		failures=$((failures + 1))
		;;
	esac
	case " $covered_with_range " in
	*" $lane "*) ;;
	*)
		echo "FAIL: the reporter has a $lane arm that no case exercises with a suspect range"
		failures=$((failures + 1))
		;;
	esac
	case " $covered_no_range " in
	*" $lane "*) ;;
	*)
		echo "FAIL: the reporter has a $lane arm that no case exercises without a suspect range"
		failures=$((failures + 1))
		;;
	esac
done

# The same wiring question, asked of the push-time alarm.
#
# MERGE_VERDICT_RESULT is fed by merge-attest.yml, not by main-health.yml, so
# the census above cannot see it — it is keyed on MAIN_*_RESULT and on that one
# workflow. An arm nothing asks about is an arm that can be added with its cases
# and still file nothing, which is the failure this census exists to catch.
#
# The limit, stated rather than implied: this covers the arms fed by a workflow
# job result. The daily lane's own arms (VULN_RESULT, GATE_RESULT, PERF_RESULT
# and the rest) are reached through scheduled.yml and are not checked here.
attest="$root/.github/workflows/merge-attest.yml"
if ! grep -qE "needs\.verdict\.result == 'failure'" "$attest"; then
	echo "FAIL: scheduled-report has a MERGE_VERDICT_RESULT arm, but merge-attest's report job does not run for a failing verdict — the arm is unreachable"
	failures=$((failures + 1))
else
	echo "ok: the push-time alarm's report job runs when the verdict fails"
fi
for key in MERGE_VERDICT_RESULT MERGE_VERDICT_PR MERGE_VERDICT_WHY; do
	if ! grep -qE "^ *${key}: \\$\{\{ needs\.verdict\." "$attest"; then
		echo "FAIL: merge-attest's report job does not pass $key to the reporter, so the arm reads an unset variable"
		failures=$((failures + 1))
	fi
done
# Three wiring facts the judge cannot check for itself, because each is a
# property of the QUERY that feeds it rather than of the payload it receives. A
# judge fed the wrong data agrees with it.
# Matched on the QUERY STRING, not on the words: both of these appear in the
# comments explaining them, and a check that matched prose would pass with the
# code gone — which is the failure mode these exist to prevent, one level up.
if ! grep -qF 'gh api --paginate --slurp' "$attest"; then
	echo "FAIL: merge-attest reads check runs without --paginate --slurp. per_page caps at 100 and"
	echo "      filter=all counts every ATTEMPT, so a re-run pull request passes it — and the tail"
	echo "      that gets dropped is the OLDEST attempt, which is the one the judge reads."
	failures=$((failures + 1))
else
	echo "ok: the check-run query is paginated, so a re-run pull request does not truncate"
fi
if ! grep -qF 'check-runs?per_page=100&filter=all' "$attest"; then
	echo "FAIL: merge-attest asks for check runs without filter=all. The endpoint defaults to"
	echo "      filter=latest, which returns only the most recent attempt per check — and the judge"
	echo "      reads the OLDEST attempt precisely so a re-run after the merge cannot clear the"
	echo "      record of the merge it was absent for. The default makes that rule unenforceable."
	failures=$((failures + 1))
else
	echo "ok: the check-run query asks for every attempt, not only the latest"
fi
if ! grep -qF 'pulls="$(./scripts/merge-pull-request.sh)"' "$attest" ||
	! grep -qE "^[[:space:]]*--jq '\\[\\[\\.\\[\\] \\| \\{number, merged_at, head_sha: \\.head\\.sha\\}\\] \\| min_by\\(\\.number\\)\\]" "$root/scripts/merge-pull-request.sh"; then
	echo "FAIL: merge-attest does not narrow the commit's pull requests to one before reading a head."
	echo "      The endpoint can return several for one commit, and taking the head from a different"
	echo "      element than the judge reports on means describing pull request A while judging B's"
	echo "      checks against A's merge time."
	failures=$((failures + 1))
else
	echo "ok: one pull request is chosen once, and the head comes from that same element"
fi
# A commit message is untrusted text, and a long one does not fit a step's environment.
if grep -qF 'head_commit' "$attest"; then
	echo "FAIL: merge-attest must leave the commit message to merge-pull-request.sh, which reads it from the checkout"
	failures=$((failures + 1))
else
	echo "ok: the workflow itself never holds the commit message"
fi
if ! grep -qF "needs.verdict.outputs.why != ''" "$attest"; then
	echo "FAIL: merge-attest's report job runs on a failed verdict without requiring a REASON."
	echo "      The judge exits 2 with no reason when its input is missing, and a failed API step"
	echo "      leaves the same shape — either would file the default merge-accusing issue with"
	echo "      nothing behind it."
	failures=$((failures + 1))
else
	echo "ok: the report job requires a reason, not merely a failure"
fi

if ! grep -qF 'scripts/check-merge-verdict.sh' "$attest"; then
	echo "FAIL: merge-attest.yml never runs the judge, so its verdict job cannot fail for the reason the arm reports"
	failures=$((failures + 1))
else
	echo "ok: the push-time alarm runs the judge it reports on"
fi

# --- the other half of the same invariant ---------------------------------------
#
# An arm in the reporter is only reachable if main-health both RUNS the report
# job for that lane and passes the lane's result in. Those are two lines in a
# different file, and the reporter's own test cannot see them — which is how a
# lane has been added with its arm, its env line and both cases, and still
# filed nothing: the report job's `if:` did not select it, so a failure of that
# lane alone skipped the job entirely and the arm was never reached.
#
# One invariant spelled on both sides of a wire is one item. So the census asks
# the workflow the same question it asks the reporter, and fails in the
# direction that was missed rather than only the one that was covered.
health="$root/.github/workflows/main-health.yml"
# The REPORT JOB's own block, not the whole file. Searching the file would let
# any other job's matching line stand in for the one that was removed — the
# gate would go on passing while the job it is about lost the wiring, which is
# the same "matched something, therefore fine" mistake it exists to catch.
#
# The slice runs from the job key at two-space indent to the next one; an empty
# slice means the job was renamed or removed, and that fails rather than
# silently checking nothing.
#
# The boundary matches every id GitHub Actions accepts — uppercase and digits
# included — because a boundary NARROWER than its subject is how this check
# would reacquire the hole it was written to close: a job the pattern does not
# recognise never ends the slice, so the slice swallows it and that job's wiring
# can satisfy the census on the report job's behalf.
report_job="$(awk '/^  report:/{inside=1} inside&&/^  [A-Za-z_][A-Za-z0-9_-]*:/&&!/^  report:/{exit} inside' "$health")"
if [[ -z "$report_job" ]]; then
	echo "FAIL: no 'report' job found in main-health.yml — the wiring checks below would pass by scanning nothing"
	failures=$((failures + 1))
fi
# What this loop USED to ask of the report job's `if:` was whether it selects a
# failing lane. It no longer may: the job has to run whatever the lanes said, or
# the retraction half of the reporter is unreachable. So the per-lane question is
# now about the wiring that carries a result IN, and reachability moved below,
# where it is one question per workflow rather than one per lane.
needs_list="$(grep -oE '^    needs: \[[^]]*\]' <<<"$report_job" | sed -E 's/^    needs: \[//; s/\]$//')"
if [[ -z "$needs_list" ]]; then
	echo "FAIL: main-health's report job declares no 'needs:' list, so every needs.<job>.result it passes reads empty"
	failures=$((failures + 1))
fi
for lane in $lanes; do
	# MAIN_UAT_RESULT -> uat
	job="$(printf '%s' "$lane" | sed -E 's/^MAIN_(.+)_RESULT$/\1/' | tr '[:upper:]' '[:lower:]')"
	# A job absent from `needs:` is still legal to reference: needs.<job>.result
	# simply answers with an empty string, which the reporter reads as "no
	# verdict" and passes over in silence. The arm is reached, does nothing, and
	# nothing fails — which is the shape this census exists to refuse.
	case ",${needs_list// /}," in
	*",$job,"*) ;;
	*)
		echo "FAIL: $lane has a reporter arm, but '${job}' is not in main-health's report job 'needs:' — needs.${job}.result reads empty and the arm silently does nothing"
		failures=$((failures + 1))
		;;
	esac
	if ! grep -qE "^ *${lane}: \\\$\{\{ needs\.${job}\.result \}\}" <<<"$report_job"; then
		echo "FAIL: $lane has a reporter arm, but main-health never passes needs.${job}.result in as $lane"
		failures=$((failures + 1))
	fi
done

# --- scheduled.yml carries every verdict it produces --------------------------
#
# The census above is main-health's, and it keys on a job name DERIVED from the
# variable (MAIN_UAT_RESULT -> uat). scheduled.yml cannot be asked that way:
# GATE_RESULT is quality-gate and CLOCK_RESULT is fe-clock-drift. Nothing
# mechanical connects the two halves of those names, and a census that needed
# a hand-kept mapping would be a second copy of the wiring it checks — stale the first time somebody edits one and not the other.
#
# So this asks the two questions that ARE mechanical, and between them they close
# the same hole from both ends:
#
#   a job the report job does not need   — its result never reaches the reporter.
#   a result the reporter reads and the  — the arm is reached, reads an empty
#   report job never passes in             string, files nothing, fails nothing.
#
# Both are silent. A job added without its `needs:` entry produces a lane that
# runs, goes red, and is reported by nobody — which is indistinguishable from a
# lane that passed.
sched="$root/.github/workflows/scheduled.yml"
# mcp-sweep.yml is the same lane's by-hand half, so it answers the same question.
for wf in "$sched" "$root/.github/workflows/mcp-sweep.yml"; do
	wf_name="$(basename "$wf")"
	wf_report="$(awk '/^  report:/{inside=1} inside&&/^  [A-Za-z_][A-Za-z0-9_-]*:/&&!/^  report:/{exit} inside' "$wf")"
	if [[ -z "$wf_report" ]]; then
		echo "FAIL: no 'report' job found in $wf_name — the wiring checks below would pass by scanning nothing"
		failures=$((failures + 1))
	fi
	wf_needs="$(grep -oE '^    needs: \[[^]]*\]' <<<"$wf_report" | sed -E 's/^    needs: \[//; s/\]$//')"

	# The job keys are the two-space-indented ones after `jobs:`; a step or a `with:`
	# sits deeper and a top-level key sits shallower. Derived from the workflow
	# rather than listed, so a job added tomorrow is covered without editing this.
	for job in $(awk '/^jobs:/{j=1;next} j&&/^  [A-Za-z_][A-Za-z0-9_-]*:/{gsub(/[: ]/,"");print}' "$wf"); do
		[[ "$job" == "report" ]] && continue
		case ",${wf_needs// /}," in
		*",$job,"*) ;;
		*)
			echo "FAIL: $wf_name job '$job' is not in its report job's 'needs:' — it can go red with nobody reporting it"
			failures=$((failures + 1))
			;;
		esac
	done
done

# The other end: every result and outcome the reporter READS is handed in by one
# of the workflows that CALL it. The reporter serves every caller from one set
# of arms — MAIN_* is main-health's, MERGE_VERDICT_* is merge-attest's, MCP_* is
# mcp-sweep's — so asking one workflow alone for every variable reports the
# other callers' arms as unwired.
#
# The callers are derived by grepping for the script, and the block searched is
# the JOB that runs it rather than the whole file: any other job's matching line
# would otherwise stand in for the one that was removed. A caller added tomorrow
# joins this census by existing; a skip-list per prefix would instead have to be
# remembered, and the one nobody remembers is the arm that silently does nothing.
callers="$(grep -rl 'scheduled-report\.sh' "$root/.github/workflows/")"
if [[ -z "$callers" ]]; then
	echo "FAIL: no workflow calls scheduled-report.sh — this census would pass by scanning nothing"
	failures=$((failures + 1))
fi
handed_in="$(for wf in $callers; do
	awk '
		/^  [A-Za-z_][A-Za-z0-9_-]*:/ { if (buf ~ /scheduled-report\.sh/) printf "%s", buf; buf = "" }
		{ buf = buf $0 "\n" }
		END { if (buf ~ /scheduled-report\.sh/) printf "%s", buf }
	' "$wf"
done)"
if [[ -z "$handed_in" ]]; then
	echo "FAIL: no reporting job found in any caller — this census would pass by scanning nothing"
	failures=$((failures + 1))
fi
# `[^}]*` rather than nothing between `:-` and `}`. A variable read with a
# FALLBACK — ${RENOVATE_STATUS:-unknown} — is still a variable the reporter
# needs handed in, and an extractor that only matched the empty default read a
# smaller reporter than the real one and reported PASS over the difference.
# There is no failing assertion for a census that under-counts, which is why the
# boundary is wide here and the cases below pin it.
for var in $(grep -oE '\$\{[A-Z_]+_(RESULT|OUTCOME|STATUS):-[^}]*\}' "$root/scripts/scheduled-report.sh" |
	sed -E 's/^\$\{//; s/:-[^}]*\}$//' | sort -u); do
	# `needs.vuln` and `needs['fe-clock-drift']` are both how a verdict is handed
	# in — a hyphenated job name has no dotted spelling — so the boundary admits
	# either. Matching only the dotted one would report every hyphenated job as
	# unwired, and a census that cries wolf gets deleted rather than fixed.
	if ! grep -qE "^ *${var}: \\\$\{\{ needs[.[]" <<<"$handed_in"; then
		echo "FAIL: the reporter reads $var, but no workflow that calls it passes it in — the arm reads empty and does nothing"
		failures=$((failures + 1))
	fi
done

# --- every finding that can be FILED can be RETRACTED ---------------------------
#
# Derived from the reporter rather than listed here, because a list kept beside
# the arms stops being true the day somebody adds one. A `report` with a literal
# title makes a STANDING claim about a lane's state, and a standing claim nothing
# withdraws is the defect this whole change is about: an arm added without its
# `resolve` is a one-line omission whose only symptom is an issue nobody closes.
#
# The exemption is the CODE SHAPE, not a skip-list. `report "$merge_title"` names
# one merge, so resolve_red_merges closes it by pull request and has cases of its
# own above. `[^"$]` excuses a computed title and never a literal one.
reporter="$root/scripts/scheduled-report.sh"
reported="$(grep -oE '^  report "[^"$]+"' "$reporter" | sed -E 's/^  report "//; s/"$//' | sort -u)"
resolved="$(grep -oE '^  resolve "[^"$]+"' "$reporter" | sed -E 's/^  resolve "//; s/"$//' | sort -u)"
# A pattern that has stopped matching reads as total coverage, which is the
# loudest way this file could lie.
if [[ -z "$reported" ]]; then
	echo "FAIL: the census found no literal report title in the reporter — the pattern stopped matching, it did not stop mattering"
	failures=$((failures + 1))
fi
while IFS= read -r title; do
	[[ -z "$title" ]] && continue
	if ! grep -qxF "$title" <<<"$resolved"; then
		echo "FAIL: the reporter files \"$title\" and never retracts it — a green run leaves that issue open over a fixed tree"
		failures=$((failures + 1))
	fi
done <<<"$reported"
# And the other direction, because a retraction for a title nothing files is dead
# code that reads exactly like coverage: the check above would count it and be
# satisfied by it.
while IFS= read -r title; do
	[[ -z "$title" ]] && continue
	if ! grep -qxF "$title" <<<"$reported"; then
		echo "FAIL: the reporter retracts \"$title\" but no arm files it — either the title drifted or the arm is gone"
		failures=$((failures + 1))
	fi
done <<<"$resolved"


# --- the axes REACH `gh`, not only the source ------------------------------------
#
# One case, end to end, because the census below reads the reporter and a reader
# could satisfy it while `report()` passed none of it on. This asserts on what the
# stub was actually invoked with.
export ACTION_LOG="$stub_dir/actions"
export LABEL_LOG="$stub_dir/labels"
: >"$ACTION_LOG"
: >"$LABEL_LOG"
set +e
label_out="$(env OPEN_TITLES="" GH_TOKEN=stub REPO=owner/repo \
	RUN_URL=https://example.test/run/1 GATE_RESULT=failure GATE_STATUS=ERROR \
	"$root/scripts/scheduled-report.sh" 2>&1)"
label_status=$?
set -e
got_labels="$(sort "$LABEL_LOG" | paste -sd, -)"
want_labels="area: ci-tests,bug,priority: high"
if [[ "$label_status" -ne 0 ]] || [[ "$got_labels" != "$want_labels" ]]; then
	echo "FAIL: a filed issue does not carry its axes"
	echo "  exit   want 0 got $label_status"
	echo "  labels want '$want_labels' got '$got_labels'"
	printf '  output: %s\n' "$label_out" | sed -n 1,3p
	failures=$((failures + 1))
else
	echo "ok: a filed issue carries one priority, one area and its provenance"
fi
unset LABEL_LOG

# --- every finding names its axes -----------------------------------------------
#
# docs/reference/issue-labels.md requires exactly one `priority:` and exactly one
# `area:` on every issue, and states the invariant an auto-filer defeats:
# UNLABELLED MEANS NOBODY HAS LOOKED AT IT YET. This reporter is the one filer in
# the tree that files with no human present, so an arm that files on a provenance
# word alone makes its issue claim something false about itself.
#
# Derived from BOTH owners and copied from neither: the arms from the reporter,
# the vocabulary from the taxonomy page. A list kept here is exactly what let the
# UAT arm inherit this gap — it "was written to match its siblings", and matching
# your siblings is how a defect becomes a convention.
labels_doc="$root/docs/reference/issue-labels.md"
# `|| true` on both, for the reason the lane census below spells out: grep exits
# 1 on no match and this file runs under `set -e`, so without it a taxonomy that
# stopped matching would kill the suite mid-run with no message at all — a gate
# that fails without saying what it found, which is barely better than one that
# passes without looking. The empty case has to REACH the check below.
priorities="$(grep -oE '`priority: [a-z]+`' "$labels_doc" | tr -d '`' | sed 's/^priority: //' | sort -u || true)"
areas="$(sed -n '/^\*\*Area\*\* is where the fix lives/,/^$/p' "$labels_doc" |
	grep -oE '`[a-z-]+`' | tr -d '`' | sort -u || true)"
# A vocabulary that reads as empty would accept anything, which is the direction
# a census must not fail in: it would report PASS over arms naming labels that do
# not exist.
if [[ -z "$priorities" ]] || [[ -z "$areas" ]]; then
	echo "FAIL: the label taxonomy could not be read from docs/reference/issue-labels.md — the patterns stopped matching, the rule did not stop mattering"
	failures=$((failures + 1))
fi

# EVERY report call, not only the ones with a literal title. The retraction
# census above exempts the computed `report "$merge_title"`; the LABEL
# obligation has no such exemption — that issue is read by a human like any other.
arm_total="$(grep -cE '^  report ' "$reporter")"
arms_with_labels="$(sed -nE 's/^  report "([^"]*)" "([^"]*)".*/\1\t\2/p' "$reporter")"
arm_labelled="$(grep -c . <<<"$arms_with_labels" || true)"
if [[ "$arm_total" -ne "$arm_labelled" ]]; then
	echo "FAIL: the reporter has $arm_total report call(s) but $arm_labelled carry a quoted label list."
	echo "      An arm filing on a bare provenance word files an issue that reads as untriaged,"
	echo "      and this count is the only thing that notices — the arm itself works fine."
	failures=$((failures + 1))
fi

while IFS=$'\t' read -r arm_title arm_label_list; do
	[[ -z "$arm_title" ]] && continue
	seen_priority=0
	seen_area=0
	while IFS= read -r one; do
		[[ -z "$one" ]] && continue
		case "$one" in
		"priority: "*)
			seen_priority=$((seen_priority + 1))
			if ! grep -qxF "${one#priority: }" <<<"$priorities"; then
				echo "FAIL: \"$arm_title\" files '$one', which is not a priority in docs/reference/issue-labels.md"
				failures=$((failures + 1))
			fi
			;;
		"area: "*)
			seen_area=$((seen_area + 1))
			if ! grep -qxF "${one#area: }" <<<"$areas"; then
				echo "FAIL: \"$arm_title\" files '$one', which is not an area in docs/reference/issue-labels.md"
				failures=$((failures + 1))
			fi
			;;
		esac
	done <<<"${arm_label_list//,/$'\n'}"
	# EXACTLY one of each, not at least one. The rulebook says exactly, and a
	# check that accepted two would not be holding the rule it cites — two
	# priorities on one issue is a filter that double-counts it.
	if [[ "$seen_priority" -ne 1 ]]; then
		echo "FAIL: \"$arm_title\" files $seen_priority 'priority:' labels, want exactly 1"
		failures=$((failures + 1))
	fi
	if [[ "$seen_area" -ne 1 ]]; then
		echo "FAIL: \"$arm_title\" files $seen_area 'area:' labels, want exactly 1"
		failures=$((failures + 1))
	fi
done <<<"$arms_with_labels"
if [[ "$failures" -eq 0 ]]; then
	echo "ok: all $arm_total arms name exactly one priority and one area, from the taxonomy page"
fi
# --- the report job is REACHED on a green run -----------------------------------
#
# One question per workflow, because it is one fact about the job: it must run
# whatever its lanes said. Gate it on a failure again and retraction breaks in
# the silent direction — green run, skipped job, issue left open over a fixed
# tree, and no assertion anywhere fails. That is how the defect this change
# fixes went unnoticed for as long as it did.
for wf in "$health" "$root/.github/workflows/scheduled.yml" "$root/.github/workflows/mcp-sweep.yml"; do
	wf_name="$(basename "$wf")"
	wf_job="$(awk '/^  report:/{inside=1} inside&&/^  [A-Za-z_][A-Za-z0-9_-]*:/&&!/^  report:/{exit} inside' "$wf")"
	if [[ -z "$wf_job" ]]; then
		echo "FAIL: no 'report' job found in $wf_name — the checks below would pass by scanning nothing"
		failures=$((failures + 1))
		continue
	fi
	# The `if:` block alone: from its key to the next key at the same indent. The
	# comments explaining it sit ABOVE the key and are deliberately out of scope —
	# they name the very clause being forbidden here, so a check that read prose
	# would fail on the comment explaining why the code is right.
	cond="$(awk '/^    if:/{inside=1; print; next} inside&&/^    [a-z]/{exit} inside' <<<"$wf_job")"
	if [[ -z "$cond" ]]; then
		echo "FAIL: $wf_name's report job has no 'if:' — it either never runs, or runs on a cancelled workflow carrying results no lane produced"
		failures=$((failures + 1))
		continue
	fi
	if grep -qE 'needs[.[]' <<<"$cond"; then
		echo "FAIL: $wf_name's report job gates its 'if:' on a lane result."
		echo "      The reporter RETRACTS a finding whose check came back green, and this job is"
		echo "      skipped on exactly the run that would do it. Green run, skipped job, issue left"
		echo "      open over a fixed tree, and nothing fails."
		failures=$((failures + 1))
		continue
	fi
	if ! grep -qF '!cancelled()' <<<"$cond"; then
		echo "FAIL: $wf_name's report job does not guard on '!cancelled()', so a cancelled run reaches the reporter carrying lane results nothing produced"
		failures=$((failures + 1))
		continue
	fi
	echo "ok: $wf_name's report job is reached whatever its lanes said"
done

# Both ends of the backend clock lane's verdict: the line the drift script prints
# when its suites fail, and the pattern scheduled.yml greps for to set outcome.
verdict_pattern="$(sed -nE "s/.*grep -q '(\^backend-clock-drift: [^']*)' clock-drift\.log.*/\1/p" "$sched")"
mkdir -p "$stub_dir/red-make"
printf '#!/bin/sh\nexit 2\n' >"$stub_dir/red-make/make"
chmod +x "$stub_dir/red-make/make"
printed="$(PATH="$stub_dir/red-make:$PATH" BACKEND_CLOCK_SKEW=fixture:200 \
	bash "$root/scripts/backend-clock-drift.sh" 2>&1 || true)"
if [[ -z "$verdict_pattern" ]] || ! grep -q "$verdict_pattern" <<<"$printed"; then
	echo "FAIL: scheduled.yml greps for '${verdict_pattern}', which backend-clock-drift.sh does not print when its suites fail"
	failures=$((failures + 1))
else
	echo "ok: a failed suite at the moved clock prints the line scheduled.yml reads as its verdict"
fi

# --- only the default branch files or closes ------------------------------------
#
# The rule lives in the reporter, so it holds for every caller. A red lane and a
# green one on another ref must both leave the tracker alone.
expect_actions "a red check on another branch files nothing" \
	"" "" GATE_RESULT=failure GATE_STATUS=ERROR GITHUB_REF=refs/heads/feature
expect_actions "a green check on another branch closes nothing" \
	"" "$(printf '7\t%s\n' "$GATE_TITLE")" GATE_RESULT=success GITHUB_REF=refs/heads/feature
set +e
noref_out="$(env -u DEFAULT_BRANCH OPEN_TITLES="" GH_TOKEN=stub REPO=owner/repo \
	RUN_URL=https://example.test/run/1 GATE_RESULT=failure \
	"$root/scripts/scheduled-report.sh" 2>&1)"
noref_status=$?
set -e
if [[ "$noref_status" -eq 0 ]]; then
	echo "FAIL: the reporter ran with no DEFAULT_BRANCH, so it cannot know whose issues it files"
	printf '  output: %s\n' "$noref_out" | sed -n 1,3p
	failures=$((failures + 1))
else
	echo "ok: the reporter refuses to run without DEFAULT_BRANCH"
fi

# And every caller hands the default branch in, read from the event rather than
# typed, so a renamed default branch moves with it.
for wf in $callers; do
	wf_job="$(awk '
		/^  [A-Za-z_][A-Za-z0-9_-]*:/ { if (buf ~ /scheduled-report\.sh/) printf "%s", buf; buf = "" }
		{ buf = buf $0 "\n" }
		END { if (buf ~ /scheduled-report\.sh/) printf "%s", buf }
	' "$wf")"
	if ! grep -qE '^ *DEFAULT_BRANCH: \$\{\{ github\.event\.repository\.default_branch \}\}' <<<"$wf_job"; then
		echo "FAIL: $(basename "$wf") calls scheduled-report.sh without DEFAULT_BRANCH from the event"
		failures=$((failures + 1))
	fi
done

# --- what a shard of the model sweep did ------------------------------------------
#
# scripts/e2e-llm-shard-outcome.sh reads evidence: verdict lines and LANE DONE.
# "Could not run" is only true when no case was driven; a shard that drove
# cases and then stopped, however it stopped, is a cut-off.
outcome_dir="$stub_dir/outcome"
mkdir -p "$outcome_dir"
expect_outcome() {
	local name="$1" want="$2"
	shift 2
	local got
	got="$("$root/scripts/e2e-llm-shard-outcome.sh" "$@" | paste -sd' ' -)"
	if [[ "$got" != "$want" ]]; then
		echo "FAIL: $name"
		echo "  want '$want' got '$got'"
		failures=$((failures + 1))
		return
	fi
	echo "ok: $name"
}
printf 'BATCH ci1 #1: 2 cases\nci1 case1_a: PASS\nci1 case2_b: PASS\nLANE DONE ci1\n' >"$outcome_dir/done.log"
expect_outcome "a finished shard with every case passing is ok" "outcome=ok driven=2" shard "$outcome_dir/done.log"
printf 'ci1 case1_a: PASS\nci1 case2_b: FAIL (1/3)\nLANE DONE ci1\n' >"$outcome_dir/fail.log"
expect_outcome "a finished shard with a case below its bar is scenario-failed" \
	"outcome=scenario-failed driven=2" shard "$outcome_dir/fail.log"
printf 'ci1 case1_a: PASS\nci1 case2_b: FAIL (0/3)\nci1 case2_b: PASS\nci1 case3_c: PASS\n' >"$outcome_dir/crash.log"
expect_outcome "a shard that drove cases and crashed is cut off, each case counted once" \
	"outcome=cut-off driven=3" shard "$outcome_dir/crash.log"
printf 'ci1 case1_a: PASS\nLANE STOPPED ci1: read x\n' >"$outcome_dir/stopped.log"
expect_outcome "a shard stopped after driving a case is cut off" "outcome=cut-off driven=1" shard "$outcome_dir/stopped.log"
printf 'BATCH ci1 #1: 2 cases\nHARNESS: no stamp\n' >"$outcome_dir/none.log"
expect_outcome "a shard that drove nothing could not run" "outcome=lane-failed driven=0" shard "$outcome_dir/none.log"
expect_outcome "a shard with no log could not run" "outcome=lane-failed driven=0" shard "$outcome_dir/missing.log"

run_dir() {
	local dir="$outcome_dir/$1"
	shift
	rm -rf "$dir" && mkdir -p "$dir"
	local i=0 pair
	for pair in "$@"; do
		i=$((i + 1))
		echo "${pair%%:*}" >"$dir/outcome-$i"
		echo "${pair##*:}" >"$dir/driven-$i"
	done
	echo "$dir"
}
expect_outcome "every shard finished and the verdicts are whole: ok" \
	"outcome=ok driven=5" run "$(run_dir whole ok:2 ok:3)" 2 yes
expect_outcome "a finished run with a failing case is scenario-failed" \
	"outcome=scenario-failed driven=5" run "$(run_dir red ok:2 scenario-failed:3)" 2 yes
expect_outcome "one shard that could not run beside one that drove makes a cut-off, not could-not-run" \
	"outcome=cut-off driven=3" run "$(run_dir half lane-failed:0 ok:3)" 2 yes
expect_outcome "a shard that never reported makes a cut-off when another drove" \
	"outcome=cut-off driven=3" run "$(run_dir short ok:3)" 2 yes
expect_outcome "finished shards whose verdicts do not cover every scenario are a cut-off" \
	"outcome=cut-off driven=5" run "$(run_dir gap ok:2 ok:3)" 2 no
expect_outcome "no shard drove a case: could not run" \
	"outcome=lane-failed driven=0" run "$(run_dir dead lane-failed:0 lane-failed:0)" 2 no
expect_outcome "no shard reported at all: could not run" \
	"outcome=lane-failed driven=0" run "$(run_dir empty)" 2 no

if [[ "$failures" -ne 0 ]]; then
	echo "FAIL: $failures case(s)" >&2
	exit 1
fi
echo "OK: scheduled-report files one issue per check"
