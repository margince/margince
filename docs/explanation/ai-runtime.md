<!-- prose:plain -->
<!-- describes: backend/api/ai-tasks.yaml backend/internal/modules/ai/router.go backend/internal/modules/ai/decideroute.go backend/internal/modules/ai/budget.go backend/internal/modules/ai/routeplan.go backend/internal/modules/ai/siteoverride.go backend/internal/modules/ai/interactivelimits.go backend/internal/modules/ai/usage.go backend/internal/modules/ai/providerregistry.go backend/internal/compose/jobs_aibudget.go backend/internal/compose/sitecrawlrank.go -->
# The AI runtime: tasks, tiers, routing, and the one gate

How every AI call in Margince is *named*, *routed*, *metered*, *traced*, and *certified*. This is the
base under the features. The `cold_start` read back, the deep read, capture sorting, the agent loop and
the briefs all speak the same task vocabulary. They all pass through the same Router. For what an *agent*
does with a call, see [agent-surface.md](agent-surface.md). For how the gate admits it, see
[authorization.md](authorization.md).

## The shape

```
 WHAT (contract, a rebuild)            WHERE (config, runtime)          THE GATE (one path)
 ─────────────────────────            ─────────────────────           ───────────────────
 backend/api/ai-tasks.yaml            the `ai.routing` setting         ai.Router
   task  → ladder of tiers              tier → provider + model          • meter (workspace budget)
   + execution_mode                     profile (egress posture)         • inject company context
                                        BYOK key ← key vault             • trace (ai_call rows)
        │                                     │                          • strip secrets
        │ make gen (drift-gated)              │                          • walk the ladder
        ▼                                     ▼                                 │
   tasks_gen.go  ───────────────────────────────────────────────────────────►  │
   (compiled task/tier/ladder)         (bound at boot, validated)               ▼
                                                                          provider adapter
   task cold_start                                                        (anthropic | openai |
     ladder [cheap_cloud, premium]   ──walk on error/schema-fail──►       gemini | gemini_vertex |
                                                                           ollama | vllm |
                                                                           openai_compatible | fake)
```

**Four rules hold this together:**

1. **Contract first.** *What* a task is (its ladder, its `execution_mode`) sits in `ai-tasks.yaml` and
   compiles into the binary. Changing that policy is a rebuild, held by the drift gate like `crm.yaml`.
   *Which* model serves a tier is runtime config. Policy and deployment stay apart.
2. **One gate.** Every AI call (real, fake, or embedding) goes through the `ai.Router`. There is no
   second path. `--ai-fake` uses the same metered, traced Router (with the fake provider only). Two
   architecture tests fail the build if code builds a model client outside it.
3. **BYOK, declared egress.** Margince runs no model of its own. The key, the endpoint and the DPA
   belong to the customer; the `profile` names where the model may run.
4. **A trace per attempt.** One `ai_call` row per *attempt*, so every retry, step down and step up
   is visible. The served model's identity is read from the wire, and never claimed beyond that.

## The task contract

A **task** is a named AI job such as `cold_start` or `capture_classify`. The full list is
`backend/api/ai-tasks.yaml`, and [reference/ai-certification.md](../reference/ai-certification.md) lists
each task's sites. Code never picks a model; it names a task, and the Router works out the rest.

**A task is not one prompt.** The contract also names each task's **sites** (the places this build
calls the model), and whether the task ships at all. A task can have more than one site (`cold_start`
has more than one). A `planned` task has no site, no scenario and no certification record. The site is
the unit that all later counts use. A number per task would let one certified prompt stand for another
that was never measured.

Each task declares a **ladder** (an ordered list of **tiers**, each a class of model) and an
**`execution_mode`**:

```yaml
# backend/api/ai-tasks.yaml
tiers: [local_small, cheap_cloud, premium, frontier, local_large]

tasks:
  cold_start:    {ladder: [cheap_cloud, premium], execution_mode: interactive}
  site_extract:  {ladder: [premium],              execution_mode: background}
  capture_classify: {ladder: [local_small, cheap_cloud], execution_mode: background}
```

- **A tier** is a *class of model*, not a model. `local_small` and `local_large` are the tiers the
  `sovereign` profile keeps on the operator's own servers, where it moves every other rung. Under any
  other profile a tier is whatever model the routing binds. Most presets in `config/presets/` bind
  `local_small` to a hosted cloud model. Only the presets for an own server keep it local.
- `cheap_cloud` is fast and cheap and hosted. `premium` is strong hosted reasoning.
  `frontier` is the strongest a deployment will pay for.
- `home_review` uses the `frontier` model by default. To choose a different
  tier, set `task_ladders.home_review` to `[premium]`.
- Home uses low thinking on `gemini-4-hydrogen` even when the tier asks for more.
  For other single models Home uses the level set on the model. It asks for high thinking on
  `claude-sonnet-5-5` and low on other models when no level is set. A task setting comes
  first. Set both tiers in the task order to have a second provider try.
