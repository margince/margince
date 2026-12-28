#!/usr/bin/env bash
# scheduled-report.sh — turn a failing scheduled check into a durable issue.
#
# Called by the report job of every workflow that names this script (grep
# .github/workflows/ for it), on every run of the default branch. A red
# scheduled run notifies essentially nobody by default, which is the whole reason
# these checks moved off the PR path in the first place: nothing was going to make
# someone look. An issue is the artifact that survives until it is closed.
#
# One OPEN issue per check, keyed on an exact title. A daily re-file would bury
# the original and whatever discussion it collected, so a repeat comments on the
# existing issue instead — "still red" costs no second triage.
set -euo pipefail

: "${GH_TOKEN:?the reporting step needs a token to file issues}"
: "${REPO:?REPO must name the repository to file against}"
: "${RUN_URL:?RUN_URL must link the run that produced this verdict}"
: "${GITHUB_REF:?GITHUB_REF must name the ref this run measured}"
: "${GITHUB_SHA:?GITHUB_SHA must name the commit this run measured}"
: "${DEFAULT_BRANCH:?DEFAULT_BRANCH must name the branch whose issues this files}"

# Every issue here is about the default branch. A run on any other ref measured
# that ref, so its verdicts neither file nor close one; its run summary says
# what it found.
if [[ "$GITHUB_REF" != "refs/heads/$DEFAULT_BRANCH" ]]; then
  echo "run on $GITHUB_REF, not refs/heads/$DEFAULT_BRANCH: no issue filed or closed"
  exit 0
fi

# Every open issue this bot filed. Someone else's is left out: an issue opened
# first under an alarm's title would otherwise take the alarm over.
#
# ALL of them, read ONCE for the whole run — not a first page of them, and
# not once per finding. A capped read answers "no issue with this title" the
# moment the tracker outgrows the cap, and because the cap pages newest-first,
# the issue it stops short of is precisely the long-lived one the dedupe exists
# to find. The tracker passing that mark is invisible from here: nothing fails,
# a second issue is simply filed under a title that already had one, and the
# discussion on the first is left behind.
#
# Read once because there are now two callers per arm rather than one, and every
# arm asks about a different title on the same tracker. Paginating the whole
# thing per question got more expensive with each arm added, for an answer that
# cannot change inside one run.
open_issues="$(mktemp)"
trap 'rm -f "$open_issues"' EXIT
gh api --paginate "repos/$REPO/issues?state=open&per_page=100" |
  jq -sc '[.[][] | select(has("pull_request") | not)
    | select(.user.login == "github-actions[bot]") | {number, title}]' >"$open_issues"

# lookup <title> — the number of the OLDEST open issue under this EXACT title,
# or nothing.
#
# Oldest, because it is the one carrying whatever triage the title has already
# collected. Two issues under one title is the state a capped read produced, and
# the repeat belongs on the one contacts have been talking in.
lookup() {
  jq -r --arg t "$1" '[.[] | select(.title == $t)] | min_by(.number) | .number // empty' \
    "$open_issues"
}

# report <title> <labels> <body>
#
# `labels` is a comma-separated list and carries the three axes the rulebook
# requires, not a provenance word alone: exactly one `priority:`, exactly one
# `area:`, and whatever provenance applies. Every issue this reporter filed used
# to carry `bug` and nothing else, which made each one claim something false
# about itself — docs/reference/issue-labels.md protects one invariant, that
# UNLABELLED MEANS NOBODY HAS LOOKED AT IT YET, and this is the one filer in the
# tree that files with no human present, so it is the one most likely to be read
# by somebody who was not there when it was written.
#
# `area:` is a FILING guess and is meant to be. A red frontend lane may need its
# fix in `frontend/`, but nothing here knows that; what is knowable is that CI is
# what observed it. A human retriaging may move it, and moving a wrong label is a
# different act from adding a missing one.
report() {
  local title="$1" labels="$2" body="$3" existing
  existing="$(lookup "$title")"
  if [[ -n "$existing" ]]; then
    echo "already open as #$existing — commenting"
    gh issue comment "$existing" --repo "$REPO" \
      --body "Still failing on the run of $(date -u +%Y-%m-%d): $RUN_URL"
    return
  fi
  echo "filing: $title"
  # One --label per name rather than one comma-joined value. Every label here
  # carries a space, and leaving `gh` to split the list is a guess about a flag
  # whose parsing is not ours.
  local -a label_args=()
  local one
  while IFS= read -r one; do
    [[ -n "$one" ]] && label_args+=(--label "$one")
  done <<<"${labels//,/$'\n'}"
  gh issue create --repo "$REPO" --title "$title" "${label_args[@]}" --body "$body"
}

# resolve <title> — the other half of report, for a check that came back GREEN.
#
# Without this the issue is the only artifact of a red and nothing retracts it:
# a finding outlives its fix by however long it takes somebody to notice by
# hand, and the tracker answers "is main red, and is anyone on it" wrongly in
# both directions at once. It happened to margince/margince#5118 the day this
# was written — filed 05:35Z, fixed on main at 06:49Z, still open hours later.
#
# It also makes each red its own issue rather than one standing title
# accumulating every distinct breakage a lane has ever had, each with a
# different cause and a different fix. The dedupe above is right that a daily
# re-file would bury a live discussion; it was never an argument for keeping the
# discussion open once the subject was gone.
#
# CALLED ONLY FOR A CHECK THAT ACTUALLY PASSED. A `skipped` or `cancelled`
# result must reach neither half — it is the absence of a verdict, and reading
# it as a green one would close a finding nothing re-examined. That is the one
# direction this must not fail in, so it is a case in
# scripts/test-scheduled-report.sh rather than a caution here.
resolve() {
  local title="$1" existing
  existing="$(lookup "$title")"
  if [[ -z "$existing" ]]; then
    return
  fi
  close_green "$existing" "Closed by the lane that filed it, which re-ran and passed."
}

# close_green <number> <why>
close_green() {
  echo "green again — closing #$1"
  # A failed close is counted, not raised: under `set -e` a bare failure here
  # would end the run before the arms below it file what they measured.
  gh issue close "$1" --repo "$REPO" --reason completed \
    --comment "Green on the $(date -u +%Y-%m-%d) run: $RUN_URL

$2 If this issue was
about something the run does not measure, reopen it — the close means the check
is green, not that every question on the thread was answered." ||
    unreported=1
}

# merge_red_title <lane> <pull request> — for the arm that files a red merge and
# for resolve_red_merges, which finds those issues again by it.
merge_red_title() {
  printf 'main is red: `%s` failed on the tree merged by #%s' "$1" "$2"
}

