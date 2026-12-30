<!-- prose:plain -->
<!-- describes: backend/internal/modules/agents/registry.go backend/internal/modules/agents/toollist.go backend/internal/modules/agents/inputrequired.go backend/internal/compose/agentgate.go backend/internal/modules/agents/runner backend/internal/modules/ai/selectbrain.go backend/internal/modules/ai/router.go backend/internal/modules/ai/budget.go backend/tools/gen-agentcontract backend/internal/compose/agentbundle backend/internal/platform/workarea backend/internal/compose/workareaseam.go backend/internal/compose/hometools.go -->
# The agent surface & the model runtime

How AI agents *act* inside Margince, and what *runs the model* behind them. The write path covers how
data changes; here we look at the other side, how a proposal becomes a checked action. The rules that
govern it (the autonomy tiers, passports, and the one admission gate) are in
[authorization.md](authorization.md). What follows is what the agent *does* and how the model runtime
is put together. Which actions an agent may take at all is
[An agent does what its user does](../principles/an-agent-does-what-its-user-does.md).

## Two callers, one gate

An agent reaches the tool surface in one of two ways, and both go through the same registry and the
same admission gate. No path skips the gate.

- **Your AI assistant**: an AI tool a user connects over MCP (`/mcp`, Streamable HTTP on the api),
  acting under a passport.
- **The night helpers**: our own runner, the reason, act, observe loop that runs on its own while the
  team sleeps. They are part of Margince AI.

Both call every action through `agents.Registry.Invoke`, which admits each call through `platform/auth`
(**scope ∧ seat ∧ tier**) before any handler runs. A 🟢 call runs and is audited; a 🟡 call stages an
approval that a human must confirm first. Both callers share the gate because both call the same
registry, so nothing else has to keep them in line.