- `signal_extract` uses `premium`. Both tasks keep their tier when the budget is low
  and wait when it runs out.
- For a custom setup, bind `premium` to a provider approved to read threads.
  A saved `signal_extract: [frontier]` entry no longer selects a model. If `premium` is absent,
  the router warns at startup and refuses `signal_extract`. Home can still run on `frontier`.
- A task's ladder is its **order to fall back**. The Router starts at the first tier, and walks to the
  next on a provider error or a failed schema check. So a short failure moves down a step, and does not
  drop the call.
- **`execution_mode`** names who is waiting: `interactive` (a human, in the middle of work) or
  `background` (a worker job). It also decides what the workspace's monthly model budget does as it
  runs out (`budgetLadder` in `routeplan.go`). From 80% every task's ladder moves one tier down,
  except for the tasks in `holdsLadderWhenDegraded`. `site_extract`, whose ladder is `premium` alone, runs on `cheap_cloud`. From 100%
  an `interactive` task is pinned to `local_small`, not blocked, and a `background` task waits.
- A background wait is a **typed refusal**. The Router returns `BudgetDeferralError` (which wraps
  `ErrBudgetDeferred`) with `NextAttemptAt`, the next budget window. It does so **before any provider
  attempt or `ai_call` row exists**, so the refused attempt costs nothing and traces nothing. Each attempt
  reads the band again. So an attempt that already ran in the same call keeps its tokens and its
  `ai_call` row when a later one is deferred.

