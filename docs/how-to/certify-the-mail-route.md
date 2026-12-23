<!-- prose:plain -->
# Certify the mail route

The `mail_assessment` task does not ask one model. For each message, the worker asks a decision model
first, and asks the review model only where the decisions leave the message open. A record of the
review model alone says how good that model is. It does not say what the reader is shown. This guide
certifies both.

Like every `make e2e-ai` run, this one **costs money**, and runs only when you ask for it. The LLM
certification it builds on: [certify-an-ai-model.md](certify-an-ai-model.md). The decision records it
also writes: [certify-a-decision-site.md](certify-a-decision-site.md).

## 1. Bind the decision model

Mail asks the decision model on the `premium_decisions` tier. It writes its review on the first tier
of its own ladder whose host matches that model's. No preset we ship binds `premium_decisions`, so
copy one into the ignored `.tmp/` folder:

```bash
mkdir -p .tmp && cp config/presets/gemini_cloud.yaml .tmp/mail_routing.yaml
```

In `.tmp/mail_routing.yaml`, remove the `#` before the `premium_decisions:` line.

## 2. Run the mail lane

```bash
make e2e-ai-mail ROUTING=.tmp/mail_routing.yaml
```

This is `make e2e-ai TASK=mail_assessment` under that config. Without `ROUTING=` it stops before any
call. Every `e2e-ai` option passes through. `SITE=` and `SCENARIO=` measure part of the corpus, but
only for the review record: a run with either one writes no decision or route record.

The run writes three kinds of record under `backend/internal/compose/aicert/records/mail_assessment/`:

| Record | File | What it measures |
|---|---|---|
| Review | `<provider>_<model>_<env>.json` | The review model alone, on each scenario. |
| Decision | `decision_<site>_<provider>_<model>_<env>.json` | The decision model alone, on each site's question. |
| Route | `route_<site>_<decision model>_<review model>_<env>.json` | Each site's route, end to end. |

The route record runs each scenario as many times as the review record ran it. Each run goes through
the code the worker runs. Its own rules come first, then the decisions, then the review model where
they leave the message open. The run is judged on the answer the worker would store. A message left open counts as no
answer, so a scenario that expects `yes` or `no` fails it.

## 3. Read the route record

Its `route` block counts where each run ended:

- `local`, `local_wrong`: runs the worker's own rules answered before any model, and how many of
  those were wrong. A record with no such run leaves both out.
- `settled`, `settled_wrong`: runs the decisions alone answered, and how many of those were wrong.
- `reviewed`, `reviewed_wrong`: runs that reached the review model.
- `undecided`: runs where a decision, or an answer, could not be used, so the message stayed open.
  A decision call that fails at the provider is not counted here: it stops the run with an error,
  and the record is not written.
- `fallback_rate`: `reviewed` over all runs, which is how often the review model is paid.
- `mean_decision_calls`, `mean_review_calls`: the calls one message costs.

A rule of the route can store something other than what a model answers. For example, a message
with a file no one has read stays open even when every model says it is not work. Such a case keeps the model's
answer in `expect.answer`. It holds what the route stores in `expect.route`, with the rule as its
reason.

The verdict is the rule a review record is judged by, over the stored answers. Its privacy scenarios
are held the same way: one run that shows private text fails the site.

`make e2e-ai-report` prints a **Routes** table after the decision table, with one row for each route
record and whether it is current.

## 4. When the route changes

A route record holds a stamp for each scenario. The stamp covers the scenario and each request the
route sends on its way to the review model. It also covers the answer stored by each run the
decisions settle, and the rule that judges a route run. The route turns on its answers. So the stamp
is taken over six set runs that call no provider: three ways to answer, each at two confidences.

The record goes stale when the scenario, a decision question or the review prompt changes. It also
goes stale when the code changes what a run the decisions settle stores. The stamp never reads a
review reply. So after a change to how a review reply is stored, run step 2 again yourself. Run it
with no `SITE=` and no `SCENARIO=`, so the run writes every route record again.