Most verbs that change data run on their own (🟢). `enrich` stages for approval (🟡), because the model
names the URL the server fetches. The reason, and how an installation sets a verb back to 🟡, is in
[authorization.md](authorization.md#autonomy-tiers--how-agent-actions-are-governed---).

A passport is also a REST Bearer credential, and REST governs it as MCP does. On REST too, 🟢 changes
run on their own and 🟡 ones stage for approval. Both stay inside the current seat and RBAC of the human
who granted the passport. Every call checks the credential again, so a revoked passport stops on the next tool call,
not at the next login. What a passport holds: [authorization.md](authorization.md#what-a-passport-is).

A route marked `served_by: registry` runs its tool through `Registry.Invoke`, so the tool admits,
stages and redeems the call as on MCP. On such a route the `Idempotency-Key` and `X-Approval-Token`
headers become the tool's `idempotency_key` and `approval_id` (`internal/compose/toolroutes.go`), on
the write routes that declare them. The key is then the tool's, held per caller and tool rather than
per path. So one key on two records of one tool answers `409`, and a key spent over MCP replays on
REST.

**Routers.** A client counts tools against one budget for every server it connects, so look-alike tools
are published as one. A router (`internal/modules/agents/router.go`) is a listed tool that runs as one of
several hidden tools, picked by an argument: `change_state` with `action: promote` runs as
`promote_lead`. `Registry.InvokeServed` picks the hidden tool before anything else runs.

So the gate, the approval and its later use, retry keys and MCP Tasks all see the name of the hidden
tool. That name is the approval kind and the contract verb, and a router changes neither. `tools/list`
leaves a hidden tool out, and an MCP client that calls one by name is told no such tool exists
(`agents/unoffered.go`). A scheduled run still calls one by name when its agent lists it. Two are hidden
with no router:
`progress_deal` does what `advance_deal` does, and `relink_activities` what `relink_thread` refuses to.
`TestThePublishedToolCountStaysUnderItsCeiling` holds the count.

A router's `action` enum lists every action, but its input schema may name fewer arguments. On a router
that `read_workspace topic=actions` describes, only the actions the use-case lane uses keep theirs. That is
an action a scenario requires, or one a recorded MCP run called.
`listedActions` in `internal/modules/agents/routerlisting.go` names them.

Only the MCP `tools/list` leaves arguments out (`Registry.ForListing`); the in-app runner keeps every
one. A model reads any other action's arguments from `read_workspace topic=actions`, and the server
instructions tell it so. That catalog lists only the routers and actions the caller's own `tools/list`
offers. A call still hands every argument to the hidden tool, which checks them against
its own schema.
`TestTheToolListNamesTheArgumentsOfEveryActionTheLaneUses`
(`internal/compose/mcpe2e/listedactions_test.go`) holds the set to the scenarios and the recorded runs.

**Files on MCP and REST.** A passport lists a record's files and uploads one over MCP
(`list_documents`, `attach_document`) or over REST (`listAttachments`, `listCompanyDocuments`,
`listDealDocuments`, `uploadAttachment`). An upload carries the whole file in its input, and two
places keep a call's input. An approval stores it in `approval.proposed_change`, and a run stores each
step in `agent_run.trace`. So an upload is 🟢 with no staging path on MCP or REST, and the REST gate
refuses to stage one (`internal/compose/agentcommandauto.go`).

MCP and REST take the same upload inputs: the parent record, which may be an `activity`, and an
optional `contract_id`. The store checks the contract as it checks one a human names.

`agents.AttachLimit` (`internal/modules/agents/tools_documents.go`) sets one file size limit for an
agent on MCP and REST. It is what one MCP request carries inline, or the operator's attachment limit
when that is smaller. A human's upload keeps the route's own limit. An agent reads a file through
`list_documents` by naming its `id`, or through the file actions of `read_details`. The answer is
`content_base64`, up to `agents.MaxInlineFileBytes`; `routeAnswer`
(`internal/compose/routeverbseam.go`) refuses a larger file.

A UTF-8 `text/*` file also answers as `content_text`. An agent attaching a text file may send it the
same way, as `content_text`, instead of base64. A model with no shell writes base64 by hand, and drops
letters doing so.

`TestNoAgentLoopAttachesAToolThatCarriesAFile` (`internal/compose/agentcatalog_test.go`) fails when a
scheduled agent's tool list names any tool whose input bound is over 1 MiB. The size and type bounds
are in [configuration.md](../reference/feature-settings.md#uploads).

## The reason-act-observe loop (the night helpers)

The runner (`internal/modules/agents/runner/`) is where the model proposes and the tool surface decides.
Each turn of the loop:

1. **Limit checks first**: each run has three hard limits. They are clock time, a **step budget**
   (`MaxSteps`, default 40), and an **output token budget** (`MaxOutputTokens`, default 50 000).
   Reaching one ends the run with a lower status. So one run that no human watches cannot use the
   whole model budget of the workspace.
2. **Reason**: one model call (`brain.Complete`).
3. **Parse** the proposed step. The protocol needs one of `tool` or `final`, never both. Bad output
   tries again with a note on what was wrong. After 3 bad steps in a row, the run ends with a lower
   status. It returns the part it reached (`partial: true`, `steps_completed`).
4. **End**: a `final` step completes the run.
5. **Act**: `registry.Invoke(tool, args)` (the *only* path the runner has to an action).
6. **Observe** the tool's result:
   - a **🟡 refusal** *pauses* the run on the staged approval (`awaiting_approval`); it never blocks;
   - a **scope or budget refusal** goes back to the model as something it *observed*, so the model plans
     again inside its rights;
   - a **success** is observed and the loop goes on.

**Resume:** when a human approves, the run sends the *same* staged call again, with the approval id.
When the human rejects it, the run observes "plan again without it." **Grounding** content put into
the run is marked as data to read, never as orders to follow (a guard against prompt injection). The
runner reaches records only through the registry, so the gate decides read or write; the loop
itself does not.

## Who asks first

Some acts cannot be taken back from the chat, such as a send, a merge or an archive. The contract marks
their tool `ask_user_first`. Who acts on that mark depends on the surface.

- **Your AI assistant, over MCP.** `DescribeForClient` (`internal/modules/agents/toollist.go`) adds a
  line to the tool's description: get the user's yes before the call, unless they asked for it. The
  server cannot check that the model asked. A change to many records also asks for its go-ahead in a
  chat form, when the client can show one ([mcp-protocol.md](../reference/mcp-protocol.md)).
- **The runner of the night helpers.** No one is there to answer, so the run is never told to ask. Its tool list
  carries each tool's own text, with no line from `DescribeForClient`. It calls `Registry.Invoke`
  directly, and only the MCP server sets a call up for a form. So no form can reach a run, and a change
  to many records goes ahead as it does for a client that cannot show one.

A tool marked `WaitsEvenForItsUser`, called from a live MCP conversation, asks its user there. It needs the
signing key and Redis.
The first call changes nothing and answers a preview and a `confirm_code`. The same call with that code runs
once (`internal/modules/agents/confirmcode.go`). Only the MCP `Dispatcher` arms this, so REST calls and the
runner still stage into the inbox. The code is offered only where `ReleasableByCaller` says the passport could
release the call itself.

A change that cannot be undone still waits in the inbox for a colleague. So does a
call from a passport with no OAuth connection, or on a deployment without the signing key or Redis. When Redis
cannot answer as the code is spent, the call is refused and runs nothing.

Three things bound a run instead. Its passport holds its scopes, the work it may touch, and its user's
grants and seat. Its catalog entry names its tools, and the tier decides the rest. The runner marks both fresh and resumed work as having nobody there. `auth.TierFor` makes
every tool with the `send` scope wait for approval, even on the user's passport.

A human decision releases only the staged call. Routine writes still run at once.
A tool marked `WaitsEvenForItsUser`, such as `enrich`, also stages and pauses the run.

`TestTheLoopAgentIsNeverToldToAskItsUser` (`internal/compose/agentaskfirst_test.go`) runs the runner
over the registry with every tool that asks first, and fails if that line reaches the model.

## The model runtime

Behind the `ports/model` seam (`Client { Complete / Stream / Embed / Caps }`), config sets the model
choice. `internal/modules/ai/` owns it:

- **`SelectBrain(cfg)`** turns one binding (the `ai.routing` setting) into a `Client`: "offline fake ↔
  API key ↔ local, one line." Providers:
  - **`anthropic`**, **`openai`**, **`gemini`** (the cloud default we ship), and **`openai_compatible`**
    (any vendor that speaks the OpenAI wire shape, bound by `base_url`): cloud **BYOK**. You give the
    key; the product runs no model of its own.
  - **`ollama`** and **`vllm`**: adapters for a local machine you run
 (`LocalOnly`, which may serve the
    sovereign profile, where no data leaves the machine).
  - **`fake`**: a fixed offline client that every test drives. It records each outbound payload
    *after* stripping, so tests can check what would leave the process.
- **The Router**: tasks name *tiers*; each tier points to a bound client; the budget guard changes the
  route *before* the call; every call is metered. **Callers never pick a model.**
- **The `SecretStripper`** runs over *every* outbound payload and removes secrets for good: API keys,
  tokens, private keys, password values (→ `[SECRET-REMOVED:<kind>]`). It guards secrets only and does
  no PII filtering. Names, emails and phone numbers pass through. The location ladder and the erasure
  engines handle privacy, and the sovereign profile blocks all data from leaving.
  - It covers the text lane only. An attached file goes in the payload as `base64`, and the rules
    match the text of a secret. So the stripper does not find a credential *inside an attached file*.
    The same file sent as text is cleaned. Attaching a document sends its bytes as they are.
- **Metering & budget**: `ai_usage` adds up counters per workspace, day, task and tier, against a
  **monthly token budget for the workspace**. This is a different limit from the per-run step and
  output token limits above, which stop one run that goes too far.
  - At 80% use or more, the router moves a tier one step down. At 100% or more, **background** tasks
    wait with a typed `BudgetDeferralError` before any provider call or trace row. It wraps
    `ErrBudgetDeferred`, and it holds `NextAttemptAt` (the next budget window).
  - **Tasks a user waits on** move down to `local_small` and do not block the user in the middle of
    work. Only model calls sit behind this error; core CRM work never does.

## Automations & MCP transports (in brief)

- **Automations** (`/v1/automations`) set up the closed catalog of the workflow engine per workspace.
  Only humans may change them, and the store checks that again on the `automation` RBAC object. (The
  workflow engine itself is in [who reads the events](write-backbone.md#5-the-consumer-side--groups--dedupe).)
- **MCP** serves the tool surface at `/mcp` on the api: one registry, one admission gate, one audit
  stream, one transport.
  `tools/list` is filtered per caller on the passport's **scopes**, the **seat** of its user and
  that user's **grants**. A read seat is offered only read tools. A tool, or one action of a router,
  is offered only when the user holds every check its call was measured to ask
  ([mcp-tool-roles.md](../reference/mcp-tool-roles.md#what-each-call-needs)).

  A router that picks its action from an `action` list has that list, its tier, description,
  arguments and result shape cut to the actions left. A router that reads its action from the
  arguments has no list to cut. It stays listed whole while one of its actions is left. A router with
  none left is not listed, and a verb with no measured row stays offered.

  The filter changes only the list. A scheduled run may choose any tool its passport's scopes and its
  user's seat allow, whatever the user's grants. The gate still checks each call: the grants, row
  scope and the arguments.

  The list also drops a tool, or a router action, in a group the passport's `work_areas` leave off.

- **`work_areas`** hold a passport to the groups of work its human chose, checked in three places.
  `Gate.Admit` checks them after its per-call read of the passport, so a change binds a run or a
  session from its next call. A verb whose operations sit in several groups is admitted while one of
  them is on. The record type a call names then narrows it to one group.

  The REST gate holds each route to its one operation's group, and that includes a tool's own
  in-process call. Work an agent queued is made again with the passport's `work_areas` as they stand
  when it runs. The table is `backend/internal/platform/workarea/workareas.json`, written by the
  test that writes [mcp-parity.md](../reference/mcp-parity.md).

  The catalog itself: [reference/agent-tools.md](../reference/agent-tools.md).
  Connecting: [how-to/connect-an-mcp-client.md](../how-to/connect-an-mcp-client.md);
  making the passport: [how-to/mint-a-passport.md](../how-to/mint-a-passport.md).

## The Margince skill: the contract an AI tool reads

An AI tool that calls the REST API with a passport learns the API from the Margince skill. The API
serves it as a ZIP at `GET /v1/agent-bundle`; the steps are in
[how-to/mint-a-passport.md](../how-to/mint-a-passport.md#give-the-passport-to-an-ai-tool). Its
`openapi.yaml` and `INDEX.md` are cut from `backend/api/crm.yaml` by `backend/tools/gen-agentcontract`,
which `make gen` runs and `make drift` checks. The cut follows the gate, so the file lists only what a
passport can reach:

- An operation stays when its `x-agent-access` is neither `human-only` nor `auth-bootstrap`, and its
  security admits `bearerAuth` alone. Any other operation refuses every passport, so listing it would
  send an agent to a refusal. The gate lets an agent change data only through an operation with a
  tool policy, its `x-mcp-tool`. Every such operation outside those two classes has one, because
  `backend/tools/gen-agentpolicy` refuses to generate without it.
- Its security keeps only `bearerAuth`, and so does `components.securitySchemes`, because an agent
  that reads the skill holds a passport and nothing else.
- A description keeps only its text up to the first blank line. A sentence that reads as a note to
  the contract's developers is cut, and so is such a note inside `( )`. Such a note is a decision
  label, a spec path, an `x-*` key, SQL or a storage table name. An agent reads every description as
  a fact about the API, and those notes are about the build.
- What the `x-*` keys say about a call is written into its description in words. That is the
  passport permission it needs, whether it waits for approval, and whether it waits on a model. Then
  every `x-*` key is stripped.
- `servers` is left out. The API fills it in when it serves the ZIP, from the address in
  [configuration.md](../reference/programs.md#public-base-url), so one build serves every install.

The two guides, `README.md` and `SKILL.md`, are templates in `backend/internal/compose/agentbundle/`.
`TestTheEmbeddedFilesCarryNoDeveloperNote` there fails when a developer note reaches the generated
contract or index.

## Open gaps

- **A passport's share of model tokens only warns.** The admission gate meters each passport's writes,
  calls that send something out and total calls (`platform/agentvolume`). Going past one of those stops the agent
  or asks the human who granted the passport. The cost counter, its share of the workspace AI budget,
  refuses nothing: past the share, the answer has a warning. So only the workspace budget limits what
  one passport spends on the model.

## Where to go next

- The gate, autonomy tiers, and what a passport is: [authorization.md](authorization.md).
- Where the resume trigger of the runner comes from (the `approval.decided` event):
  [write-backbone.md](write-backbone.md).
- What each module owns (`agents`, `ai`): [reference/modules.md](../reference/modules.md).

## Trying Home with one assistant

An evaluator builds a separate registry with
[`NewHomeEvaluation`](../../backend/internal/compose/hometools.go) for one passport.
The ordinary tool list stays the same. A passport limited to part of the work
cannot use these tools. Revoking a passport stops the next read.

The assistant can read changes on its user's deals, list available panels
and preview a preset. Each page starts from the reader's current list. The total
counts only deals on that list. Reading a change runs no model. Reading job
outcomes also requires permission to see job health.

Saving a preset requires write access and the reader's approval. The proposal
shows where each panel will go. A later edit makes the preview stale.
The assistant needs a new preview and approval before it can replace that edit.

Use the time of the last visit to narrow the list. If the order or content changes
between pages, start again. These tools cannot run a job, send mail, call a tool
from an extension or edit a deal. Closing the session drops pending approvals.