Every field of `ai-tasks.yaml`, top level and per task:
[ai-runtime-fields.md](../reference/ai-runtime-fields.md#every-field-in-ai-tasksyaml).

`make gen` compiles this into `tasks_gen.go` (and the routing shape in `config/margince.schema.json`).
The drift gate fails the build if the generated files do not match, so the contract cannot drift without
anyone seeing it. Adding a task or a site has a check list of its own:
[how-to/add-an-ai-task.md](../how-to/add-an-ai-task.md).

## Website research cost

When the first list has more links than the read can open, `site_extract/url_rank` can make
one extra request. It sends up to 128 URLs from the same site within 8 KiB, without query
strings or fragments. The reply budget is 1,024 tokens. The worker can move up to 12 links
up the list.

The paths the worker always tries stay ahead of these links. So do links whose path names a
legal notice, such as `/impressum` or `/legal-notice`. A privacy policy does not count as a legal
notice, and neither does a page under `/blog`, `/news` or an archive path.

The request may use 25% of the time the read has left. If it fails or runs longer, the order
stays the same and the read goes on.

Automatic reads can also make this call. For example, at the [Sonnet 5.5 rates](../../backend/internal/modules/ai/pricing.go),
a request with 3,000 input and 128 output tokens adds $0.00728 before caching. The actual charge
depends on the model, token use and retries.

## The routing config

The **runtime binding** says which real provider and model serves each tier, and nothing about policy.
It is the `ai.routing` **setting** (a row, not a file). Every serving role reads it from the database. So
the api and the worker cannot drift onto a different binding each, and a change needs no restart.

No role reads a routing file. `--ai-routing` and `MARGINCE_AI_ROUTING` are still accepted, so an old command line
still parses. Then they are ignored, with a warning that names what to use.

The lanes with no database are each told their model. `worker siteread` and `worker aitask` take
`--model provider:model` or `--ai-fake`, and the certification runner is given `MODEL=` and `JUDGE=`.
Each one probes one named binding. A file on the machine that had run it could never be compared between
engineers.

A new installation declares it under `seeds.ai_routing` in `margince.yaml`. It is read once, at
bootstrap; a dev stack's is in `config/margince.dev.yaml`. A running one is bound again under Settings →
AI, or through `PUT /v1/ai/routing`. The shape below is the shape of that binding.

```yaml
profile: cloud_frontier       # WHERE inference may run (the egress posture)
tiers:
  local_small: {provider: ollama,  model: gemma3}
  cheap_cloud: {provider: gemini,  model: gemini-2.5-flash}
  premium:     {provider: gemini,  model: gemini-2.5-pro}
embeddings:    {provider: gemini}
```

- **`profile`** is the location ladder: where the model may run. `eu_hosted` means a partner runs the
  model in the EU. `sovereign` means no data leaves, by the way it is built. `cloud_frontier` means a
  vendor's cloud, where the vendor serves.
- `sovereign` refuses a cloud provider. `eu_hosted` refuses an `azure_openai` binding whose Azure region
  is outside the EU; the regions of `GB`, `NO` and `CH` count as outside it. Otherwise
  `eu_hosted` and `cloud_frontier` are labels that refuse no binding on location grounds. Where a lane is
  served is the connection's choice (`only` on the broker `upstream`, or a Vertex `location`).
- **No key ever sits in the binding.** A provider names only itself, and an `api_key:` left in it is a *boot
  error*. Where the key comes from depends on who asks. A served installation reads it from the **key
  vault**.
- The lanes with no database (`worker siteread`, `worker aitask`, the certification runner) open no
  vault. They read the usual environment value (`GEMINI_API_KEY`, `ANTHROPIC_API_KEY`, …) on every run.
- **A tier may be left with no binding.** A deployment may run only some jobs. A ladder with no bound tier is
  not a start error, but it is reported. Boot warns per task, for example:
  `task cold_start: no bound tier on ladder [cheap_cloud premium]; calls will be refused`.
- **Rungs that reach one API give no failover.** A ladder can bind two or more rungs that use the same
  provider, model and endpoint. A refusal at that API then comes back on every rung. Boot and every saved
  routing document warn once per API and name its tasks. The router's own retry guard uses the same test, and
  upstream pins and the thinking level are not part of it.
- **Sovereign ladders.** The sovereign profile sends every cloud rung to a local tier
  (`profileLadder` in `routeplan.go`). That is `local_large` when it has a binding, and `local_small`
  when it has none. When `local_large` has no binding,
  a ladder of `local_small` and cloud rungs becomes one `local_small` rung and draws no warning. When it has
  one, `[local_small, cheap_cloud]` becomes `[local_small, local_large]`, two rungs. That pair gets the same
  check as any other, so it warns only when both rungs reach one API.
- `/readyz` names the AI state (`configured` | `fake` | `unconfigured`). So an operator reads the gap
  off the boot log, not off a refused call at `3am`.
- **The models that can serve a task** are the ladder plus its closure under `degrade_to`, and readers
  tend to forget the second half. The first rung of `RoutingConfig.Ladder(task)` is the rung that answers when
  nothing has gone wrong, in the order `task_ladders` gives. `ai.ServableTiers` is every rung that can end up answering: the ladder,
  then every tier that `degrade_to` reaches from it, step after step.
- An example: `draft_reply` has the ladder `[cheap_cloud, premium]`, and `cheap_cloud` moves down to
  `local_small`. So the model bound at `local_small` serves `draft_reply` when the budget runs low, while
  the ladder never names that rung.
- Any claim that "these models can answer this task" must be built from the closure. That holds for a
  certification report, or an operator's own audit of what a binding opens up. If not, it answers a
  smaller question than it seems to.

Binding a tier to a provider is an edit to *this setting*; changing a task's ladder is an edit to the
*contract* (above). Moving from Gemini to a local Ollama, or pinning a `premium` Sonnet, never touches
code. See [connect-a-cloud-model-provider.md](../how-to/connect-a-cloud-model-provider.md) and
[enrich-with-a-local-llm.md](../how-to/enrich-with-a-local-llm.md).

## The monthly budget: allowance, deferral, and resume

The budget that every call is metered against is itself a **setting** an admin can change (`ai.budget`,
`BudgetConfig` in `internal/modules/ai/budgetsettings.go`). It is read the same way as the routing
binding above: from the database, by every serving role, with no restart.

```json
{"tokens_per_full_user": 12000000, "company_monthly_tokens": null}
```

**Mode 1: `tokens_per_full_user` × active full users (the default).** The pool moves with the number of
active full users, so it goes up and down with the team, with no change by hand. With no user who counts,
the math uses one as the floor.

**Mode 2: `company_monthly_tokens`** (a fixed total, apart from the size of the team). It sets a fixed
monthly total, for example to match a cap in a contract or a limit from finance. When set, it wins over
the math, but it does not drop the value per user under it. So clearing it brings back
the earlier allowance. The limit is named in tokens, never money, because cost is priced when it is read
and is never the gate (see Cost, below).

Both figures, and their **product**, are bounded by `MaxMonthlyTokens` (`10^12`).

The bound acts in one of two ways, split by whether anyone is choosing the value now. A config being *written* is refused when
its product passes the bound (`MonthlyTokens`, on `PreviewBudget` and `ReplaceBudget`). A config already
*stored* stops at the bound (`SaturatingMonthlyTokens`). Enough full users can push a valid rate per user
past the bound. Routed spend, the status screen, and the read that `ReplaceBudget` needs before a fix
then all work against the bound, and return no error. Such a limit can only allow less than what was
set, never more.

**The band** (`BudgetBand(spent, monthly)` in `usage.go`) turns spend into one of three states. One set of
limits serves every part that asks "how are we doing". Those parts are the routing ladder, the admin
status screen, and the cost preview.

- `normal`: under 80%.
- `degraded`: 80% up to 100%; the tasks outside `holdsLadderWhenDegraded` move one tier down.
- `queued`: 100% or over, or the budget itself is zero or less. A wrong setting fails closed, never
  open.

**The budget is a soft limit.** The Router reads the month's spend before a call (`applyBudget` in
`router.go`) and records the call's spend after it returns, with nothing reserved in between. Calls that
start together all read the same spend, so each can pass a limit that together they cross. How far the spend
goes past the limit grows with the number of calls in flight and their size. From 100% a task a user waits on
still runs on `local_small`. Where that tier is a hosted model, that spend goes on with no limit at all.

