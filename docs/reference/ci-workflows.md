<!-- prose:plain -->
# The workflows next to the merge gate

`ci.yml` is the merge gate, and `_lane-integration.yml` / `_lane-frontend.yml` are part of it:
`ci.yml` calls them, and nothing else starts them (see
[Two lanes are called](../explanation/ci-pipeline.md#two-lanes-are-called-not-inlined)). Every other
workflow is outside the gate:

| Workflow | What starts it | Blocks a merge? |
|---|---|---|
| `cla.yml` | `pull_request_target` (`opened`, `reopened`, `synchronize`, `closed`); a PR comment that contains `recheck` or `Contributor License Agreement`; `merge_group` | Yes, for an author outside the Margince team |
| `cache-warm.yml` | `pace.yml` on `main` and `develop`, `main` every three hours, manual dispatch | No |
| `merge-attest.yml` | every push to `main` | No (runs after the merge) |
| `review-coverage.yml` | pull request events, a sent review | No |
| `closing-declaration.yml` | pull request events | No |
| `docs-describing.yml` | pull request events | No |
| `mcp-e2e-stale.yml` | pull request events that touch the MCP catalog or the e2e lane | No |
| `ai-records-stale.yml` | pull request events that touch `backend/`, `config/presets/`, this workflow or `.github/actions/go-build-cache/`; it comments which AI records the change makes stale, and never fails | No |
| `issue-closed.yml` | issue `closed`, a daily check, manual dispatch | No |
| `main-health.yml` | `pace.yml`, `main` every six hours, manual dispatch | No |
| `pace.yml` | every push to `main` or `develop` | No (runs after the merge) |
| `scheduled.yml` | daily and weekly on `main` | No |
| `mcp-sweep.yml` | manual dispatch only | No |
| `_records.yml` | called by `scheduled.yml` and `mcp-sweep.yml` | No |
| `sbom.yml` | manual dispatch only | No |
| `release.yml` | manual dispatch naming a tag | No |
| `release-tag.yml` | `v*` tag push | No (runs on a tag, after every merge) |
| `_release-sbom.yml`, `_release-dist.yml` | called by `release-tag.yml` and `release.yml` | No |

`ci.yml` and `cla.yml` run on `merge_group` too, because the queue asks for each required check again.
`main-health.yml` is the only workflow that publishes the SonarCloud analysis of `main`.

## `cla.yml`

Asks every commit author outside the Margince team to accept [CLA.md](../../CLA.md), and records each
acceptance in a separate signatures repository. Team members and tool accounts are on an allowlist, read
from GitHub on every run, so the check passes for them at once. It runs on `pull_request_target`, because
recording needs a secret a fork run never gets, and so it never checks out the pull request's code. On
`merge_group` its job skips, which passes: each entry passed `cla` before it could join the queue.
`backend/gates/cla_test.go` holds every version of the agreement the workflow names to the one in `CLA.md`.

## `cache-warm.yml`

The writer of the `plain` and `integration` Go build caches and of the frontend cache. It is also one
of the writers of the golangci analysis cache and of the gate binaries. A red or cancelled run makes
the next lane slower, and costs nothing else. It is a separate workflow because a merge queue build
cannot fill the cache. `actions/cache` scopes a write to the branch that writes, and a queue ref does
not last. See [The shared Go build cache](../explanation/ci-pipeline.md#the-shared-go-build-cache)
for why it does not run on each push.

It writes on `main` and on `develop`, so a pull request reads the entry of the branch it merges into.
`integration` and `integration-timing` run on `main` only, and gate binaries are saved on `main` only.
Its `prune` job then deletes the older entries of its own ref (`REF=<ref> scripts/reap-build-caches.sh`). Its `plain` job runs all of `make check-backend` on one runner, so it runs two legs at a time (`CHECK_LEG_JOBS=2`).

GitHub runs a cron only on the default branch, and drops some of those runs. So `pace.yml` starts it
from a push to `main` or `develop` once that branch's newest run is three hours old. It does the same
for `main-health.yml` on `main`. Why `ci.yml` saves neither lint cache: [The lint caches are saved on
`main` and `develop`](../explanation/ci-pipeline.md#the-lint-caches-are-saved-on-main-and-develop).

Its `ci-image` job builds the [CI image](../explanation/ci-image.md), and `plain` warms the caches of the runner and,
if the image can be pulled, of the image. `frontend` runs only in the image, where `fe-quality` reads; with no image to pull, it writes nothing. `lint-cache.yml` lints in the image, or else on the runner.
`integration-timing` saves the test times the integration shards split by (cache `integration-test-timing-<run>`), each test's mean over the five newest `test-timing-integration` artifacts.

## `merge-attest.yml`

Runs no lane, but waits. `ci` is a fan-in that starts only once every other lane is done. So it
reports minutes after the merge, and a read at push time would see nothing. The wait stops at 20
minutes, and to reach that limit is not a finding.

It reports two things:

- a commit no pull request names;
- a required check that reported a failing result, which means the tree on `main` fails its own
  required check.

It says nothing about a result that was only *missing* at merge time. A repository role that merges
past `ci` is a standing decision here, so a missing result is expected. A warning on the expected
state gets turned off, and would hide the two findings above.

It runs after the merge, so it cannot stop one. It shows a bad result at once, at push time, and
names who caused it. Then the cost does not show up two hours later on the pull request of another.
To stop such merges is a decision about branch rules ([#2496](https://github.com/margince/margince/issues/2496)).
[`scripts/check-merge-verdict.sh`](../../scripts/check-merge-verdict.sh) makes the call. It reads its
evidence from the environment, so a fixture can drive every case (`make test-merge-verdict`). Each
finding goes in one issue per pull request that caused it, through the reporter the health check uses.

## `review-coverage.yml`

What starts it: `opened`, `reopened`, `synchronize` and `ready_for_review`, and a sent review. A
branch review reads the branch as it was when the review started. So the fixes for the findings of
that review are always outside it. So the normal workflow makes a commit nobody reviewed, and it is
the one with the changes a reviewer just marked as a risk.

It reports two things, per reviewer:

- commits that landed after the newest record that reviewer made. They are named as a
  `<reviewed>..<head>` range, so a new review is a command you can copy.
- a record that names a commit the branch no longer has. A force-push after a review leaves this
  behind. The result stands against a tree nobody compared it to, and nothing else on the pull
  request says so.

The review trigger is needed because a review is half the check. Without it, the report would
go red on the fix commit and stay red through the new review, until someone pushed again.

`pull_request_review` runs with the rights of the base repository. So GitHub does not give a fork a
weaker token, as it does on `pull_request`. And this job checks out the code of the pull request,
and runs a script from it. So the job only runs for branches of this repository when the
`pull_request` event did not start it. A fork still gets the report on every push, but not the new
report on a sent review. `backend/gates/forkheadcheckout_test.go` holds that across the workflow tree.

A review the author of the pull request sends does not start it, and does not count as a record. A
reply to a review thread is saved as a review by whoever replied, so a batch of replies would
otherwise start one run each.

It says nothing about a pull request nobody has reviewed yet. That is every pull request for most
of the time it is open, and `merge-attest.yml` says nothing about a missing result for the same reason.

`ci` is the required check, and this job is not. It reads what GitHub records (a review carries the
commit it was made against), so it reports only for reviewers that leave one. Its silence does not
mean the code was reviewed: a review inside a session leaves no record here.
[`scripts/check-review-coverage.sh`](../../scripts/check-review-coverage.sh) makes the report. It
reads its evidence from the environment, so a fixture can drive every case
(`make test-review-coverage`).

## `closing-declaration.yml`

What starts it: `opened`, `reopened`, `edited`, `synchronize` and `ready_for_review`. A pull
request declares an issue it closes, or that it closes none.

GitHub closes an issue on merge only when a closing keyword comes right before the issue number.
"Closes the other half of #548" closes nothing. The check reads `closingIssuesReferences`, the list
GitHub acts on, and never the text. `Closes: none` makes the rule one a check can hold: most pull
requests close no issue. Without a way to say so, the check would warn them, or guess.

It does not decide whether a pull request fixes an issue it did not name. A machine cannot decide
that; the declaration asks a human to answer it.

It warns and never fails, because a job that failed on a finding would be a gate, no matter what its
name said. `edited` is a trigger so the comment is deleted as soon as the author adds the line. The
comment is deleted, not changed into a note that it passed, so a fixed finding leaves nothing behind.

A failed query for the pull request data stops without a comment. To read it as an empty list
would warn a pull request whose closing data is right. The check is made blocking only if it is
measured that users do not read the warning. [`scripts/check-closing-declaration.sh`](../../scripts/check-closing-declaration.sh)
makes the report. It reads its evidence from the environment, so a fixture can drive every case
(`make test-closing-declaration`).

## `docs-describing.yml`

What starts it: `opened`, `reopened`, `edited`, `synchronize` and `ready_for_review`. The rule it asks
about, and the form of each answer, are in
[docs-prose-style.md](docs-prose-style.md#a-list-the-code-owns-is-linked-and-a-page-names-the-code-it-describes).
This workflow lists the explanation and handbook pages whose `describes:` paths the pull request changes.
Then it looks for an answer to each one in the body.

A check cannot tell that a sentence stopped being true. The answer is a human's, and the workflow asks
for it where the reviewer reads. It warns and never fails, for the same reason as
`closing-declaration.yml`, and deletes its comment once every page is answered. A failed query for the
changed files stops without a comment. On a pull request from a fork, the token cannot write a comment,
so the report is only in the job summary.

The report comes from [`scripts/check-docs-describing.sh`](../../scripts/check-docs-describing.sh). It reads
its evidence from the environment, so a fixture can drive every case (`make test-docs-describing`).
`make docs-describing` prints the same list for a local branch.

## `mcp-e2e-stale.yml`

What starts it: a pull request that changes `docs/reference/mcp-info.json`, `e2e/llm/`, the MCP verdict folders or `backend/internal/compose/mcpe2e/`. Each committed MCP use-case verdict carries a stamp of what it measured. The base tree judges its own verdicts with its own code. The change's code judges the change's tree, so a change to how a stamp is made shows too. The workflow lists the verdicts that were current before and are not now, with what moved, and any verdict the change files already stale. The list comes from the stamps, never from a list kept by hand.

It warns and never fails, and keeps one comment, deleted once nothing is stale. A base it cannot check out or stamp gives no comment. `make e2e-llm-report` prints the state of every verdict for a local branch.

## `issue-closed.yml`

What starts it: an issue `closed`, a daily check, and manual dispatch. An issue closes by a merged
`Closes #N`, by hand, as not planned, or as a copy of another. It removes `status: in progress` and leaves the
assignees, who are the record of who did the work. On close the label comes off at once.

The daily check also finds two cases the close event missed. In the first, no run started: a
workflow that closes an issue with `GITHUB_TOKEN` starts no run. In the second, the run failed.

The daily check does what it can. GitHub can delay or drop a scheduled run, so such a label can stay for more than a day. GitHub keeps labels on close, so
without this workflow a closed issue would read as work someone still has. It checks nothing out,
and holds only `issues: write`.

## `main-health.yml`

Runs on `main` while commits are landing, with at least two hours between two runs.

The GitHub scheduler can start a cron run hours behind its time, or not at all. It keeps no record
of a run it did not start. So `pace.yml` runs on every push to `main` and starts this
workflow when the newest run is at least two hours old
([`scripts/pace-workflow.sh`](../../scripts/pace-workflow.sh), `make test-pace-workflow`).
A cron line every six hours remains for a quiet `main`, when no push comes.

Each run covers these lanes, the SPA lane in the CI image if one can be pulled:

- the backend gate;
- the real-Postgres lane and the SPA lane, called through `uses:` `_lane-integration.yml` and
  `_lane-frontend.yml`;
- the `uat` lane, screen acceptance against a mocked API;
- the SonarCloud analysis of `main`, published from the coverage reports of the backend gate, the
  real-Postgres lane and the SPA lane. The `uat` lane makes no coverage report.

The `uat` lane always runs here; on a pull request, the change classifier decides whether it runs.
On `main`, the `uat` lane must always run, because the SPA lane can be green over pages that
fail at runtime. Biome, tsc and Vitest all pass on code that builds and never shows on screen. A `uat` lane that
the classifier can skip would leave a broken screen for the next author who touches `frontend/`.
The `uat` lane does not block `sonar`, which needs the coverage reports and gets none from Playwright. So a
red `uat` lane does not stop the analysis of `main`.

A merge can land over a red `ci`, because a repository role may go past it here. So breaks on `main`
will keep happening. This workflow makes the delay shorter and names the cause. Without it, someone
finds a break when a pull request that has nothing to do with it goes red.

On failure it files one issue per broken lane. The issue carries the commits that landed since the
health check was last green, with their authors ([`scripts/main-health-range.sh`](../../scripts/main-health-range.sh)).
That range names more commits than the real cause, by design. A list of 12 commits that may have
caused it helps, and a guess at one sends the wrong colleague looking.

As the only workflow that publishes the SonarCloud analysis of `main`, the scan job `needs` every
coverage lane (backend, real-Postgres, SPA). It runs only when all three pass, because a scan missing
a report would publish 0% for that tree. A stored analysis stays as it was while the nightly quality
gate job keeps reporting it as current. So a red lane leaves the analysis old for two hours, and the
report job files an issue about it. The report job also files an issue when the scan itself fails,
because a failed publish leaves the last analysis looking current.

How often it runs is the setting that matters. Every two hours costs ~15 jobs a run. At 8 merges
an hour, it cuts the list of commits that may have caused a red to about 12.

## `scheduled.yml`

Daily on `main`, plus a weekly Monday cron for the jobs that cost too much to run daily. These
checks answer "is `main` still good?", and that answer can change when nothing is merged. `ci.yml`
asks "is this diff good?", and runs because a diff exists.

| Job | How often | What it checks | Why it is here |
|---|---|---|---|
| `govulncheck` | daily | Go packages against the vulnerability database | The database changes daily, so a scan per PR proves only the day it merged. |
| SonarCloud quality gate | daily | The stored gate of `main`, read through the API (no new scan) | It is not a required PR check, so nothing else reads it. `main-health.yml` publishes the analysis. |
| frontend clock drift | daily | The Vitest tests run as if it were 200 days from now, with the same result | A fixture whose fixed date a page part compares to `now` breaks on a calendar date, with no diff. |
| every story renders | daily | `make fe-uat ARGS=--all-stories`, split into shards that each run on a runner of their own (`--shard 2/6` is the second of six): every story the Storybook build registers renders clean, and the shards render each one once and only once. Each shard builds Storybook and the MCP App documents some stories read, but not the app bundle | `make fe-uat` on a branch renders only the stories the diff reaches, unless the diff changes `frontend/.storybook/`, which makes it render every story. The `story-plays` job of `ci.yml` (`make fe-plays`) passes `--diff-only`. It always runs on the merge queue, which sets the `frontend` scope true. On a ready pull request whose base is not `develop`, or on a dispatch of `ci.yml`, it runs only when the diff touches that scope. It renders only the stories the diff reaches. Either way a story that fails on `main` stays hidden until a change reaches it. The `stories_only` input of a dispatch runs this job and skips every other check. On `main` the report job still runs, and it files or closes an issue for this job alone. |
| backend clock drift | daily | The Go tests, unit and real-Postgres, run on a runner whose clock is 200 days later, with the same result | The same calendar break on the backend, where a test can read the clock of Go or the `now()` of Postgres. |
| PERF-3/PERF-7 budgets | weekly | `make bench-perf BENCH_PERF_TIER=smb`: the budgets on the SMB tier (10,000 test contacts), writing a record | Weekly is enough for a budget that no merge needs. |
| PERF-3/PERF-7, mid-market | weekly | `make bench-perf-check BENCH_PERF_CHECK_TIER=mid_market`: the same queries on the tier the `PERF-7` speed target is set for (250,000 test contacts), writing no record and failing when a `p95` goes over the same budgets as SMB | The speed target is set for this tier and no other job watches it. The `perf_measure` input of a dispatch measures the spread on five runners without enforcing, and the reporter then skips every PERF issue. |
| Home growth (`make bench-growth`) | daily | Home's reads over `4` steps of mail history, each a year more, with a fixed wait per round trip. It fails when the fit expects a read to reach `10 s` soon | A merge gate cannot wait for it, and history grows with the calendar, not with a diff. |
| read plans (`make bench-plans`) | daily | Reads whose plan Postgres picks only at volume, each held to its bound of rows and blocks on a large seed | The seed takes minutes. Each PR holds the same bounds on a small seed with table scans turned off. |
| `MOBILE-AC-2` budget | weekly | `make bench-mobile`: record open `p95` on a throttled Fast-3G profile at 390px, writing a record | The browser half of the PERF-1 budget, which no merge gate measures. |
| vendor live check (`make vendor-live`) | daily | `GET /v1/credits` on Surfe, through the production adapter, against the fields `surfe/testdata/vendor-wire.json` records | The offline tests read a recording, which stays green when the vendor changes its API. |
| MCP role sweep (`make test-roles`) | weekly | Every MCP tool and action called as every seeded role, held to the `mcp-tool-roles/` and `toolchecks/` folders | It takes longer than a merge-gate job allows. Each PR still holds the committed table to the registry and to `tools/list`. |
| speed records (`records`, through `_records.yml`) | weekly | Renders the pages built from the speed records, then opens one pull request for them | A record reaches `main` only when a maintainer merges it. |

Notes on the jobs:

- The backend gate on `main` runs in `main-health.yml`, not as a daily job here. It runs the same `make check-backend` on every health check, so a daily copy would only repeat it.
- No rule a scan can apply finds the next test that needs the clock. "A fixed date in a file that never pins the clock" matches 129 files, and nearly all of them do no harm. So the gate is a second run.
- Many backend test files read the wall clock, and `backend/gates/testdata/wallclockfixtures.txt` holds the count. Many more compare against the `now()` of Postgres, so the change must reach both clocks. Moving the clock of the runner is the only change that does, and `scripts/clock-drift-host.sh` says why.
- Downloads finish before the clock moves. Each suite slice is its own job: the unit passes and the integration shards, listed by `scripts/backend-clock-drift.sh slices`. A job moves the clock once, runs its slice for at most 10 minutes, and puts the clock back, on failure too. A runner whose clock is moved stops renewing its job lock, and GitHub drops it about 15 minutes after the move. So the integration suite runs as 16 slices, and each job stops at 45 minutes, setup included.
- An integration slice compiles its test binaries and builds the migrated template before the clock moves, as a `ci.yml` shard does. So its 10 minutes go to tests alone. The template's rows carry the real date, and the tests then run 200 days later, like an installation migrated long ago. The `migrations` package still replays the core and custom migrations at the moved clock.
- Each slice keeps a verdict file, and the job `backend clock drift (main, +200 days)` reads them all (`scripts/backend-clock-drift.sh verdict`). Only a suite that failed at the moved clock files the calendar issue. A slice with no verdict files "the backend clock-drift lane could not complete". A `calendar` verdict from another slice wins over that, so a missing slice does not hide it. On a laptop, `BACKEND_CLOCK_SKEW=database:200 make backend-clock-drift` runs the lane with the weaker database applier. `backend/internal/shared/clockskew` says what each applier reaches.
- The vendor live check needs the `SURFE_LIVE_KEY` secret. Without it, the job reports "not checked" and opens one issue that says so. That issue never closes the failure issue, because no call ran.

The two weekly speed jobs record what they measure, and neither writes to `main`:

- Each job uploads its record as an artifact: `bench-perf-record` and `bench-mobile-record`. A failed speed job still uploads, because a budget that is over is recorded before its gate fails.
- `records` calls `_records.yml`, which `mcp-sweep.yml` calls too. Its `render` job puts the record over a clean tree of the run and runs `make perfdoc`, which renders both speed records into the same pages. A record that matches the committed one counts as not recorded. It holds no write token.
- Its `propose` job opens one pull request per part, on one fixed branch (`records/<part>`), so a new record updates the open pull request. It adds the `records: proposed` label and gives the pull request to the maintainer the `RECORDS_OWNER` repository variable names. Both steps only warn when they fail, and with no variable the pull request has no owner. That maintainer gives the variable to another maintainer while on leave. It runs only on `main`, and opens nothing when nothing recorded.
- A token from the records GitHub App (secrets `RECORDS_APP_CLIENT_ID`, `RECORDS_APP_PRIVATE_KEY`) opens that pull request, so CI runs on it. The default workflow token stays read-only.

Findings become issues (`scripts/scheduled-report.sh`): one open issue per check, keyed on a fixed title, because a red scheduled run tells nobody.

- Each finding carries one `priority:` and one `area:` per case, plus its provenance label, because
  this filer runs with no human there. `docs/reference/issue-labels.md` keeps the rule that an issue
  with no labels is one nobody has looked at. The `area:` is a guess. When the warning goes off, the
  known fact is that CI found it. Where the fix lives is not known.
- A check that comes back green closes its own issue, so the report job runs no matter what the lanes
  said. Without that, a finding stays open after its fix, and each red becomes its own issue, not
  one standing title. A `skipped` result is not a pass or a fail, and closes nothing.
- The PERF budgets, Home growth and the model lane of `mcp-sweep.yml` each turn one job result into two findings. They are "the
  thing under test is wrong" and "the lane could not run". To file the first for the second sends someone
  looking for a slow-down that nobody measured. A lane that ran and measured something bad has
  proved that it could run. So that finding is closed on the same run that files the other one.

The report job is the only holder of `issues: write`, and runs no build code. `scripts/scheduled-report.sh` files and
closes issues only on a run on `main`, as a run on any other branch measured that branch. The `propose` job of
`_records.yml` is the only holder of `contents: write` and `pull-requests: write`, and runs no build code
either. That is the same permission rule `sbom.yml` uses for signing.

## `mcp-sweep.yml`

The MCP use cases, driven by a real model (`scripts/e2e-llm-sweep.sh`). Manual dispatch only: each run costs tokens, and its verdicts go stale as soon as the tool copy or the harness changes. Most sweeps run by hand in the pull request that changes them, which then publishes the verdicts ([the guide](../how-to/test-the-mcp-surface-end-to-end.md#8-publish-the-result)). It has its own file, so it starts nothing else and holds up no daily run. Its concurrency group is per branch, so a branch run never takes the place of one on `main`.

- It skips, and does not fail, when `CLAUDE_CODE_OAUTH_TOKEN` is missing. A skipped job says "not set up" where a red one says "broken".
- `llm-plan` deals the scenario folder into shards with `e2e/llm/shards.py` (the count is its argument in the workflow). When the `OPENAI_COMPATIBLE_API_KEY` secret is set, each shard runs the sweep on a stack bound to `config/presets/openrouter_mistral_eu.yaml`, and search ranks by meaning. Without it, the run falls back to `search=lexical`, ranks by word overlap, binds no preset, and `llm-collect` does not publish its verdicts.
- The lane does not give the same result each time: it runs each scenario three times, and passes at two. It uploads each transcript, because only the transcript shows what the model did.
- A shard's sweep step stops at 100 minutes, before its 120-minute job, so a cut-off still files its outcome. `scripts/e2e-llm-shard-outcome.sh` reads the logs. A run that ran some cases and not all is cut off, and one that ran none could not run. `llm-collect` uploads `e2e-llm-verdicts` only when every scenario has a fresh verdict by meaning, outcome `ok` or `scenario-failed`.
- `records` calls `_records.yml` with the verdicts. It adds a table of the scenarios whose result moved (`e2e/llm/verdictdiff.py`) and, on `main`, opens the pull request.
- On `main`, the report job files a run that was cut off, a run that could not run, and a failing case. The next run on `main` that proves one wrong closes it. On any other branch it files and closes nothing, and the run summary gives the outcome.

## `sbom.yml`

Manual dispatch only, with no automatic trigger (the `sbom` job runs on any ref, `sign` only on
`main`). It generates the SBOM files for the source tree again, checks their licenses, and signs
them from a separate job. That job is the only holder of `id-token: write`. Signing is kept
separate from all code a branch controls. A keyless signature lands for good in a public log open to all,
and nobody can take it back. So a feature branch must never make one.

The license gate stays on this path, because `needs: sbom` on `sign` keeps an SBOM that fails the policy from
reaching it.

Why it has no push trigger, and where the license check runs instead, is in
[supply-chain.md](supply-chain.md#why-dispatch-only).

Cancel is scoped to the `sbom` job: a newer run replaces a lane that still lists an older tree.
`sign` carries no group, and nothing can stop it, because it writes to Rekor before the bundles
upload. A lane cut between the two would leave a signature, for good, for a tree whose bundles
nobody can get. So a newer run takes over only before signing starts, while `sbom` waits or runs.

## `release.yml` and `_release-dist.yml`

`_release-dist.yml` cuts a server release in a dist service: `dist.test.margince.com` or `dist.margince.com`.
`release-tag.yml` calls it on a plain `vX.Y.Z` tag push, with target `test`. `release.yml` is a manual dispatch
with a required `tag` input, such as `v1.0.0`, and a `target` input, `test` or `production`. Each run calls
`_release-sbom.yml` first and hands its artifact to the dist lane. `make check` does not test the release scripts, so each release workflow runs `make check-release` before any job calls one. A tag cut before that target existed skips the step, because its own `make check` ran those tests.

`scripts/release-dist-version.sh` refuses a pre-release part, build metadata or a leading zero
(`make test-release-dist-version`). The dist version is the tag without its `v`. Either way the run builds the
commit the tag names. It refuses a tag not on `main` (`make test-release-tag-on-main`), or one Go recorded at another
commit. No branch push starts it, so the role images have no other build ([#1965](https://github.com/margince/margince/issues/1965)).

What a run does, after the `version` job checks the tag:

1. `draft` and `docker-image` start together. `draft` asks the dist service for the patch base
   (`resolve-patch-base --release`): the newest published release. It cuts the patch from the git commit of
   that release, and uploads it with `draft-release --release <version> --patch-base <version>`. The first
   release has no base: its patch is the whole tree, sent with `--first-release`.

   The three SBOM files of the caller's SBOM job go with the patch. The dist service checks that they cover
   every file the patch makes, so the committed `sboms/` files, which may be behind, are never uploaded.

   The changelog goes with the patch too. [`scripts/release_changelog.py`](../../scripts/release_changelog.py) builds it from the non-merge commit subjects since the patch base (`make test-release-changelog`). It lists the breaking, `feat`, `fix` and `perf` subjects, and the compare link shows the rest.
2. `docker-image` builds the three role images through `docker-bake.hcl` (`linux/amd64` + `linux/arm64`, `mode=max` provenance).
   Builder stages compile on the host, and only runtime layers run under emulation. `CACHE=gha` keeps the layer
   cache per role; `buildkit-cache-dance` + `actions/cache` keep the BuildKit cache mount. The pinned pnpm is baked
   into a layer, so the Corepack download needs no cache.

   GitHub deletes a cache entry no run read for 7 days. At the limit, 10 GB by default, it deletes the least
   recently used. CI keeps the cache near that limit, so a release often starts cold.
3. The images are pushed by digest, with no tag, to the target's registry. That is `registry.test.margince.com` or
   `registry.margince.com`, with the target's registry publisher token. The same builder bakes `bundle`. For each
   Linux platform, `build-archive --release <version>` packs the tree of the `scripts/release-bundle.sh` bundle, with three SBOMs.
4. `attach` waits for both, and adds the images and archives in one `add-artifacts --release <version>` call.
5. `publish` publishes the release with `publish-release --release <version>`. The dist uploads use the target's dist
   publisher token. Each job with a token runs in the target's environment, `dist-test` or `dist-production`.
   Only `dist-production` holds the production tokens.

Where the patch starts, and why: [cut-a-release.md](../how-to/cut-a-release.md#where-the-patch-of-changes-starts).

Runs at once: `draft`, `docker-image` and `attach` each carry a group that cancels, so an older bake stops. `publish`
carries a group that queues runs and does not cancel. A publish that has started always runs to the end,
and a publish that still waits when a newer one comes gives up its place. Each group names the target and the tag,
so a tag run and a run by hand share it.

The dist service checks the order. It refuses `publish-release` for a version that is not newer than its
newest published one, and the same version a second time. So a new run of an old build fails at the publish
step. A dispatch of an older commit fails there too, and lands after no newer release.

## `release-tag.yml`

Runs on a `v*` tag push and nothing else. It is the only lane that creates a GitHub release, and the only one
that holds `contents: write`. Its `sbom` job calls `_release-sbom.yml` on an `ubuntu-24.04` runner, because
the pinned `pyspdxtools` packages resolve for `linux/amd64` only. Both releases take its artifact.

The GitHub build runs beside the SBOM job, and `assets` then writes `SHA256SUMS`. The `dist` job calls the
test dist release, and needs only `sbom`. So an open blocker holds the GitHub release and not the dist release,
and a failed dist release leaves the GitHub release alone. A failed SBOM job stops both.

The tag is the version, read and checked by [`scripts/release-tag-version.sh`](../../scripts/release-tag-version.sh)
(`make test-release-tag-version`). A plain `v1.0.0` becomes the download the page offers by default; a tag with an
ending, such as `v1.0.0-rc.1`, becomes a `pre-release`. A tag the script cannot read is refused in seconds, before anything is published.

More checks share that first job. The tag points at a commit on `main`, and Go recorded no other commit for it
([`scripts/release-tag-go-proxy.sh`](../../scripts/release-tag-go-proxy.sh)). `LICENSE` carries the release's Change Date
and version ([`scripts/release-license-stamped.sh`](../../scripts/release-license-stamped.sh)). `VERSION` names the tag's
version without its `v` ([`scripts/release-version-file.sh`](../../scripts/release-version-file.sh)). No open issue carries `release: blocker`. And the commit carries no failing `verdict` from `merge-attest`.

The same job reads the `source-checked` date of each messaging policy layer ([`scripts/release-policy-sources-fresh.sh`](../../scripts/release-policy-sources-fresh.sh)). It refuses a plain tag when one is more than 45 days before the tag, and fetches nothing.

The `draft` job then checks that a plain tag has a draft release with notes. It holds
`contents: write` only to read: GitHub shows a draft to no token that cannot write.

The `verdict` check picks releases, and does not gate merges. To merge past `ci` is a standing decision here, so a missing result passes. A result that exists but is not done yet refuses.

The release job publishes the draft, or creates the release for a pre-release that has no draft. The `sign`
job alone holds `id-token: write`, and runs no build code.

Under the draft's text it lists the pull requests merged since the last plain release. A release body holds
at most 125,000 characters, and the list gets what the draft leaves. The list comes from
[`scripts/release_notes.py`](../../scripts/release_notes.py) (`make test-release-notes`).

The release job queues and does not cancel. By that job the lane is making a release and writing its notes, and a stopped run would
leave that half done. How to drive it is in [cut-a-release.md](../how-to/cut-a-release.md).
