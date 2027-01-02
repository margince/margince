<!-- prose:plain -->
# Compare two answers for Home

Test the answer of a second model against the review Home has now. Use one set
of facts for both. [How Home panels get their content](../explanation/home-panels.md#why-the-comparison-stays-apart-from-home)
says why the run stays apart from Home.

`make home-compare` runs both answers for one reader on the dev database. For more
readers, write a small Go program. Copy the setup of `runHomeTrial` in
[the test for one deal](../../backend/internal/compose/integration/jobfanout/homecomparison_integration_test.go).

## Run it on the dev database

1. Run `make dev`, then `make seed-dev`. The demo records are made up.
2. Sign in as the reader. Check that **Prepare my priorities on Home** is on, in
   **Settings**, **Account**, **Review access**.
3. Check that the working hours of the reader, under **Meetings**, hold the time
   of the run.
4. Check that **Settings**, **AI models**, **Prices** has a price for each model of
   the `home_review` ladder. The command stops without one.
5. Run `make dev-stop`. The database keeps running, and the worker of the stack
   cannot take the review before the command does.
6. Copy `config/presets/gemini_cloud.yaml` to `.tmp/home-routing.yaml`, which git
   ignores. In the copy, set the model of `premium` to `gemini-helium`. Add
   `home_review: [frontier, premium]` under `task_ladders`. The current Home then
   answers on `frontier`, and the second model on `premium`.
7. Check the Home grade and agree on the cost before putting the key in
   `.env.local`. Leave the paid run off if the grade is missing.
8. Run the command. It calls both models, so it costs money.

```sh
make home-compare ROUTING=.tmp/home-routing.yaml READER=rep@demo.test REVIEWER=admin@demo.test ARGS='--tier premium'
```

The command opens one plan and runs passes of the scheduler until the plan sees
a review of the reader, at most five passes. Each pass takes only a few due jobs
for the whole database, the first due first. A due Home review of another reader
gets no answer, because its model call is refused. Each other kind of job runs on
the offline fake model. So the run pays for the two answers of Home alone.

The command then writes the report and the case file into `.tmp/homecompare/`
and prints their paths and totals. If you stop it, it still writes what it measured.

One plan gives at most one case. Each new run opens a new plan, and needs a
review that is due again, such as after changed facts.

Pass more options in `ARGS`:

| Option | Default | Meaning |
|---|---|---|
| `--at` | now | Start of the passes, in RFC 3339. It must be inside the working hours, and not later than now. |
| `--tier` | `frontier` | Tier of the second model, from the `home_review` ladder |
| `--role` | `rep` | Role of the reader: `rep`, or `manager` for a team lead |
| `--window` | `1h` | Length of the plan, at most `72h` |
| `--budget-micros` | `200000` | `BudgetMicros` of the plan, at least `--max-call-micros` |
| `--max-call-micros` | `50000` | `MaxCallMicros` of the plan |
| `--limit`, `--minimum` | `1`, `1` | `Limit` and `Minimum` of the plan, with `--minimum` no more than `--limit` |

Outside `make`, run `go run ./cmd/worker homecompare` in `backend/`. It also
needs `--dsn`. It then refuses to run without `--made-up-records`. No database says that its records
are made up, so you confirm it. The make target passes the flag, because it names
the dev database of this worktree.

## Before the run

1. Use a separate database with made-up records for each reader. Only the old Home can change
   business records.
2. Give each reader the same access for both answers.
3. Write down the readers, their roles, the facts and the reasons to stop.
4. Choose a reviewer who can read the sources and is not the reader.
5. Make one private directory for the run, with mode `0700`. `NewComparison`
   refuses a directory that other users can open. A reader who can open the team
   board counts as a team lead. Both groups need the agreed number of cases.
6. Agree the values of each plan. All plans need the same `Start`, `End` and
   `Reviewer`, or `ReportComparison` refuses them. Do not turn
   on a paid model before that.

A plan is a `ComparisonPlan` for one reader. `NewComparison` refuses a value
outside these limits:

| Field | Limit |
|---|---|
| `Role` | `rep`, or `manager` for a team lead |
| `Start`, `End` | `End` after `Start`, at most 72 hours apart |
| `Limit` | 1 to 256 cases |
| `Minimum` | 1 or more cases, and no more than `Limit` |
| `MaxCallMicros` | more than 0, the most one call may cost |
| `BudgetMicros` | the share of this reader, no less than `MaxCallMicros` |

A cost of 1,000,000 is one US dollar. Before a call, the run counts one token
for each byte it sends and adds the longest answer. A call that could cost more
than `MaxCallMicros` is not sent. The database holds at most 256 saved lines for
one reader, over all plans. Use a new database when a new plan would go over that.

## Run it

1. For a local test, use the fake provider. For a paid comparison the second
   router needs a current Home grade for `Gemini Helium`. The grade covers the
   live review and panel cases for a
   [delivery date](../../backend/internal/compose/aicert/corpus/home_review/widget_delivery_check.yaml)
   and an [address](../../backend/internal/compose/aicert/corpus/home_review/widget_address_check.yaml).
   Use the model’s own endpoint
   and a tier the Home task serves. If the grade is missing, leave the paid
   comparison off. The [model check](../../backend/internal/modules/ai/homebudget.go)
   runs before the router can send a request.
2. Check the profile. The `sovereign` profile moves a cloud tier to a local
   model, so the run refuses that tier.
3. For each reader, call `compose.NewHomeComparisonRun` on the database of that
   reader. It reads the prices, builds the second model and the live path, and
   opens the plan. A plan takes its full share once, and a second worker cannot
   open it.
4. Call `Tick` on the runner service it returns, then call `Wait` on the
   comparison. Do both again until the plan has enough cases or its window ends.

   Give `Tick` the current time on each call. Each new case needs a new day or
   changed facts. Score each case before you change its facts.
5. Call `Stop` if private data shows. Call it too for a second run of one action
   or a serious error. The run stops on its own when a price is missing or a
   save fails.

The run keeps the examples and the pairs only while the program runs, so score
them before it ends.

## Read the saved totals

The run saves its totals and scores before and after each call of the second
model, and after each score. The file is `<plan ID>.progress.json` in the
private directory. Each pair of scores lists the current Home first, so the
reviewer must not open the file before the last score.

The file has no customer text. Run and case IDs in it can link to call logs.

`Export`, called as the reviewer after `Wait`, writes two more files. It refuses
while a case still runs. `<plan ID>.report.json` has the totals of `Report`. `<plan ID>.cases.json` has one entry for each case:

| Field | Holds |
|---|---|
| `ID` | The case ID, as in the saved totals |
| `FreshStart` | The current Home started without an earlier answer |
| `Failed` | The second model gave no answer that could be used |
| `Withheld` | The access check failed, so the text is left out. A lost right or a database error causes this |
| `Evidence` | The full set of facts used to compare the answers |
| `RequestEvidence` | The facts sent for a new answer, empty when there was no call to the second model |
| `Live`, `Candidate` | The first item and the decisions of the current Home and of the second model |
| `LiveCost`, `CandidateCost` | Calls, tokens, cost and time of each side |

The case file holds record text and names both answers. It has no notes from the
reviewer. Use it to compare the data, and keep it from the reviewer until the last
score. A case that failed before the second model read the facts has no evidence
and no answers. A cost uses the unit of `MaxCallMicros`, and a time counts in `ns`.

If a save fails, the run stops and `Report` returns the error with the totals.
`Judge` returns an error when it keeps a score but cannot save it. Do not send
that score again. Call `Report` for each reader before the program ends, and keep the
totals.

## After a worker stops

1. Keep the directory. The saved file cannot start the run again, and the same
   plan cannot open a second time.
2. Check the cost against the records from the provider. After a crash, the file
   can miss the last calls.
3. Agree a new budget, then make a new plan with a new ID.

## Score the answers

Use the methods of `sellerday.Comparison` as the reviewer.

1. Keep the facts fixed while the reviewer checks each example. If the facts
   change, the reader may no longer have access.
2. Call `Examples` to read the evidence of each case. It does not show the
   answers.
3. Write down the right action and evidence for each fact. Pass them to
   `Compare`, which then shows both answers. You cannot change them later.
4. Check the action, who should get it, the date and the evidence.
5. Count missed actions and made-up actions, even when the rest of the answer
   is right. An answer that leaves out a required fact counts as a miss.
6. Pass one pair of scores for each fact to `Judge`. Keep the order in which
   `Compare` showed the answers.
7. After the last time of the plan, call `Report` for one reader.
   `sellerday.ReportComparison` puts the readers together.

## Report the result

1. Give the number of cases left out and the number without a result before you
   give a score.
2. Compare the two sides on `FreshStart` first. It counts in the same way as the
   totals. It covers the cases where the current Home started without an earlier
   answer. In the other cases, the current Home can update its earlier answer.
   The second model can use its own saved lines in both groups.
3. Compare the time to read and save the first answer with the extra time the
   second one takes. The second time includes the first save of the
   totals. They cover different work, and neither says how long the screen takes
   to open.
4. Count requests that reached each provider, including retries. Report
   requests per 100 lines in scope and cost per correct action. Separate
   the first review from later checks. Show cases with no call, failures and
   missing prices. A lower token count alone cannot pass the test. Each reader
   needs more correct actions and fewer requests on the same work.
5. Keep the current Home until the owner accepts the results.