Home checks the price and the token allowance before it starts. Each running Home review
counts against that allowance until it finishes. The worker checks the number of running reviews
before it reads the tokens spent. A review that just ended counts in at least one of those reads.

The [current review](../../backend/internal/compose/sellerday/store.go) supplies
Home, lead details and Worklist. A signed order settles the signature on that
copy. A separate file may still need a signature even if its name says “signed”.
Home checks the recorded signature date. A new copy or a new signature changes
the evidence. A quiet deal can reuse the last review while the reader has access.

The separate [advice history](../../backend/internal/compose/sellerday/advice.go)
keeps up to ten versions per reader, panel, subject, purpose and source.
A change of wording keeps the same history. A different question about the same
deal gets its own history. The writer checks the limit of 256 active questions
under the reader lock. A failed review leaves the last good answer in place.

Removing a source hides its advice. If the reader removes the latest answer,
an older one cannot take its place.

Each answer keeps a stamp of the access the reader had when the review began.
If that access changes, such as a new field mask or a smaller role, the page
hides the answer. Erasing a contact or lead clears all saved advice, because the
text can name a person it does not cite. Erasing a deal clears only the advice
that cites it. When the automatic grant renews, the advice moves to the new
passport. Declining the grant clears it.

The reader checks access, current facts, completed work and time on each read.
A promise keeps its date. A business deadline follows the business clock.
A meeting keeps its exact time and zone. Once advice expires, the caller can
keep a reason it checked again, with the time of the original review.

Before saving a change, an admin can **preview** a new `BudgetConfig` or routing edit against live spend.
The preview and the save share `Revision()`, a hash of the config in its standard form. A save is refused
if the stored config changed since the preview was made (someone else saved first). So it never writes
over that change without seeing it.

**A queued background task does not go away.** It becomes a lasting carrier that can resume. The carriers
are a website read (`site_read`), a company scan (`company_scan`), and a Voice-DNA build (`voice_build`),
named here by the table each sits in. The queue job kind that resumes the first two is spelled
differently (`site_deep_read`, `account_scan`); the third is `voice_build`.

A job that gets the router's deferral, or a `ProviderDownError`, back waits in the queue. Both errors
carry `RetryAt`, and the job fault path (`jobs.FaultContext`, `platform/jobs/postpone.go`) turns
such an error into a snooze until that moment. The snooze lasts at least a second and at most 15
minutes. A longer wait asks the router again every 15 minutes, so the health checks still count
it. River counts no attempt for a snooze, so the job keeps its tries. The log line is a WARN, not
an error.

A pass over many items, such as the deal verdict pass or the capture verdicts, does not snooze. It
checks `ai.IsDeferral`, ends the pass, and asks again on its next run.

Raising the allowance resumes the three carriers above at once, through `ai_budget_resume`. Any
other job asks again within 15 minutes. A transcript reading or a document reading goes back to
`queued` while its job waits. On its last try, a failure that is no wait closes the reading as
failed, with a reason.

A scheduled agent run is not a queue job, so it does not wait. It ends with its own reason: the
monthly AI allowance is used up, or the provider is down. The next scheduled occurrence starts
clean.

A route a user waits on cannot wait for a month. `compose/modelfailure` answers the deferral as a
503 with the code `ai_allowance_used_up`, and a blocked provider with a `provider_*` code.

Each carrier has its own predicate for work the budget holds back (`contacts.BudgetDeferredSiteReads`,
`companyscan.BudgetDeferredScans`, `ai.BudgetDeferredVoiceBuilds`). None of them counts work waiting on
a provider. Its count is what the list of waiting work under Settings → AI shows. That list is gated on
`ai_diagnostics:read`, which is separate from the `ai_budget:read` needed to see the allowance itself. So
a user who may only edit the budget can preview an allowance change, without an `ai_diagnostics` or
`ai_routing` grant.

A job for the whole fleet is `ai_budget_resume` (`compose/jobs_aibudget.go`). It runs once a minute per
workspace, on worker start, and at once each time the budget setting is saved (`ai_budget.updated`). So
raising the allowance resumes work that may run right away, not after a wait of up to a minute:

```
 on tick / worker start / ai_budget.updated, per workspace
   │
   ▼
 spend still at BandQueued? ──yes──▶ do nothing, try again next trigger
   │ no
   ▼
 for each deferred carrier (site read / company scan / voice build):
   1. re-derive the requester from the carrier row itself — a human
      requester for any carrier; a site read alone may instead carry
      a system lane's identity (capture auto-enrich or domain triage)
   2. re-check a HUMAN requester's authority NOW (a revoked or
      deactivated one stays parked; restoring their access is what
      makes it eligible on a later pass) — the auto-enrich case has no
      human grant to revoke, so this step is a no-op for it
   3. lock the underlying queue job. For a site read or company scan,
      refuse one that is missing, already terminal, or has exhausted
      its own attempt limit. A voice build differs: only an ACTIVE
      original goes through that same refusal check — a missing or
      terminal one instead gets a FRESH job inserted in its place,
      starting its own attempt count
   4. put it back on its queue — same requester, same attempt count
      (except the voice-build fresh-insert case above)
```

