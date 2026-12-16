<!-- prose:plain -->
# Evaluate the Home reviewer against a model

Measure how a model and the current prompt rank one seller's day, both for the first review of a morning and
for a later update of the same day. The run uses the certification lane from
[certify-an-ai-model.md](certify-an-ai-model.md): the production prompt, loop and validator, on frozen
scenarios, with tokens, cache and cost written to the record. It costs money and needs the network.

## What the corpus measures

The scenarios live in `backend/internal/compose/aicert/corpus/home_review/`, and
[reference/ai-certification.md](../reference/ai-certification.md) lists them. Each one is one moment of a
seller's day:

- **A morning review** has no `prior`. The model ranks every fact from nothing.
- **An update** carries `prior`, the fact order of the last published review. It reaches the model as
  `PriorOrder`, as a later slot of the same day sends it.
- **A twin pair** is `<moment>_fresh` and `<moment>_update`. The two hold the same clock, facts and answer,
  and differ only by `prior`, so you can compare a fresh review with an update of one moment.

`expect.answer` holds three parts:

| Key | Means |
|---|---|
| `first` | the fact that must lead, or `""` for a day with nothing urgent |
| `require` | per fact, the actions it may take, such as `northwind: [check]` for a private partner check |
| `forbid` | per fact, the actions it must never take, such as `birch: [act]` for a colleague's buyer |

The outcome of each run reads as follows:

| Outcome | For the Home reviewer |
|---|---|
| `accepted` | the validator accepted the review, and the first fact and every action rule match |
| `wrong_answer` | the validator accepted it, and the detail names each rule it broke |
| `invalid` | the validator refused it, or it left a fact unassessed, so the scheduler would not publish it |

## Run one model

1. Put the provider key in `.env.local` (see [connect-a-cloud-model-provider.md](connect-a-cloud-model-provider.md)).
2. Run the whole Home corpus three times against one candidate:

   ```bash
   make e2e-ai TASK=home_review MODEL=gemini:gemini-3.1-flash-lite RUNS=3
   ```

3. For a Claude candidate, name a judge outside the Claude family. Every Home scenario is graded by its
   mechanical check (`judge: none`), so the judge is named and never called. The default `claude_cli` judge
   refuses a Claude candidate:

   ```bash
   make e2e-ai TASK=home_review MODEL=anthropic:claude-opus-5-5 RUNS=3 JUDGE=gemini:gemini-3.1-flash-lite
   ```

4. Read the band and the per-outcome counts:

   ```bash
   make e2e-ai-report
   ```

The record is written to `backend/internal/compose/aicert/records/home_review/`, one file per binding, with
the mean tokens in and out, cached and cache-write tokens, latency and estimated cost.

## Compare a morning review with an update

Run only one side with `SCENARIO=`, a Go regular expression on the scenario name:

```bash
make e2e-ai TASK=home_review MODEL=gemini:gemini-3.1-flash-lite RUNS=3 SCENARIO='_update$'
```

```bash
make e2e-ai TASK=home_review MODEL=gemini:gemini-3.1-flash-lite RUNS=3 SCENARIO='_fresh$'
```

A model fit for hourly updates gives the same outcome on both sides of each twin. Compare the cached and
cache-write tokens of the two runs as well: an update pays for cache writes that a fresh review may not.

## Tune the prompt

1. Read why a run failed. The lane writes every request and reply to a JSONL file under `.tmp/aicert/` and
   prints its path (`TRACE=1` is the default). The outcome detail names the broken rule, for example
   `northwind is routine, want one of check`.
2. Change the goal in `HomeReviewSpec` (`backend/internal/modules/agents/runner/home.go`). A changed prompt
   makes the Home records stale, and `make e2e-ai-report` shows them so.
3. Run the same models again and compare the bands and costs.

## Add a scenario

Write the YAML next to the others, with synthetic names only. Run `make check-go`. Two tests then hold it:

- `TestEveryHomeScenarioHasAReplyItAccepts` builds the reply the answer calls right and runs it through the
  production validator. It fails a scenario that no reply can pass, such as a recorded pause the answer forgets.
- `TestHomeUpdateTwinsDifferOnlyByPrior` fails a twin pair whose clock, facts or answer drift apart.

Then regenerate the certification page, as [write-a-certification-case.md](write-a-certification-case.md)
step 5 shows.
