<!-- prose:plain -->
# Certify the mail chain

Mail assessment does not ask one model. For each message, the worker asks a decision model first, and
asks the review model only where the decisions leave the message open. A record of the review model
alone says how good that model is. It does not say what the reader is shown. This guide certifies both.

Like every `make e2e-ai` run, this one **costs money**, and runs only when you ask for it. The LLM
certification it builds on: [certify-an-ai-model.md](certify-an-ai-model.md). The decision records it
also writes: [certify-a-decision-site.md](certify-a-decision-site.md).

## 1. Run the mail lane

```bash
make e2e-ai-mail
```

This is `make e2e-ai TASK=mail_assessment` under `ROUTING=config/presets/gemini_cloud.yaml`, the
preset that binds the mail pair. Name another config with `ROUTING=`. Every `e2e-ai` option passes
through, so `SITE=` and `SCENARIO=` measure part of the corpus.

The run writes three kinds of record under `backend/internal/compose/aicert/records/mail_assessment/`:

| Record | File | What it measures |
|---|---|---|
| Review | `<provider>_<model>_<env>.json` | The review model alone, on each scenario. |
| Decision | `decision_<site>_<provider>_<model>_<env>.json` | The decision model alone, on each site's question. |
| Route | `route_<site>_<decision model>_<review model>_<env>.json` | Each site's chain, end to end. |

The route record runs each scenario as many times as the review record ran it. Each run goes through
the code the worker runs: the decisions first, the review model where they leave the message open, and
the assessment the worker would store. The run is graded on that stored answer. A message left open
counts as an abstained answer, so a scenario that expects `yes` or `no` fails it.

## 2. Read the route record

Its `route` block counts where each run ended:

- `settled`, `settled_wrong`: runs the decisions alone answered, and how many of those were wrong.
- `reviewed`, `reviewed_wrong`: runs that reached the review model.
- `undecided`: runs where a decision, or an answer, could not be used, so the message stayed open.
- `fallback_rate`: `reviewed` over all runs, which is how often the review model is paid.
- `mean_decision_calls`, `mean_review_calls`: the calls one message costs.

The verdict is the rule a review record is graded by, over the stored answers. Its privacy scenarios
are held the same way: one leaking run fails the site.

`make e2e-ai-report` prints a **Routes** table after the decision table, with one row for each route
record and whether it is current.

## 3. When the chain changes

A route record holds a stamp for each scenario. The stamp covers the scenario, each request the chain
sends on its way to the review model, and the rule that grades a route run. The chain branches on its
answers, so the stamp is taken over three scripted walks, and no provider is called.

A change to a decision question, to the review prompt, or to the scenario makes the record stale. Run
step 1 again for the sites the report names.