`ResumeScheduledTx` (`platform/jobs/resume.go`) is what steps 3–4 mostly run against. It locks the
`river_job` row `FOR UPDATE`, and does nothing if the job is already `running`. It returns an error, and
does not start the job again, when the job's `attempt` has already reached `max_attempts`. A resumed
job spends one ordinary River attempt like any other retry. Waiting gives no extra attempts. The one
exception is a voice build whose first job is gone, so a new one starts.

The sweep resumes a site read whose requester is a human or a system lane. `isSystemRead`
(`compose/deepreadtriage.go`) names the system lanes: the capture lane's own reads and domain triage. That one predicate
also sets the smaller page limit of a system read, so a new system lane declares itself once and resumes
too.
Company scans and voice builds know a human requester only. Any other requester fails with
`"requester cannot be resolved"`.

RBAC: reading and changing the allowance is its own object, `ai_budget`. `admin` and `ops` can change
it, `management` can read it, and nobody else sees it. It is separate from `ai_diagnostics` (counts of
waiting work, finding tiers no ladder uses) and `ai_routing` (the provider binding itself). So a
custom role can hold any set of the three. The full matrix: [reference/rbac-matrix.md](../reference/rbac-matrix.md).

`ai_diagnostics` also shows the receipt's count of machine actions it cannot place. System health's
`unplaced` source, behind the same grant, counts them by entity type and action over the last 7 days.

## The decision lane

A **decision model** answers a typed question about a structured JSON `state` with a score for each label, not
with generated text. A task whose contract says `decision: true` (`site_triage` and the two capture
verdict tasks) has a second form of each site. That form is a question and one test per label, built from the
same inputs as its prompt (see [ai-prompts.md](../reference/ai-prompts.md)).

The routing config may bind two decision lanes beside `embeddings:`, `decisions:` and
`premium_decisions:`. Each has the same `provider` / `model` / `base_url` shape. A task asks the lane
its contract names (`decision_tier` in `ai-tasks.yaml`), or the one `task_decisions` sets for it.
Without a model on that lane, the task uses its own ladder. An empty `premium_decisions:` never takes
the model of `decisions:`.

When the lane is bound, `Router.Decide` asks it first, inside the same call and rail entry. It falls back to the task's own
ladder and prompt unless every check passes, in this order:

1. **The answer stands.** The state has its secrets stripped and is capped at 48,000 bytes. The call
   has the task's [decision timeout](../reference/ai-request-settings.md). The answer must clear the **site's own**
   floor (the floor of its LLM path).

No certification row is needed, only the answer checks above.

[Certifying a site](../how-to/certify-a-decision-site.md) is advice: a measured record that an operator
trusts it by, never something `Router.Decide` reads. A row needs at least 15 kept answers
(`DecisionMinKept`). Where the bound lane's model has no row for a site, the API and worker log a
warning at start and at each routing save. It names the model and the sites. A fallback leaves its reason on the ladder's first
attempt: `decision_state_too_large`, `decision_error`, `decision_off_enum` or
`decision_below_floor`.

A decision attempt is its own `ai_call` row (`kind = decision`, tier `decide` or `decide_premium`), priced on the `decisions`
rate lane. It keeps its answer (`decision_choice`, `decision_confidence`) whether or not the answer was used.
That is because floors are set from real cases of falling back, `no_payload` tasks too. `GET /v1/ai/usage` counts
`decisions` per call.

