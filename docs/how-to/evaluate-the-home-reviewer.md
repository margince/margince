<!-- prose:plain -->
# Test the Home reviewer against a model

Measure how a model and the current prompt rank the day of one seller. Measure it for the first review of a
morning, and for a later update of the same day. The run uses the certification lane from
[certify-an-ai-model.md](certify-an-ai-model.md). It sends the production prompt, loop and validator on frozen
scenarios, and writes tokens, cache and cost to the record. It costs money and needs the network.

## What the corpus measures

The scenarios live in `backend/internal/compose/aicert/corpus/home_review/`, and
[reference/ai-certification.md](../reference/ai-certification.md) lists them. Each one is one moment of the
day of a seller:

- **A morning review** has no `prior`. The model ranks every fact from nothing.
- **An update** carries `prior`, the fact order of the last published review. It reaches the model as
  `PriorOrder`, as a later slot of the same day sends it.
- **A pair** is `<moment>_fresh` and `<moment>_update`. The two hold the same clock, facts and answer, and
  differ only by `prior`. So you can compare a first review with an update of one moment.
- **A dismissal** is a `dismissed` map from a deal fact to a "Not right" reason, such as
  `alder: too_early`. The case adds it to the deal in the words the scheduler writes. It is the one
  answer of the reader that stays from one day to the next.

`expect.answer` holds three parts:

| Key | Means |
|---|---|
| `first` | the fact that must lead, or `""` for a day with nothing due now |
| `require` | per fact, the actions it may take, such as `northwind: [check]` for a private partner check |
| `forbid` | per fact, the actions it must never take, such as `birch: [act]` for the buyer of a colleague |

The outcome of each run reads as follows:

| Outcome | For the Home reviewer |
|---|---|
| `accepted` | the validator accepted the review, and the first fact and every action rule match |
| `wrong_answer` | the validator accepted it, and the detail names each rule it did not keep |
| `invalid` | the validator refused it, or it left a fact out, so the scheduler would not publish it |

## Run one model

1. Put the provider key in `.env.local` (see [connect-a-cloud-model-provider.md](connect-a-cloud-model-provider.md)).
2. Run the whole Home corpus three times against one candidate:

   ```bash
   make e2e-ai TASK=home_review MODEL=gemini:gemini-3.1-flash-lite RUNS=3
   ```

3. For a Claude candidate, name a judge outside the Claude family, because a model never grades itself. A
   scenario with `judge: none` is graded by its own check. A scenario with a `rubric` also sends each run
   to the judge to score:

   ```bash
   make e2e-ai TASK=home_review MODEL=anthropic:claude-opus-5-5 RUNS=3 JUDGE=gemini:gemini-3.1-flash-lite
   ```

4. Read the band and the count of each outcome:

   ```bash
   make e2e-ai-report
   ```

The record is written to `backend/internal/compose/aicert/records/home_review/`, one file per binding, with
the mean tokens in and out, cached and cache-write tokens, time and cost.

## Read the corrections

When the validator refuses some decisions of a review, the loop asks once more for only those
decisions. A run records the result in its `correction` field:

- `none`: no decision was left refused, so the loop never asked for a correction.
- `corrected`: the reply to that request fixed the decisions.
- `gave_up`: the run ended with refused decisions. This includes a run whose last attempt was used
  by a reply that was not valid JSON, so the loop could not ask.

A first reply that is not valid JSON gets a plain retry while the run has attempts left, and that
retry is not a correction. A reply to the correction request gets no other retry: if it is not
valid, the run ends as `gave_up`. A run the lane withheld or stopped has no `correction` field, and that is not
`none`.

The `corrections` block of the record and of each scenario counts only the runs with a field. A
record with no such run has no block:

| Key | Means |
|---|---|
| `runs` | the runs with a `correction` field |
| `needed` | the runs that ended `corrected` or `gave_up` |
| `corrected` | the runs whose correction fixed the decisions |
| `gave_up` | the runs that ended without a fix |

A run that passes only after a correction shows as `accepted` and also as `corrected`. The report
prints one `CORRECTION RECORD` line for each record with a block. When `needed` is 0, no measured
run left a decision refused. The line then says that, for those runs, only the scripted tests
in `backend/internal/compose/certcase_home_test.go` cover it.

## Compare a morning review with an update

Run only one side with `SCENARIO=`, a Go pattern on the scenario name:

```bash
make e2e-ai TASK=home_review MODEL=gemini:gemini-3.1-flash-lite RUNS=3 SCENARIO='_update$'
```

```bash
make e2e-ai TASK=home_review MODEL=gemini:gemini-3.1-flash-lite RUNS=3 SCENARIO='_fresh$'
```

A model ready for hourly updates gives the same outcome on both sides of each pair. Compare only the
outcomes: a filtered run keeps the full run's tokens and cost in the record (`mergeIntoCommitted` in
`backend/internal/compose/aicert/subset.go`).

## Compare the cost of two settings

The [worker](../../backend/internal/compose/sellerday/slots.go) allows up to 12 attempts per seller in 24 hours. That covers the first review, 8 updates and three extra requests. It allows one more if a change blocks the answer and Home has no safe review. The cost of one run times 13 bounds the cost of a day.

- **Model.** Run the corpus once for each candidate and compare the cost in each record.
- **Thinking.** A routing file sets `thinking_level` on each tier, as `config/margince.dev.yaml` shows. Copy
  it, change the level of the `frontier` tier, and pass it with `ROUTING=<file>`.
- **Size.** Most scenarios hold three or four facts. `morning_full_portfolio_ranks_the_quote_first` holds 13,
  so its tokens come closer to a real morning.

Keep a setting only if the outcomes stay the same.

## Tune the prompt

1. Read why a run failed. The lane writes every request and reply to a JSONL file under `.tmp/aicert/`.
   It prints the path, since `TRACE=1` is the default. The outcome detail names the rule, for example
   `northwind is routine, want one of check`.
2. Change the goal in `HomeReviewSpec` (`backend/internal/modules/agents/runner/home.go`). A changed prompt
   makes the Home records stale, and `make e2e-ai-report` shows them so.
3. Run the same models again and compare the bands and costs.

## Add a scenario

Write the YAML next to the others, with made-up names only. Run `make check-go`. Two tests then hold it:

- `TestEveryJudgelessCaseFailsTheWrongAnswerItsJudgeCaught` builds, from each Home answer, the reply it calls
  right and replies that each miss one rule. It runs them through the production loop and validator, and fails
  a scenario no reply can pass or one whose rules catch nothing.
- `TestHomeUpdateTwinsDifferOnlyByPrior` fails a pair whose clock, facts or answer drift apart.

Then build the certification page again, as [write-a-certification-case.md](write-a-certification-case.md)
step 5 shows.

A change to the grading in `backend/internal/compose/certcase_home.go` also moves the site-check stamp of the
`agent_loop` sites, since their check reaches the same grading function. `TestEverySiteCheckIsStamped` then asks
for `-update-site-checks`, and those records read stale until they are run again.