# red_ci_jobs <head commit> — every job of `ci`'s own runs there, all attempts,
# that ended in anything but a pass or a skip.
red_ci_jobs() {
  gh api --paginate --slurp "repos/$REPO/commits/$1/check-runs?per_page=100&filter=all" | jq -r '
    [.[].check_runs[] | select(.app.slug == "github-actions")] as $runs
    | [$runs[] | select(.name == "ci") | .check_suite.id] as $ci
    | [$runs[] | select(.check_suite.id | IN($ci[]))
       | select(.conclusion | IN("success", "skipped", "neutral", null) | not) | .name]
    | unique | .[]'
}

# health_runs_each — succeeds when main-health.yml runs every red job on stdin.
# A job not named here answers no, and so do deterministic-gates, backend-lint
# (strict) and fe-quality: they also judge the diff, which is empty on main.
health_runs_each() {
  local job status=1
  while IFS= read -r job; do
    case "$job" in
    # What ci's verdict does not wait for, and the verdict itself.
    "" | ci | govulncheck | "sonarcloud ("* | "live-boot ("* | *" (advisory)") ;;
    "integration-build / "* | "integration / "* | "uat (AC screens "*) status=0 ;;
    "frontend / fe-unit ("* | "frontend / fe-bundle ("* | "frontend / frontend ("*) status=0 ;;
    "backend-lint (baseline-"*) status=0 ;;
    *) return 1 ;;
    esac
  done
  return "$status"
}