Three providers speak the one wire, with `base_url` being the full endpoint. `jev` is the own API of TypeSafe,
and `jev_compatible` is any server that speaks the Jev wire. That is OpenRouter
([openrouter-routing-fields.md](../reference/openrouter-routing-fields.md#the-decisions-endpoint)), or a Kev, Laya or LiteLLM that you
host on your own machine. `sovereign` refuses `jev`, and holds `jev_compatible` to its endpoint rule. See
[configuration.md](../reference/configuration.md).

`gemini_decision` is the Decisions API of Google. It sends the state as `input` text and the `gemini` key in
`x-goog-api-key`, so one client speaks both forms of the wire. `sovereign` refuses it.

## The one gate: `ai.Router`

Every call ends at the Router (`internal/modules/ai`). In one pass it:

- **meters** the workspace's monthly model budget (above), and applies `execution_mode` when it is
  spent;
- **puts company context in** where the task's policy asks for it (below);
- **strips secrets** from the prompt before the request leaves the process, and again from all it
  records;
- **walks the ladder**: one attempt per rung. It moves up on a provider error or a schema failure in
  structured output, and skips a rung whose provider is blocked
  ([provider health](ai-provider-health.md));
- **traces** every attempt (below).

**Company context** is the installation's own profile (offer, ICP, voice: what the onboarding steps
confirm). It goes into task prompts as data under rules, not as free text. A request holds typed
`ContextScopes`, a `ContextFingerprint`, and byte and token estimates (`ports/model`). The scopes and the
fingerprint go into the `ai_call` trace and key the answer cache (the same prompt with different
context is a different call). The estimates show up as `/metrics` counters per task.

The whole lane sits behind the `company_context.rollout` switch in `margince.yaml`, which can turn it
off. Its steps are ordered `off < read < tasks < onboarding` (default `onboarding` = all the way on;
`compose/companycontextrollout.go`).

The form with no database, `ai.NewLocalRouter`, serves the same seam for each offline `fixture` and the
certification lane. `--ai-fake` binds the offline fake *through the Router*. So dev and test run the
same metering, tracing and budget path that production does. `TestNoModelClientOutsideTheGate` and
`TestOneModelPathPerRole` (in `backend/gates/arch_test.go`) hold that as a fact of the build.

### Each rung has its own deadline

**Every ladder rung runs under its own deadline.** The rung's context is the caller's, with the task's
attempt timeout on it. So one slow host spends at most its share, and the walk still reaches the rung
above. A call that its deadline stops is recorded with the `timeout` sentinel.

A task a user waits on gets a shorter deadline. It is built from the `p95` latency of the slowest cloud model of its own route
in a `certified` or `supported_degraded` record. It holds when each step of its route is a cloud model such a record measured. A task whose time grows with
its input keeps 300 seconds, as `latency_scales_with_input` in `ai-tasks.yaml` declares.

A task held to the shorter deadline also has a bound on all its calls together. So the retries and steps up of one answer cannot keep
the user for many minutes. A background task keeps 300 seconds on each call and no bound. How the numbers
are built, the limits an admin may set, and the call figures:
[ai-request-settings.md](../reference/ai-request-settings.md).

## Tracing: what certification counts

Every attempt writes one `ai_call` row (migration `0100`), not one row per final answer:

- `logical_call_id` groups the attempts of one call; `attempt` orders them; `is_terminal` marks the one
  the caller was given. Every retry, step down and step up is visible; metrics count final rows only.
- **`served_identity_source`** labels how the served model's identity was learned. `response` means the
  provider reported it on the wire. `echo` means a general endpoint in the OpenAI shape sent back the id
  that was asked for. `configured` means everything failed and the binding was used. A model can never
  *claim* a source of higher trust than its adapter has proved.
- **The config snapshot** for each call is keyed by hash in `ai_call_config` (task contract hash + routing config hash).
  It holds the fixed facts of the build and the deployment, never a key or a prompt.
- **Company context provenance** goes on the same row (migration `0102`): the context scopes and
  fingerprint that shaped the prompt. So "what did the model know about us" can be answered per
  attempt.
- Embedding calls are traced too. A new one keeps no payload, as the `embed` row of
  [ai-egress.md](../reference/ai-egress.md) says. The privacy retention check removes their rows after
  90 days. When the installation is set to delete nothing, the check skips an older call that still
  has a payload row, so that row stays.

The write path is the standard one (`ai_call` + `ai_call_payload` in one `WithTx`). So a trace
is written and audited like any domain row. See [write-backbone.md](write-backbone.md).

## Cost — the meter collects tokens, a rate table prices them

Model use is on the customer's own provider bill, so cost is **there to look at, never a gate**. It is a
labeled number shown *about* their spend, while the budget guard above stays in tokens. The write path
follows that. The meter and `ai_call` collect **tokens only** and know nothing about money. Price is
worked out *when it is read*. So a fixed rate corrects every figure, and nothing extra sits on the path of
a model call.

```
 WRITE (tokens only)                      RATES (fx_rate-style)            READ (priced on demand)
 ──────────────────                       ────────────────────            ───────────────────────
 ai_call: tokens_in / cached_tokens       ai_model_rate                   • /ai/usage  → actuals   (phase 1)
          / cache_write_tokens              per (provider, model, day)     • backfill preview → estimate (phase 2)
          / tokens_out  (per attempt)       4 micro-USD/MTok components          │
                                            input · cache_read ·                 └─ cost = uncached_in×in + cached×read
                                            cache_write · output                          + cache_write×write + out×out
```

- **The rate table (`ai_model_rate`).** It has workspace scope, with one row per
  `(provider, model, effective_date)`. It is keyed on the *real model that served*, not the tier, so
  binding a tier again keeps its rates.
- Each row is four whole number prices in **micro-USD per MTok**: input, cache read, cache write,
  output. A cache price of `0` means the vendor publishes none (no lower price, no extra charge). So those
  tokens price at the input rate, not as free.
- Finding a rate works like `fx_rate`: the latest row dated on or before the call's day wins. A price change is a
  *new* row, never an edit. Local providers get rows that are all zero, so a local call prices as a
  real `0`.
- **Not priced is not free.** A call whose model has no rate row is *not priced*. It is still counted
  and shown, but flagged as different from a real `$0`. Changing a price is a single insert; no rebuild.
- **One formula, three users.** The price math over the four parts is written once, as `PriceCall`.
  `/ai/usage` reports **actuals** through `RateStore.CostReport`. That is SQL that mirrors the same math,
  row for row, to price a whole window in one query.
- `/ai/usage/summary` gives the month's total for the agent rail. `Meter.MonthSpend` reads the same
  priced lines as the report (`Meter.pricedDays`) and adds up the cost each line shows
  (`lineCostMinor`). It does not price the whole month at once, because that can round to a different
  figure than the lines a reader sees.
- The backfill preview and the certification record both call `PriceCall` directly, for an **estimate
  before the run** and a cost stamp per run. With one formula, the numbers cannot drift.
- **The estimate before the run (`compose/costestimate`).** The same estimate told as one story from
  start to end is in [mail-history-import.md](mail-history-import.md). That story covers the consent
  screen, the scope count, and the spend that comes after the import ends. The formula is here.
  Before a backfill runs, the preview estimates its cost as `Σ per-task (per-unit cost × expected units)`:
  - **Cost per unit** comes from the last 7 days of `ai_call` history, grouped into
    `(task, tier, provider, model)` groups. Each group is priced at the model that *will* serve it now.
  - That is the model that served it, if that model is still bound. If not, it is the current binding of
    the group's tier, so a new binding changes the price at once. If that tier now has no binding, it is
    the head of the ladder.
  - **Expected units** come from what the connection's completed backfill runs found. They cover messages
    to sort, contacts to enrich, senders and threads to rule on, and records to embed. A run measures its
    own yield as it pages.
  - **Mail already stored is not priced.** A completed run stores the messages it captured, and a
    re-import or a wider window replays them without AI work. So the preview prices only the messages
    beyond that captured count. Skipped and failed messages stay priced. The captured count is a total,
    not a check of each message, so a window it covers in full is labelled `heuristic`.
  - The counterparty resolver reports whether an `ensure` call *made* a contact or company, or matched rows
    that already existed. Those counts commit in the same statement as `scanned`/`captured`, so a page
    that fails to commit counts nothing.
  - **With nothing to price from, it says so.** With no history it falls back to a priced floor based
    on the shape of the work, and labels the estimate `heuristic` (not `observed`).
  - If the whole preview would not be priced, it *hides* the cost field and does not show a false `0`.
    A failed cost read moves it down to a plain count of messages. It never blocks the consent flow.

  The estimate counts low in two known places. The contact and company counts hold only what a run's own pages
  made.

  The tier gate may hold a sender back. The verdict engine then decides that sender long
  after the page, and the contact it may make in the end belongs to no page. So a run that made nobody reports
  `ratio unavailable`, not zero contacts. That sets the enrich line to its `heuristic` floor, and does not
  quote $0 as if it were known. And the `cold_start` floor counts message embeds only, because contact and company
  embeds would quote too high at its unit size of a full email.

## How a binding proves it is good enough

A task names a contract, and the model behind it can be swapped out. So you can **certify a model for a
task** before you trust it. The cert lane (`compose/aicert`) turns more than one run, with the cache
off, into one verdict (`certified` / `supported_degraded` / `not_supported`). The verdict is saved as a
committed JSON record. It is scored per site, with the production request builder and validator.

How a grade is made, what a record claims and when it goes stale: [ai-certification.md](ai-certification.md).
The generated page per site: [reference/ai-certification.md](../reference/ai-certification.md).

Each run reports one of four results (`accepted`, `wrong_answer`, `invalid`, `abstained`). The record
names the scope it covers (`full_invocation` > `single_turn` > `single_call`). A pinned rubric judge on
its own `cert_judge` binding, never the candidate's, scores quality 0–100. Nothing here gates a merge:
`make e2e-ai-report` reports each shipped site's record as current, partial, stale or `absent`.

A stale record is an old measure: something it measured (a scenario, or the prompt the product sends)
has changed since. A missing record makes no claim. A partial record is current for the scenarios it
measured, and silent on the rest. Each scenario has its own stamp (`aicert.ScenarioStamps`, which
`FoldScenarioStamps` turns into the task's `PromptVersion`). So adding a scenario marks the record partial (for
example 9/10), and leaves the other results current.

The fixed census gates do block. They refuse a shipped task whose site nobody wrote, a site the contract
never declared, and a planned task someone built. They also refuse a site with no certification case,
and a closed answer kind that no scenario asks a model for (`TestEveryClosedAnswerKindCarriesAScenario`).

Every field of a scenario file under `internal/compose/aicert/corpus/`:
[ai-runtime-fields.md](../reference/ai-runtime-fields.md#every-field-in-a-scenario-file).

The full steps: [how-to/certify-an-ai-model.md](../how-to/certify-an-ai-model.md); adding a task or site:
[how-to/add-an-ai-task.md](../how-to/add-an-ai-task.md); writing the case that certifies one:
[how-to/write-a-certification-case.md](../how-to/write-a-certification-case.md).

## Overrides from a unit

A unit may change the system text of one site of a core task, and add optional answer fields. It states this as
data in its file `ai-task-overrides.yaml`.

`gen-composition` checks each entry when it builds. The site must say `overridable: true`, the entry needs a
reason, and only one unit may change a site. A task with `decision: true` may not mark a site that way. Its decision
model is asked first, and no override reaches it.

The boot registers the entries. The router applies one to a request that names the same task and site. It does so
before the cache key and the provider call.

The user message, the parser, the floors and the routing stay core's. A call to a changed site logs the unit, the
content hash and the reason. If an entry cannot be applied, the call keeps the core request.

How to write one: [override-a-core-ai-site.md](../how-to/override-a-core-ai-site.md).

## Reference

| What | Where |
|---|---|
| Task contract (tasks, tiers, ladders, budget rule, status, sites, context, cost unit) | `backend/api/ai-tasks.yaml` → `tasks_gen.go` (through `tools/gen-aitasks`, `make gen`) |
| Site census (which sites this build ships, and the case that certifies each) | `internal/compose/aitaskregistry.go` (`NewTaskCensus`) · `internal/compose/aitasks` |
| The runtime binding (tier → provider and model, profile) | the `ai.routing` setting, seeded from `seeds.ai_routing`, changed under Settings → AI. Shape declared under `$defs.aiRouting` in `config/margince.schema.json` |
| BYOK keys | one stored secret setting per provider (`ai.provider_keys_<provider>`), sealed in the key vault and set under Settings → AI → AI models → Providers. The usual environment values (`GEMINI_API_KEY`, `GEMINI_VERTEX_SA_JSON`, `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `OPENAI_COMPATIBLE_API_KEY`, `TYPESAFE_API_KEY`, `JEV_COMPATIBLE_API_KEY`) win over the vault and lock the key; they are never sealed |
| Site overrides | `internal/modules/ai/siteoverride.go` · `siteoverrideschema.go` |
| The gate | `internal/modules/ai`: `ai.Router` / `ai.NewLocalRouter`; `--ai-fake` flag |
| Decision lanes | `decisions:` and `premium_decisions:` in the routing setting · `Router.Decide` (`decideroute.go`) · certified rows in `decisioncert_gen.go` |
| Certification shown per task | the AI admin screen reads each task's grade and each candidate's verdict from `taskgrades_gen.go` through `ai.CertificationFor`, the rule `make e2e-ai-report` prints. `make gen` writes the table from the committed records. A binding is never refused for its verdict |
| Providers | `anthropic`, `openai`, `gemini`, `gemini_vertex` (built in; `gemini_vertex` is the `gemini` wire on Vertex AI, bound by `location`), `azure_openai` (the OpenAI wire on an Azure resource, bound by an Azure region) · `ollama`, `vllm`, `openai_compatible` · `fake` · decision lane only: `jev`, `jev_compatible`, `gemini_decision` (`providerregistry.go`) |
| Tracing | `ai_call` / `ai_call_payload` / `ai_call_config` (migrations `0088`, `0089`, `0100`, `0102`) |
| Cost rates | `ai_model_rate` (per provider and model, dated, micro-USD) · seeded by `SeedModelRates` |
| Pricer (actuals) | `PriceCall` + `RateStore` (`internal/modules/ai`) → `/ai/usage` `cost_est_minor` |
| Estimate before the run | `internal/compose/costestimate` (backfill preview `estimated_cost_minor` + `estimate_quality`) |
| Monthly budget setting | `ai.budget`: `BudgetConfig` (`internal/modules/ai/budgetsettings.go`); RBAC object `ai_budget` |
| Budget deferral | `BudgetDeferralError` / `ErrBudgetDeferred` (`internal/modules/ai/budget.go`) |
| Deferred carriers & resume | `site_read` / `company_scan` / `voice_build`, each with a `BudgetDeferred*` predicate; resumed by the fleet job `ai_budget_resume` (`internal/compose/jobs_aibudget.go`) through `ResumeScheduledTx` (`internal/platform/jobs/resume.go`) |
| Company context | `companycontextprompt.go` (compose) · switch `company_context.rollout` (`margince.yaml`, `compose/companycontextrollout.go`, migration `0105`) |
| Boot and `ops` surface | `/readyz` AI state; a boot warning per task for a ladder with no bound tier, and one per API for a ladder whose rungs reach one API |
| The certification lane | `internal/compose/aicert`: `make e2e-ai`, `make e2e-ai-report` |

**See also:**

- [agent-surface.md](agent-surface.md): what agents do with a call.
- [ai-activity-rail.md](ai-activity-rail.md): how a call reaches the rail a rep watches.
- [authorization.md](authorization.md): the admission gate.
- [handbook/settings.md](../handbook/settings.md): the Monthly AI allowance page for admins.
- [how-to/connect-a-cloud-model-provider.md](../how-to/connect-a-cloud-model-provider.md),
  [how-to/enrich-with-a-local-llm.md](../how-to/enrich-with-a-local-llm.md),
  [how-to/certify-an-ai-model.md](../how-to/certify-an-ai-model.md),
  [how-to/add-an-ai-task.md](../how-to/add-an-ai-task.md),
  [reference/configuration.md](../reference/configuration.md).
