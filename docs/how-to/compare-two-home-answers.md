<!-- prose:plain -->
# Compare two answers for Home

Test the answer of a second model against the review Home has now. Use one set
of facts for both. [How Home panels get their content](../explanation/home-panels.md#why-the-comparison-stays-apart-from-home)
says why the run stays apart from Home.

No command starts a run. You write a small Go program or test. Copy the setup of
`runHomeTrial` in
[the test for one deal](../../backend/internal/compose/integration/jobfanout/homecomparison_integration_test.go).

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

1. Choose the tier of the second model. It must be in the `home_review` ladder,
   which holds only `frontier` by default. The one other tier it can hold is
   `premium`. To test that, set the `home_review` order in `TaskLadders` of the
   `RoutingConfig` you pass.
2. Check the profile. The `sovereign` profile moves a cloud tier to a local
   model, so the run refuses that tier.
3. Build the second model with `compose.NewHomeCandidateModel`. Give it the
   price of that model and the check for contacts under a restriction.
4. Start one plan for each reader with `sellerday.NewComparison`. A plan takes
   its full share once, and a second worker cannot open it.
5. Build the path of the live model with `compose.NewLocalModelPath`. Pass a
   `sellerday.TrialRecorder` to `ai.WithCallStore`, so the run counts the live
   calls. Turn off the result cache with `ai.WithoutResultCache`.
6. For each reader, make a runner service on the database of that reader. Pass
   `compose.WithHomeReviewer` and `compose.WithHomeComparison`. Call `Tick`,
   then call `Wait` on the comparison. Do both again until the plan has enough
   cases or its window ends.

   Give `Tick` the current time on each call. Each new case needs a new day or
   changed facts. Score each case before you change its facts.
7. Call `Stop` if private data shows. Call it too for a second run of one action
   or a serious error. The run stops on its own when a price is missing or a
   save fails.

The run does not save the examples or the pairs, so score them before the program
ends.

## Read the saved totals

The run saves its totals and scores before and after each call of the second
model, and after each score. The file is `<plan ID>.progress.json` in the
private directory. Each pair of scores lists the current Home first, so the
reviewer must not open the file before the last score.

The file has no customer text. Run and case IDs in it can link to call logs.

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
2. Compare the time to read and save the first answer with the extra time the
   second one takes. The second time includes the first save of the
   totals. They cover different work, and neither says how long the screen takes
   to open.
3. Count the calls and cost of both, with each retry.
4. Keep the current Home until the owner accepts the results.