# health_answers <pull request> — succeeds when this green run measured the merge
# and ran every job that failed on it. A failed read is counted and answers no.
health_answers() {
  local shas status red
  if ! shas="$(gh api "repos/$REPO/pulls/$1" --jq 'select(.merged) | "\(.merge_commit_sha) \(.head.sha)"')"; then
    echo "could not read the merge commit of #$1" >&2
    unreported=1
    return 1
  fi
  [[ -n "$shas" ]] || return 1
  if ! status="$(gh api "repos/$REPO/compare/${shas% *}...$GITHUB_SHA?per_page=1" --jq .status)"; then
    echo "could not read whether $GITHUB_SHA contains ${shas% *}" >&2
    unreported=1
    return 1
  fi
  [[ "$status" = "ahead" || "$status" = "identical" ]] || return 1
  if ! red="$(red_ci_jobs "${shas#* }")"; then
    echo "could not read which ci jobs failed on #$1" >&2
    unreported=1
    return 1
  fi
  health_runs_each <<<"$red"
}

# resolve_red_merges — close each red-merge issue this green run answers.
resolve_red_merges() {
  local number title lane pr
  while IFS=$'\t' read -r number title; do
    pr="${title##*#}"
    lane="${title#*\`}"
    lane="${lane%%\`*}"
    [[ "$pr" =~ ^[0-9]+$ && "$title" == "$(merge_red_title "$lane" "$pr")" ]] || continue
    if health_answers "$pr"; then
      close_green "$number" "The health check passed on $GITHUB_SHA, which contains the merge of #$pr, and it runs every job that failed there."
    fi
  done < <(jq -r '.[] | [.number, .title] | @tsv' "$open_issues")
}

# Each report is attempted independently. Under `set -e` a bare call would abort
# the script, so a single `gh` hiccup on the first finding would silently suppress
# every later one — and a lane whose job is "say what is broken" must not report
# one failure and swallow two. Failures accumulate and surface at the end instead.
unreported=0

if [[ "${VULN_RESULT:-}" = "failure" ]]; then
  report "govulncheck reports a vulnerability reachable from main" "priority: critical,area: platform,security" \
"\`make vuln\` failed on the scheduled run of \`main\`: $RUN_URL

This is the finding a pull-request scan cannot produce. govulncheck answers
against a vulnerability database that changes daily, so a per-PR run proves the
tree was clean **the day it merged** — not today. A vulnerability disclosed after
a merge is only ever found by this lane.

govulncheck reports **reachability**, not mere presence: the affected code is on a
path this module actually calls. That is a stronger signal than a Dependabot
alert on the same package, and it is worth acting on rather than deferring.

Reproduce locally with \`make vuln\`."\
    || unreported=1
elif [[ "${VULN_RESULT:-}" = "success" ]]; then
  resolve "govulncheck reports a vulnerability reachable from main"
fi

# `high` where its siblings are `critical`, and the difference is not a lane's
# importance but who it stops. The taxonomy's honest test for `critical` is
# "does this stop somebody else from working", and `main`'s required-status-check
# ruleset names exactly ONE context: `ci`. A red lane inside `ci` is inherited by
# every open pull request; a red SonarCloud verdict is inherited by nobody,
# because `SonarCloud Code Analysis` is deliberately not required. That is the
# same asymmetry this arm exists to compensate for — nothing is blocked, so
# nothing prompts anyone to look, so the issue is the only signal.
if [[ "${GATE_RESULT:-}" = "failure" ]]; then
  report "SonarCloud quality gate is not green on main" "priority: high,area: ci-tests,bug" \
"The quality gate on \`main\` read \`${GATE_STATUS:-unknown}\` on the scheduled
run: $RUN_URL

\`SonarCloud Code Analysis\` is deliberately **not** a required pull-request check
— that was traded for merge speed during heavy development, to be re-required
once there are production releases. The trade only holds while someone still
reads the gate, so this job reads it and files here when it goes red.

A \`NONE\` status is reported as a failure on purpose: it means no analysis is
attached to \`main\` at all, which looks identical to green on every dashboard.

On \`ERROR\` or \`WARN\`, the \`quality-gate\` job log of the run above prints the
failing conditions and the security and reliability findings behind them, or a
warning where the findings could not be listed."\
    || unreported=1
elif [[ "${GATE_RESULT:-}" = "success" ]]; then
  resolve "SonarCloud quality gate is not green on main"
fi

# Two findings again, and the same reason as the perf arm: the job result alone
# cannot tell "Renovate has stopped" from "the tracker read failed". Filing the
# first for the second sends somebody to reinstall a GitHub App that was working
# the whole time. RENOVATE_OUTCOME is set by the script only once it has an
# answer in hand, so only a MEASURED silence is reported as one.
if [[ "${RENOVATE_RESULT:-}" = "failure" ]] && [[ "${RENOVATE_OUTCOME:-}" != "quiet" ]]; then
  report "the Renovate liveness check could not run" "priority: normal,area: ci-tests,bug" \
"\`check-renovate-liveness.sh\` failed on the scheduled run WITHOUT reaching a
verdict: $RUN_URL

Renovate is not known to have stopped, and it is not known to be running — the
check did not get far enough to say. The step separates the two outcomes
precisely so this issue does not send somebody reinstalling an app that was
working.

Reproduce with \`GH_TOKEN=\$(gh auth token) REPO=$REPO ./scripts/check-renovate-liveness.sh\`."\
    || unreported=1
elif [[ "${RENOVATE_RESULT:-}" = "success" ]] || [[ "${RENOVATE_OUTCOME:-}" = "quiet" ]]; then
  # A MEASURED SILENCE IS PROOF THE CHECK RAN, which is all this title claims —
  # so it retracts here as well as on a pass, and the arm below files the
  # silence under its own title.
  resolve "the Renovate liveness check could not run"
fi

# Two measured verdicts, two titles, because they send somebody to different
# places: a stopped bot is a Mend account or installation question, a stalled
# one is a question about the PRs it already opened. Each retracts the other.
if [[ "${RENOVATE_OUTCOME:-}" = "quiet" ]] && [[ "${RENOVATE_STATUS:-}" = "STALLED" ]]; then
  resolve "Renovate has stopped running against main"
  report "Renovate is running but opens no pull requests" "priority: high,area: ci-tests,bug" \
"The liveness check read \`STALLED\` on the scheduled run: $RUN_URL

Renovate runs and rewrites its dashboard, but has opened no pull request within
the budget while updates wait under **Rate-Limited** on it. Its open PRs fill
\`prConcurrentLimit\` and none of them can merge, so nothing new is raised —
\`lockFileMaintenance\` included, which is the only mechanism that adopts a fix
for a lockfile-only transitive advisory.

Find out why the open Renovate PRs cannot merge. A status check stuck at pending
is the usual cause; \`renovate/stability-days\` never passes for an update with
no release date unless \`minimumReleaseAgeBehaviour\` lets it through. A major
never automerges and holds its slot until somebody closes or takes it."\
    || unreported=1
elif [[ "${RENOVATE_OUTCOME:-}" = "quiet" ]]; then
  resolve "Renovate is running but opens no pull requests"
  report "Renovate has stopped running against main" "priority: high,area: ci-tests,bug" \
"The liveness check read \`${RENOVATE_STATUS:-unknown}\` on the scheduled run:
$RUN_URL

Renovate is the **only** mechanism that adopts a fix for a lockfile-only
transitive advisory. \`vulnerabilityAlerts\` cannot raise a package that has no
manifest range, so \`lockFileMaintenance\` is what closes one — and renovate.json
argues that at length. While the bot is quiet that mechanism is gone, and
nothing else in this repository will say so: no lane reddens and no pull request
is blocked.

\`QUIET\` means it ran once and has not acted since. \`NO_DASHBOARD\` means no
dashboard issue exists: first check that \`dependencyDashboard\` is not switched
off in \`renovate.json\`, since that alone removes it. Otherwise, read the job
history on the Mend portal (developer.mend.io) before anything on GitHub: jobs
finishing with nothing here means the account is in Silent mode, no jobs means
an installation problem. A bad \`renovate.json\` files a config-warning issue
rather than going silent.

The job log names the last act it could find and its date."\
    || unreported=1
elif [[ "${RENOVATE_RESULT:-}" = "success" ]]; then
  resolve "Renovate has stopped running against main"
  resolve "Renovate is running but opens no pull requests"
fi

# One reporter for both PERF tiers, so one tier cannot drift from the other in
# what it files. The arguments are the tier's name as its issue titles carry it
# ("" for SMB, whose titles predate the second tier), its job result and step
# outcome, the command it ran, the seed it times out in, what a breach means at
# that tier, and what happens to its numbers.
#
# Two findings, not one, because the job result cannot tell them apart: a failed
# checkout, a cold cache, a refused database or a hung seed all arrive here as
# `failure`. Filing "a budget is breaching" for those sends somebody bisecting a
# regression that never happened — which is the failure this whole lane keeps
# learning about. The outcome is set by the step from the harness's own breach
# message, so only a MEASURED breach is reported as one.
perf_report() {
  local tier="$1" result="$2" outcome="$3" cmd="$4" seed="$5" meaning="$6" record="$7"
  # A measure-only dispatch runs with the gate off, so its `ok` is no verdict
  # on the budget and its failures are not the weekly lane's: it must neither
  # open nor close a perf issue.
  if [[ "${PERF_MEASURE_ONLY:-}" = "true" ]]; then
    return
  fi
  local cannot="the weekly PERF-3/PERF-7 run${tier:+ on the $tier tier} could not complete"
  local breaching="a PERF-3/PERF-7 budget is breaching on main${tier:+ ($tier tier)}"

  if [[ "$result" = "failure" ]] && [[ "$outcome" != "breach" ]]; then
    report "$cannot" "priority: normal,area: ci-tests,bug" \
"\`$cmd\` failed on the weekly run of \`main\` WITHOUT
reaching a budget verdict: $RUN_URL

No budget is known to be breaching, and none is known to hold — the lane did not
get far enough to say. The step separates the two outcomes precisely so this
issue does not claim a regression that was never measured.

Likely causes, in the order they occur: the runner could not reach the Postgres
service, \`bench_db\` could not create \`margince_bench\`, or the $seed
outran \`go test\`'s budget (which would have printed a goroutine dump — if
the job was killed first, the runner was slower than the budget assumes
and the two timeouts need re-deriving, not raising).

Reproduce with \`make db-up && make bench-perf-check${tier:+ BENCH_PERF_CHECK_TIER=mid_market}\`. No record reached the
tree: this run measured nothing to propose."\
      || unreported=1
  elif [[ "$result" = "success" ]] || [[ "$outcome" = "breach" ]]; then
    # A MEASURED BREACH IS PROOF THE LANE RAN, which is the only thing this
    # title claims — so it retracts here as well as on a pass, and the arm below
    # files the breach under its own title.
    resolve "$cannot"
  fi

  if [[ "$outcome" = "breach" ]]; then
    report "$breaching" "priority: normal,area: ci-tests,bug" \
"\`$cmd\` failed on the weekly run of \`main\`: $RUN_URL

$meaning

$record Reproduce with \`make db-up && make bench-perf-check${tier:+ BENCH_PERF_CHECK_TIER=mid_market}\`.

This budget carried no merge gate: PERF-3/PERF-7 left the integration lane
because a mid-market SLO gated on an SMB corpus renders \`inconclusive\`, never
\`within budget\`. So the breach may predate this run by up to a week, and
bisecting is the honest first move rather than assuming the newest commit."\
      || unreported=1
  elif [[ "$result" = "success" ]]; then
    resolve "$breaching"
  fi
}

perf_report "" "${PERF_RESULT:-}" "${PERF_OUTCOME:-}" \
  "make bench-perf BENCH_PERF_TIER=smb" "SMB seed" \
"This alarm runs the SMB tier, and that shapes what the finding means: SMB
is the corpus most installations look like, while the PERF-7 SLO binds at
mid-market. So a breach here is worse than it sounds — the SMALLER corpus is
already over a bound the larger one has to meet. The mid-market tier has its own
finding." \
"The breach is recorded, and the run proposes the record as a pull request. Merge
it only once the breach is understood; until then the published page shows the
last record a maintainer merged."

perf_report "mid-market" "${PERF_MM_RESULT:-}" "${PERF_MM_OUTCOME:-}" \
  "make bench-perf-check BENCH_PERF_CHECK_TIER=mid_market" "mid-market seed" \
"This is the tier the PERF-7 SLO binds at. The budgets are the shared PERF-3 and
PERF-7 ones; five runs on runners read the PERF-3 p95 at 147 to 186 ms against
200 ms, so a breach can be real drift or the spread between runners. Read the
p95 lines in the job log, and rerun once before bisecting." \
"This run records nothing."

# The mobile budget splits the same two ways and for the same reason. Its
# discriminator is the spec's own log line rather than a failure message: the
# spec prints `perfbench [fast-3g/390px]: … p95=…` and THEN asserts, so the line
# is present exactly when a number was measured.
if [[ "${MOBILE_RESULT:-}" = "failure" ]] && [[ "${MOBILE_OUTCOME:-}" != "breach" ]]; then
  report "the weekly MOBILE-AC-2 run could not complete" "priority: normal,area: ci-tests,bug" \
"\`make bench-mobile\` failed on the weekly run of \`main\` WITHOUT reaching a
budget verdict: $RUN_URL

No p95 was measured, so nothing is known about PERF-1's perceived budget either
way. The step separates the two outcomes precisely so this issue does not claim
a regression that was never measured.

Likely causes, in the order they occur: \`pnpm install --frozen-lockfile\` found
the lockfile out of date, \`pnpm build\` failed, the Chromium download failed, or
the preview server on :4317 never came up.

Reproduce with \`make bench-mobile-check\`. No record reached the tree: this
run measured nothing to propose."\
    || unreported=1
elif [[ "${MOBILE_RESULT:-}" = "success" ]] || [[ "${MOBILE_OUTCOME:-}" = "breach" ]]; then
  # Same split, same reason: a measured p95 means the lane completed, whatever
  # the number was.
  resolve "the weekly MOBILE-AC-2 run could not complete"
fi

if [[ "${MOBILE_OUTCOME:-}" = "breach" ]]; then
  report "PERF-1's perceived budget is breaching on main" "priority: normal,area: ci-tests,bug" \
"\`make bench-mobile\` measured a p95 over the 300 ms perceived budget on
the weekly run of \`main\`: $RUN_URL

The measured number is in the job log, on the \`perfbench [fast-3g/390px]\` line.
Read it before bisecting: this is a THROTTLED measurement (Fast-3G, 390px), and
it is the harder of the two conditions on purpose — a budget that holds here
holds on a fast link by construction, so a breach here is not yet a breach a
user meets.

Runner contention is the alternative explanation and is worth ruling out first,
because it is what took this budget off the acceptance lane: that assertion was
a single unthrottled wall-clock sample sitting at 1027 ms against 1000 ms, and
it measured the machine. This lane runs 20 samples against 4.6x headroom, so
contention should not reach it — if it does, the honest answer is to take the
lane out again rather than to widen the budget it exists to hold.

The breach is recorded, and the run proposes the record as a pull request. Merge
it only once the breach is understood; until then the published page shows the
last record a maintainer merged."\
    || unreported=1
elif [[ "${MOBILE_RESULT:-}" = "success" ]]; then
  resolve "PERF-1's perceived budget is breaching on main"
fi

if [[ "${CLOCK_RESULT:-}" = "failure" ]]; then
  report "the frontend suite's verdict depends on the calendar" "priority: normal,area: ci-tests,bug" \
"\`make fe-clock-drift\` failed on the scheduled run of \`main\`: $RUN_URL

The suite passes today and fails 200 days from now, which means at least one test
asserts against a fixture date the component compares to \`now\`. It will start
failing on its own, on a commit that touches nothing near it — that is #1977, and
it hid on \`main\` for a month, because the change classifier skips the frontend
jobs for a commit touching no frontend path and a skipped required check is the
same colour as a passing one.

Fix it at the fixture, not at the clock. Pin the clock for the file
(\`vi.setSystemTime\` in \`beforeEach\`, as \`connected-agents.test.tsx\` does) so the
test asserts the state its fixture describes — or move the fixture date far enough
out that it says \"effectively never\" and means it. A per-case stub is the third
copy of a guard the file wants once.

Reproduce locally with \`make fe-clock-drift\`, and read the failures as claims
about the fixtures rather than about the components."\
    || unreported=1
elif [[ "${CLOCK_RESULT:-}" = "success" ]]; then
  resolve "the frontend suite's verdict depends on the calendar"
fi

# Split two ways like the growth arms below: BACKEND_CLOCK_OUTCOME is "calendar"
# only when the suites failed with the shift proven still in force. A runner
# lost during a slice fails the job with no verdict about the tree.
if [[ "${BACKEND_CLOCK_RESULT:-}" = "failure" ]] && [[ "${BACKEND_CLOCK_OUTCOME:-}" != "calendar" ]]; then
  report "the backend clock-drift lane could not complete" "priority: normal,area: ci-tests,bug" \
"\`make backend-clock-drift\` failed on the scheduled run of \`main\` WITHOUT reaching a
verdict about the tree: $RUN_URL

No backend test is known to depend on the calendar, and none is known not to. The
\`backend clock drift (main, +200 days)\` job names each slice that gave no verdict.
That slice's own job says how it stopped: a lost runner's job ends as cancelled at
its time limit, and the end of its step log shows a slice over its shifted-clock
budget or \`scripts/clock-drift-host.sh\` finding the shift no
longer in force.

Reproduce the suites locally with \`BACKEND_CLOCK_SKEW=database:200 make backend-clock-drift\`."\
    || unreported=1
elif [[ "${BACKEND_CLOCK_RESULT:-}" = "success" ]] || [[ "${BACKEND_CLOCK_OUTCOME:-}" = "calendar" ]]; then
  resolve "the backend clock-drift lane could not complete"
fi

if [[ "${BACKEND_CLOCK_OUTCOME:-}" = "calendar" ]]; then
  report "the backend suite's verdict depends on the calendar" "priority: normal,area: ci-tests,bug" \
"\`make backend-clock-drift\` failed on the scheduled run of \`main\` at +200 days: $RUN_URL

The suite passes today and fails 200 days from now, so at least one test asserts
against an instant something compares to \`now\` to decide a state. It will start
failing on its own, on a commit that touches nothing near it — the confirmed
instance was a task seeded seven days out, asserted to group as \`later\`, coming
back \`this_week\` on a Thursday.

READ THE FAILURES BEFORE FIXING THEM, because this lane has two failure modes and
they are not the same finding:

- A fixture whose claim depends on the day. Fix it at the fixture: assert the
  thing no calendar can move (overdue or not, rather than which bucket), or take
  the base instant from \`clocktest.Now(t)\` so the offset reaches it.
- The lane's own. If the clock did not actually move, or a time service
  re-synced mid-run, \`scripts/clock-drift-host.sh\` says so and the run is void
  rather than a finding about the tree. A red that blames the tree for the lane
  is what teaches a reader to ignore a scheduled lane, so rule this out first.

Reproduce locally with \`BACKEND_CLOCK_SKEW=database:200 make backend-clock-drift\`.
Read a green from it as weaker than this lane's: \`CURRENT_TIMESTAMP\` and
stored column \`DEFAULT\`s keep the real date under that applier."\
    || unreported=1
elif [[ "${BACKEND_CLOCK_RESULT:-}" = "success" ]]; then
  resolve "the backend suite's verdict depends on the calendar"
fi

if [[ "${ROLE_SWEEP_RESULT:-}" = "failure" ]]; then
  report "the MCP role sweep failed on main" "priority: high,area: agents-mcp,bug" \
"\`make test-roles\` failed on the scheduled run of \`main\`: $RUN_URL

The job failed, which is one of two findings. If a step before the sweep failed
(the database, the build), the sweep never ran and the matrix says nothing. If
the sweep failed, a role's cell, a tool's checks, or a cell no gate decides no
longer equals \`docs/reference/mcp-tool-roles/\` or
\`backend/internal/modules/agents/toolchecks/\`. tools/list reads that table,
so an agent may be offered a tool its user is refused, or not offered one it may use.

Treat it as a red \`main\`: claim it with a \`claim: main-red\` pull request first.
Read the failing lines, then follow docs/how-to/prove-a-tool-in-the-role-matrix.md."\
    || unreported=1
elif [[ "${ROLE_SWEEP_RESULT:-}" = "success" ]]; then
  resolve "the MCP role sweep failed on main"
fi

# Split two ways for the reason the PERF arms give: GROWTH_OUTCOME is "breach"
# only when the bench printed its own breach line, so a lane that never measured
# is never reported as a slow Home.
if [[ "${GROWTH_RESULT:-}" = "failure" ]] && [[ "${GROWTH_OUTCOME:-}" != "breach" ]]; then
  report "the nightly Home growth bench could not complete" "priority: normal,area: ci-tests,bug" \
"\`make bench-growth\` failed on the nightly run of \`main\` WITHOUT reaching a
budget verdict: $RUN_URL

No Home budget is known to be breaching, and none is known to hold. Read the log
for the first failure: the database, the seed, a Home read that answered an
error, or the \`go test\` timeout.

Reproduce with \`make db-up && make bench-growth MARGINCE_BENCH_GROWTH_STEPS=4\`."\
    || unreported=1
elif [[ "${GROWTH_RESULT:-}" = "success" ]] || [[ "${GROWTH_OUTCOME:-}" = "breach" ]]; then
  resolve "the nightly Home growth bench could not complete"
fi

if [[ "${GROWTH_OUTCOME:-}" = "breach" ]]; then
  report "a Home growth budget is breaching on main" "priority: normal,area: ci-tests,bug" \
"\`make bench-growth\` measured a broken budget on the nightly run of \`main\`: $RUN_URL

The lines after \`home-growth: breach\` in the log name each one: a read predicted
to reach 10 s within the horizon, a cold read already over it, a warm read's
database time, the memory a connection holds, or the Home cache's hit rate on
repeat opens. The \`home-growth: fit\` lines show how each read grows per year.

Reproduce with \`make db-up && make bench-growth MARGINCE_BENCH_GROWTH_STEPS=4\`."\
    || unreported=1
elif [[ "${GROWTH_RESULT:-}" = "success" ]]; then
  resolve "a Home growth budget is breaching on main"
fi

# Split two ways like the growth arms: PLANS_OUTCOME is "breach" only when a
# test ran and failed, so a lane that never reached a test is never reported as
# a read that broke.
if [[ "${PLANS_RESULT:-}" = "failure" ]] && [[ "${PLANS_OUTCOME:-}" != "breach" ]]; then
  report "the nightly read-plan bench could not complete" "priority: normal,area: ci-tests,bug" \
"\`make bench-plans\` failed on the nightly run of \`main\` WITHOUT a test failing: $RUN_URL

No read is known to pass its bound at volume, and none is known to hold it. Read
the log for the first failure: the database, the build, or the \`go test\` timeout.

Reproduce with \`make db-up && make bench-plans\`."\
    || unreported=1
elif [[ "${PLANS_RESULT:-}" = "success" ]] || [[ "${PLANS_OUTCOME:-}" = "breach" ]]; then
  resolve "the nightly read-plan bench could not complete"
fi

if [[ "${PLANS_OUTCOME:-}" = "breach" ]]; then
  report "a read-plan test fails at volume on main" "priority: normal,area: ci-tests,bug" \
"\`make bench-plans\` failed a test on the nightly run of \`main\`: $RUN_URL

Each \`--- FAIL\` line names the test, and the line before it says why. A message
about rows, buffers or a scan means the plan Postgres picks on a seed the size of
a real installation reads past the bound. The test's twin in the integration
lane holds the same bound on a small seed, so a green twin means the planner
takes another path only at volume. A message from the seed or the database means
the test never reached its read.

Reproduce with \`make db-up && make bench-plans\`."\
    || unreported=1
elif [[ "${PLANS_RESULT:-}" = "success" ]]; then
  resolve "a read-plan test fails at volume on main"
fi

if [[ "${STORIES_RESULT:-}" = "failure" ]]; then
  report "a story does not render clean on main" "priority: normal,area: ci-tests,bug" \
"\`make fe-uat ARGS=--all-stories\`, split into shards, failed on the scheduled run of \`main\`: $RUN_URL

On a branch, \`make fe-uat\` renders only the stories the diff reaches, so a story
that fails on \`main\` stays hidden until some change reaches it, and then reads
as that change's fault. The job \`every story renders (main)\` lists each failing story
and its errors. Each shard's \`fe-uat-shard-<i>\` artifact holds its manifest and the
capture of each failing story.

A shard with no manifest failed before it could write one, or its 40-minute limit
stopped it. The install, the app build, the Chromium download, the Storybook build,
the browser start and a crash mid-render all end that way. Its step log names which.

Reproduce one shard locally with \`make fe-uat ARGS='--all-stories --shard <i>/<n>'\`."\
    || unreported=1
elif [[ "${STORIES_RESULT:-}" = "success" ]]; then
  resolve "a story does not render clean on main"
fi

if [[ "${SECONDARY_RESULT:-}" = "failure" ]]; then
  report "a smoke flow fails in WebKit or Firefox on main" "priority: normal,area: ci-tests,bug" \
"\`make e2e-secondary\` failed on the scheduled run of \`main\`: $RUN_URL

Pull requests run the end-to-end lane in Chromium only, so a flow that breaks in
WebKit or Firefox shows up here the day after the merge. The run's
\`secondary-browsers-failures\` artifact holds the screenshot of each failing
test. The failing test's name says which flow broke, and the project in front of
it (\`webkit\` or \`firefox\`) says which engine.

No artifact means the lane failed before a test ran: the install of the browsers
or their system libraries, or the app build. The step log names which.

Reproduce locally with \`cd frontend && pnpm exec playwright install webkit firefox\`,
then \`make e2e-secondary\`."\
    || unreported=1
elif [[ "${SECONDARY_RESULT:-}" = "success" ]]; then
  resolve "a smoke flow fails in WebKit or Firefox on main"
fi

if [[ "${TREND_RESULT:-}" = "failure" ]]; then
  report "the weekly slop trend could not run" "priority: low,area: ci-tests,bug" \
"\`make slop-trend\` failed on the scheduled run: $RUN_URL

The trend is a report, so it fails only when it cannot measure: craft did not
download, the frontend packages did not install, the TypeScript compiler was not
found, or a \`craft stats\` run read under 10,000 files. The step log names which.
Until it runs again, nothing records whether the old comments are improving.

Reproduce locally with \`make slop-trend\`."\
    || unreported=1
elif [[ "${TREND_RESULT:-}" = "success" ]]; then
  resolve "the weekly slop trend could not run"
fi

if [[ "${CACHE_RESULT:-}" = "failure" ]]; then
  report "the Actions build-cache reaper is failing" "priority: normal,area: ci-tests,bug" \
"\`scripts/reap-build-caches.sh\` failed on the scheduled run: $RUN_URL

This one degrades quietly, which is why it is filed rather than left as a red
run. A repository gets 10 GB of Actions cache and one push to \`main\` writes
about 5 GB of Go build cache, so without the reaper the quota fills and GitHub
evicts least-recently-used — which reaches \`node-cache\`, \`gate-binaries\` and
\`setup-go\` first, because each is read once per run while a build cache is read
by every Go job. Nothing breaks; the cheap caches are evicted by the expensive
ones and several lanes just get slower, with no failure to point at.

The reaper is written to refuse rather than guess, so the likely cause is a
deliberate change it cannot interpret: the cache key shape moved. If
\`.github/actions/go-build-cache\` no longer ends its key with a commit sha, or
the \`go-build-\` prefix changed, teach the script the new shape —
\`scripts/test-reap-build-caches.sh\` covers both refusals.

Inspect without deleting anything: \`DRY_RUN=1 scripts/reap-build-caches.sh\`."\
    || unreported=1
elif [[ "${CACHE_RESULT:-}" = "success" ]]; then
  resolve "the Actions build-cache reaper is failing"
fi

# --- main-health.yml -----------------------------------------------------------
#
# The two arms below are filed by the two-hourly health check rather than the daily
# lane, and they are the ones that carry a SUSPECT RANGE. That is the whole reason
# that workflow exists: a merge can land over a red `ci` here (a repository-role
# bypass is deliberate), so the question is never "how do we stop it" but "how
# quickly does somebody learn, and whose commit was it". Naming the window is what
# turns a red lane on an unrelated pull request into a fixable finding.
#
# MAIN_SUSPECTS is an over-approximation — every commit since the health check was
# last green. Printed as-is rather than narrowed: a guessed culprit sends the wrong
# contact looking, which is worse than a dozen candidates and a failing test name.

if [[ "${MAIN_GATES_RESULT:-}" = "failure" ]]; then
  report "main is red: the backend gate fails on the tip" "priority: critical,area: ci-tests,bug" \
"\`make check-backend\` failed against \`main\` on the two-hourly health check:
$RUN_URL

This is the no-database half of the merge gate, re-run unconditionally. That
matters: the classifier that makes a pull request cheap is exactly what let a
docs-only commit report green over a broken tree, so \`main\`'s last-known-green
is not evidence \`main\` is green.

${MAIN_SUSPECTS:-_no suspect range was computed for this run._}

Reproduce locally on \`main\` with \`make check-backend\`."\
    || unreported=1
elif [[ "${MAIN_GATES_RESULT:-}" = "success" ]]; then
  resolve "main is red: the backend gate fails on the tip"
fi

if [[ "${MAIN_INTEGRATION_RESULT:-}" = "failure" ]]; then
  report "main is red: the integration lane fails on the tip" "priority: critical,area: ci-tests,bug" \
"The real-Postgres lane failed against \`main\` on the two-hourly health check:
$RUN_URL

Every schema fitness gate lives in this lane and nowhere else — an unratified
DELETE trigger on a sweep target, a foreign key with no visibility decision — and
that family is what has broken \`main\` repeatedly. The failing test names which
one; the run above has the shard log.

${MAIN_SUSPECTS:-_no suspect range was computed for this run._}

Reproduce locally with \`make db-up && make test-integration\` on \`main\`. Until
this is fixed, every other pull request inherits the failure through its merge
commit and reads as red for a reason its author did not cause."\
    || unreported=1
elif [[ "${MAIN_INTEGRATION_RESULT:-}" = "success" ]]; then
  resolve "main is red: the integration lane fails on the tip"
fi

if [[ "${MAIN_FRONTEND_RESULT:-}" = "failure" ]]; then
  report "main is red: the frontend lane fails on the tip" "priority: critical,area: ci-tests,bug" \
"The SPA lane (biome + vitest + tsc + build) failed against \`main\` on the
two-hourly health check: $RUN_URL

The frontend was the one area this health check never asked about. It matters
more here than the count of lanes suggests: the change classifier skips the
frontend jobs for a commit touching no frontend path, and a skipped required
check is the same colour as a passing one — so a red SPA on the tip used to wait
for whoever's pull request happened to touch \`frontend/\` next.

This lane is also what produces main's frontend coverage report, so while it is
red main's SonarCloud analysis is not refreshed at all. That is deliberate — a
scan without the lcov publishes every TypeScript line as uncovered, which is a
worse answer than a stale one — but it means the quality gate's reading for
\`main\` is frozen until this is fixed.

${MAIN_SUSPECTS:-_no suspect range was computed for this run._}

Reproduce locally with the leg the run above names — \`make fe-quality\`,
\`make fe-unit FE_COVERAGE=1 CHECK_FULL=1\` or \`make fe-bundle\`. Not \`make check-fe\`: it
runs neither the Storybook build nor the coverage report, so it can pass over a
red \`fe-bundle\` or a broken lcov and send you looking for a failure that is
not there."\
    || unreported=1
elif [[ "${MAIN_FRONTEND_RESULT:-}" = "success" ]]; then
  resolve "main is red: the frontend lane fails on the tip"
fi

if [[ "${MAIN_UAT_RESULT:-}" = "failure" ]]; then
  report "main is red: the screen-acceptance UAT fails on the tip" "priority: critical,area: ci-tests,bug" \
"The UAT lane (AC screens + axe WCAG 2.2 AA + the 390px sweep, against the built
app over the seed mock) failed against \`main\` on the two-hourly health check:
$RUN_URL

This lane is the one that answers whether the screens actually RENDER. The SPA
lane above it can be green over a tree whose pages throw at runtime: biome, tsc
and vitest all pass on code that builds and never mounts.

On a pull request this lane is gated on the change classifier and runs only for a
diff touching \`frontend/\`, which is right there and wrong on the tip — a broken
screen used to wait for whoever's pull request happened to touch the frontend
next, and then went red on their unrelated change. Here it runs unconditionally,
which is the whole point of asking on \`main\`.

${MAIN_SUSPECTS:-_no suspect range was computed for this run._}

Reproduce locally with \`make frontend-e2e\`. It builds the app, serves the
preview and drives Playwright against the seed mock, so it needs no database and
no running stack — but it does need the browser: \`pnpm exec playwright install
--with-deps chromium\` once."\
    || unreported=1
elif [[ "${MAIN_UAT_RESULT:-}" = "success" ]]; then
  resolve "main is red: the screen-acceptance UAT fails on the tip"
fi

# `high` where its siblings are `critical`, and the difference is not a lane's
# importance but who it stops. The taxonomy's honest test for `critical` is
# "does this stop somebody else from working", and `main`'s required-status-check
# ruleset names exactly ONE context: `ci`. A red lane inside `ci` is inherited by
# every open pull request; a red SonarCloud verdict is inherited by nobody,
# because `SonarCloud Code Analysis` is deliberately not required. That is the
# same asymmetry this arm exists to compensate for — nothing is blocked, so
# nothing prompts anyone to look, so the issue is the only signal.
if [[ "${MAIN_SONAR_RESULT:-}" = "failure" ]]; then
  report "main's SonarCloud analysis was not published" "priority: high,area: ci-tests,bug" \
"The \`sonarcloud (main)\` job failed on the two-hourly health check, with every
lane it depends on green: $RUN_URL

This one is filed because it is the failure that hides itself. A stored analysis
does not go missing when a publish fails — it keeps answering with the last one,
so \`main\`'s dashboard and the nightly quality-gate job both go on reporting a
verdict for a tree that has moved on. Nothing else in this repository would say
so.

The job publishes only with all three coverage reports in hand
(\`backend/coverage.out\`, \`backend/coverage-extensions.out\`,
\`frontend/coverage/lcov.info\`), because the scanner's Zero Coverage Sensor
scores every line it holds no report for as UNCOVERED — a partial scan does not
decline to answer, it publishes zeros. So the likely cause is an artifact a green
producer did not upload rather than anything about the scan itself, and the
failing step names which download it was.

READ THE RANGE BELOW MORE WEAKLY THAN THE OTHER ARMS' — this is the one lane
that fails for reasons no commit caused. The scanner download's signature check
fetches a public keyserver, and when that stopped answering the step sat silent
until a timeout killed it (margince/margince#2543; the step now caps at eight
minutes, so a hang is fast and legible rather than a 30-minute silent burn — but
it still arrives here as a failure). A network outage attributed to somebody's
commit is a false accusation generated automatically, which is worse than no
report at all. Check whether the failing step is the scan itself or one of the
three artifact downloads BEFORE reading these commits as suspects.

${MAIN_SUSPECTS:-_no suspect range was computed for this run._}

Until it is fixed, treat the quality gate's reading for \`main\` as stale rather
than as a verdict."\
    || unreported=1
elif [[ "${MAIN_SONAR_RESULT:-}" = "success" ]]; then
  resolve "main's SonarCloud analysis was not published"
fi

# A skipped or cancelled lane is no verdict, so each one must have passed.
if [[ "${MAIN_GATES_RESULT:-}" = "success" && "${MAIN_INTEGRATION_RESULT:-}" = "success" &&
  "${MAIN_FRONTEND_RESULT:-}" = "success" && "${MAIN_UAT_RESULT:-}" = "success" &&
  "${MAIN_SONAR_RESULT:-}" = "success" ]]; then
  resolve_red_merges
fi

# The model lane, same two-findings shape and for the same reason. A missing
# CLI, a stack that will not boot, a seed that fails, or a credential the MCP
# endpoint rejects all arrive as `failure` — and "the assistant is answering
# wrongly" is the one conclusion none of them support. LLM_OUTCOME and
# LLM_DRIVEN come from scripts/e2e-llm-shard-outcome.sh: `ok` and
# `scenario-failed` only once every scenario has a fresh verdict, `cut-off` when
# some case was driven and not all, `lane-failed` when none was.
#
# A CUT-OFF IS ITS OWN FINDING. The lane did drive scenarios, so "could not run"
# would be false, and a job the runner stopped ends `cancelled`, which no other
# arm reads. It publishes nothing, so the issue is the only trace it leaves.
if [[ "${LLM_OUTCOME:-}" = "cut-off" ]] || [[ "${LLM_RESULT:-}" = "cancelled" ]]; then
  report "the model-driven use cases were cut off" "priority: normal,area: ci-tests,bug" \
"A dispatched run of \`make e2e-llm\` on \`main\` stopped before every scenario
had a verdict: $RUN_URL

It drove ${LLM_DRIVEN:-an unknown number of} cases before it stopped. A shard
ran out of its time limit, the runner stopped it, or the sweep failed after it
started. The cases it did drive are in the shard's transcripts, kept 30 days;
the run published no verdict and opened no pull request, because a half result
must not replace a whole one.

Read the shard's sweep log first. A subscription limit makes the sweep wait,
and waits that add up past the step's limit look like this; a crash names its
step. If a shard is simply too long, raise the shard count in
\`e2e/llm/shards.py plan\` in the workflow."\
    || unreported=1
elif [[ "${LLM_RESULT:-}" = "failure" ]] && [[ "${LLM_OUTCOME:-}" != "scenario-failed" ]]; then
  report "the model-driven use cases could not run" "priority: normal,area: ci-tests,bug" \
"\`make e2e-llm\` failed on a dispatched run of \`main\` WITHOUT driving the
scenarios: $RUN_URL

No scenario is known to be failing, and none is known to pass — the lane did not
get far enough to say. Nothing here is evidence about the product.

Likely causes, in the order they occur: the credential is unset or rejected,
the Claude CLI failed to install, the dev stack did not boot, or the fixture
seed could not write. The last one is loud by design — \`create_or_die\` prints
the server's response and stops — so the job log names it directly.

One cause deserves naming because it cost a day the first time: a passport
minted before a database rebuild is destroyed by it, and the assistant then
reaches an MCP server it cannot authenticate to. That reads downstream as a
model that chose to call nothing. \`mint_passport\` now probes /mcp and stops if
it cannot connect, so this failure should arrive here as a lane failure rather
than as six scenarios of apparently bad answers.

Reproduce locally with \`MARGINCE_E2E_LLM=1 make e2e-llm\`."\
    || unreported=1
elif [[ "${LLM_RESULT:-}" = "success" ]] || [[ "${LLM_OUTCOME:-}" = "scenario-failed" ]]; then
  # A scenario that drove and failed proves the lane RAN, so "could not run"
  # is no longer true and the arm below owns what is.
  resolve "the model-driven use cases could not run"
fi
if [[ "${LLM_RESULT:-}" = "success" ]] || [[ "${LLM_OUTCOME:-}" = "scenario-failed" ]]; then
  resolve "the model-driven use cases were cut off"
fi

if [[ "${LLM_OUTCOME:-}" = "scenario-failed" ]]; then
  report "a use case is failing when driven by a real model" "priority: normal,area: ci-tests,bug" \
"\`make e2e-llm\` drove every use case on \`main\` and at least one did not
reach its pass rate: $RUN_URL

**Read the transcripts before treating this as a regression.** They are attached
to the run as \`e2e-llm-transcripts-<shard>\` and kept 30 days. The verdict line says
which scenario failed; only the transcript says what the assistant actually did,
and the difference between those two has been the whole value of this lane.

Each scenario runs three times and passes at two, so a single bad run is not
this issue — it takes two. What that buys is that a real failure here is a
behaviour, not a coin flip.

Three things this is NOT, each of which has looked like a regression before:

- a checker whose pattern is too narrow (case 6 once demanded \"September\"
  spelled out while every run correctly wrote \"18 Sep 2025\"),
- an assertion that forbids something correct (the same case once forbade
  QUOTING a record it should quote),
- a harness fault that leaves the assistant with no tools at all.

There is no standing failure to dismiss this against. Case 6 — asked about past
account-manager changes, the assistant repeating a note's wrong month in its own
voice — was the one, and it was fixed: it passed 3 of 3 on \`claude-opus-5\`.
This job drives \`claude-sonnet-5-5\` over the claude CLI. With the
\`OPENAI_COMPATIBLE_API_KEY\` secret its search ranks by meaning, as a run by
hand does, and it proposes its verdicts as a pull request. Without it, search
ranks by word overlap, the verdicts stay outside the records tree, and this issue
is the only result: re-run the case on a stack by meaning (the how-to's section
2) before calling it a REGRESSION, and read this run's transcript for what
differed.

Nothing else is standing either. Every scenario in this lane is expected to pass,
and this issue means one did not."\
    || unreported=1
elif [[ "${LLM_RESULT:-}" = "success" ]]; then
  resolve "a use case is failing when driven by a real model"
fi

# The records pull requests, one finding per part: each caller of _records.yml
# hands in its own part's result, so a green speed proposal never closes a red
# MCP one. A failed render or proposal fails the call, and means a measurement
# was taken and nobody was asked to publish it.
records_body() {
  local part="$1"
  printf '%s' "A run recorded a measurement, but no pull request proposes it: $RUN_URL

The \`render\` job of \`_records.yml\` renders the pages the record feeds and
uploads a patch; \`propose\` commits it on \`records/$part\` and opens the
pull request. The job log names the step that failed.

If \`render\` failed, no patch exists: fix the generator it names and run the
workflow again. If only \`propose\` failed, the patch is kept on the run as
\`records-$part\` for 30 days. The repository may not let GitHub Actions open
pull requests (Settings, Actions, General); open the pull request from the
patch by hand."
}
if [[ "${SPEED_RECORDS_RESULT:-}" = "failure" ]]; then
  report "the speed records pull request could not be opened" "priority: normal,area: ci-tests,bug" \
    "$(records_body speed)" || unreported=1
elif [[ "${SPEED_RECORDS_PR_RESULT:-}" = "success" ]]; then
  resolve "the speed records pull request could not be opened"
fi
if [[ "${MCP_RECORDS_RESULT:-}" = "failure" ]]; then
  report "the MCP verdicts pull request could not be opened" "priority: normal,area: ci-tests,bug" \
    "$(records_body llm)" || unreported=1
elif [[ "${MCP_RECORDS_PR_RESULT:-}" = "success" ]]; then
  resolve "the MCP verdicts pull request could not be opened"
fi

# --- merge-attest.yml -----------------------------------------------------------
#
# The arm the two above cannot cover. They answer "is main red", and by then the
# breakage has already cost somebody a rebase; this one answers "did what just
# landed have a verdict behind it", at push time, before anyone has paid for it.
#
# One issue per OFFENDING PULL REQUEST rather than per lane, because that is the
# unit somebody can act on — and because a standing "merges are landing unproven"
# issue would collect every case under one title and be closed once, which is how
# a recurring finding becomes a stale one.
#
# The TITLE still leads with what broke. Six of these fired for one outage and a
# reader scanning open issues saw six merges rather than one red tree, because
# the title named the pull request and not the state of main. Keeping the number
# keeps them one-per-merge; leading with the state is what makes the first one
# actionable without opening it.

if [[ "${MERGE_VERDICT_RESULT:-}" = "failure" ]]; then
  # TWO findings, two titles. The judge reports a commit no pull request names
  # BEFORE any verdict exists, so titling that one "against a failing verdict"
  # would describe a check that never ran — and the two are told apart by
  # exactly the thing the title would otherwise name, the pull request number.
  if [[ -n "${MERGE_VERDICT_PR:-}" ]]; then
    merge_title="$(merge_red_title "${MERGE_VERDICT_LANE:-the required check}" "$MERGE_VERDICT_PR")"
  else
    # NOT "main is red": no verdict ever ran, so this says the tree is
    # unverified rather than that it is known bad. The two are different facts
    # and a reader acts on them differently.
    merge_title="A merge landed on main with no pull request behind it"
  fi
  report "$merge_title" "priority: high,area: ci-tests,bug" \
"${MERGE_VERDICT_WHY:-a merge landed on \`main\` whose required check reported an adverse verdict; the run below says which}

Found by the push-time check on \`main\`: $RUN_URL

**This is not about the bypass.** Merging past \`ci\` is a standing decision here
and this alarm says nothing about it — a verdict that was merely ABSENT at merge
time is not reported at all. What is reported is a verdict that came back and was
BAD: the tree now on \`main\` does not pass its own required check, or no pull
request names the commit at all.

**What to do with this issue.** \`main\` is red now, and this issue names the
commit that made it so — roughly two hours earlier than \`main-health\` would,
and without the rebase-and-full-local-lane that ruling out your own diff costs.
Fix forward or revert. If the verdict was wrong rather than the tree, say why and
close it; the record is the point."\
    || unreported=1
fi

if [[ "$unreported" -ne 0 ]]; then
  echo "FAIL: at least one finding could not be filed or retracted — the run above names which, and the tracker does not yet say so" >&2
  exit 1
fi
