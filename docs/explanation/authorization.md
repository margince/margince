<!-- prose:plain -->
<!-- describes: backend/internal/compose/briefmailjobs.go backend/internal/compose/weeklymailjobs.go backend/internal/compose/routineclaim.go backend/internal/modules/identity/authority.go backend/internal/compose/sendbasis.go backend/internal/compose/sendbasishold.go backend/internal/compose/dealownernotify.go backend/internal/compose/jobs_approvalownernotice.go backend/internal/platform/auth backend/internal/platform/database/storekit/hiddenrows.go backend/internal/shared/kernel/principal backend/internal/compose/agentgate.go backend/internal/modules/identity/passport.go backend/internal/modules/identity/meresponse.go backend/internal/modules/identity/roster.go frontend/src/lib/settingscatalog.ts frontend/src/features/settings/settingsnav.tsx backend/internal/platform/database/database.go backend/internal/compose/dbrole.go scripts/check-rls-store-path.sh backend/api/crm.yaml backend/internal/modules/contacts/contactcasedecide.go backend/internal/modules/contacts/contactcasesettings.go backend/internal/modules/contacts/duplicatepairmerge.go -->
# Authorization & access control

How Margince decides who may do what, and where that decision is made. You may look for the auth check in
an HTTP handler and not find it. The check is at the entry point of the store or service. The
transaction seam and the grants of the app role are the last guard under it. This is a design
decision.

A record link for a feature that is on has a limited public card: its name, type and short context are readable without a session.
The public card edge binds a system principal only for that projection. It cannot reach the signed-in router.
The full record still needs the reader's session and record access. See [Sharing record links](../handbook/sharing-record-links.md).

## Why authorization lives below the handlers

Most web apps gate authorization in the HTTP layer: a middleware checks the permission, and all that is
behind it trusts the caller. This code base does not, because HTTP is one caller among many. The same
module code is reached by:

- the REST surface (`internal/compose/server.go`),
- the MCP tool surface (`/mcp` on the api),
- agent runs (the runner of the night helpers, acting under a passport; see [agent-surface.md](agent-surface.md)),
- workers (retention, the job that checks data still agrees, the close date sweep, the readers of the
  outbox relay),
- compose flows (briefs, reports, exports, enrich).

A check in HTTP middleware guards one of those paths; every other caller becomes a way around it. So the
check sits at the boundary all of them cross: the entry points of the module's **store** (CRUD modules)
or **service** (engine modules).

## Who is calling: the principal and the three transports

Every request holds a **principal** (`shared/kernel/principal`). That is its type (human, agent,
connector or system), its identity, its seat, its scopes, and, for agents, the human it acts for. A
caller reaches `/v1` or the tools in one of three ways, and all three get the same admission and RBAC:

| Caller | Transport | Credential |
|---|---|---|
| A **human** | web app / HTTP | the `crm_session` cookie (from `POST /v1/auth/login`), `Secure; HttpOnly`, see below |
| An **agent** | REST | `Authorization: Bearer mgp_…` (a passport) |
| An **agent** | MCP (`/mcp`, Streamable HTTP) | `Authorization: Bearer mgp_…`: a passport made directly, or one the OAuth handshake gave out for the scopes the human picked on the consent screen |

(No request names a tenant. One installation serves one company, and the admission middleware binds
that one workspace itself before any handler runs.)

**Calling `/v1` as a human from a shell.** `crm_session` is set `Secure`, so a cookie jar will not send
it again over plain `http`. `curl -c jar -b jar` against a dev stack sends no credential. Every call then
answers 401, which looks like an auth bug. Read the value out of the login response, and pass it by hand:

```
token=$(curl -sS -i -X POST http://localhost:8080/v1/auth/login   -H 'content-type: application/json'   -d '{"email":"…","password":"…"}' |
  sed -n 's/^[Ss]et-[Cc]ookie: crm_session=\([^;]*\).*/\1/p')

curl -sS http://localhost:8080/v1/me -H "Cookie: crm_session=$token"
```

There is no Bearer token for a human. `Authorization: Bearer` is the agent's credential, and a
session of a colleague cannot be swapped for a passport. An agent that calls the same routes uses its
passport, and skips all of this.

### What a passport is

A **passport** (in full, an *Agent Seat Passport*) is the credential an AI agent uses on both agent
transports. It is a Bearer token with scopes, an end date, and a way to revoke it (a string that starts
with `mgp_`). A human makes it for an agent (`POST /v1/passports`, signed in by session, `human-only`).
Two things make it safe:

- **An agent stays below its human.** It never has more rights than the human who made it. Its rights are the passport's scopes (`read`,
  `draft`, `write`, `send`, `enrich`), cut down to what the current RBAC and seat of the granting human
  allow.
- **It is checked again on every call**, and the human's seat and RBAC are worked out again each time.
  So revoking the passport (or giving the human a lower role) takes effect at once. That includes an MCP
  session that is already connected.

Before a call enters Approvals, `approvals.Service.StageAgentCall` checks the grants and access of the agent to each record it would change.
Send checks use the same code as sending mail. Before a human approves, the service checks the agent again, including its scope, seat and `work_areas`.
A refusal leaves the approval pending. Spending an approval still runs the call's normal checks.

A passport also holds its `work_areas`: every group of work, or the groups its human chose. Scopes say
what kind of act an agent may do, and `work_areas` say where. `Gate.Admit` reads them with the seat and
RBAC at every call, and refuses a call outside them with `scope_exceeds_grantor`. Which group each
operation is in: [mcp-parity.md](../reference/mcp-parity.md#each-agent-operations-passport-area).

**The passport behind an overnight agent renews itself.** A member's standing yes
(`agent_standing_grant`) names a passport that lives 7 days longer than their longest browser session, up to
90 days in all. Each time they prove who they are, its end date moves in the same
transaction, at most once a day (`identity.renewStandingGrants`). A password, a two-step code, a provider
and confirming again all count.

A new passport
replaces it only when a credential change revoked the old one (`passport.revoked_with_credentials`).
A renewal never adds scopes, and it never answers for somebody who said no, deleted the passport
or lost their account. With `auth.session.absolute_lifetime` above 83 days, the 90-day limit can end
the passport before the session, so the member is told and turns the agent on again.

Making and using one: [how-to/mint-a-passport.md](../how-to/mint-a-passport.md) →
[how-to/connect-an-mcp-client.md](../how-to/connect-an-mcp-client.md).

## The public permission contract

The [OpenAPI contract](../../backend/api/crm.yaml) owns the public names in
`RbacObject` and `RbacAction`. The web client gets its types from that contract.
`backend/gates/rbacvocabulary_test.go` checks those names against the server's
policy and grant fields. The [role matrix](../reference/rbac-matrix.md) lists
the built-in grants.

`GET /v1/me` gives a human session an `authorization` snapshot with `seat_type`,
`objects` and `row_scope`. The seat limit and object grants must both allow an
action. The row scope says how far those grants reach; the server still checks
each row. Clients use the snapshot to explain access and show controls, and
fetch it again on window focus and after a 403. Human-only checks and any route that
asks for the admin role still apply.

The file setting `features.disabled` turns off a whole feature for this installation.
The API and MCP refuse its public calls. Other reads leave out parts that need it.

`GET /v1/me` names the features turned off in `settings_availability.disabled_features`.
The client hides their pages and controls; the stored grants stay as they are.
Privacy exports, erasure and retention still run under their own grants.
See [Turn off core features](../how-to/turn-off-core-features.md).

The `passport` field on this response is marked `deprecated` and always null. A passport
cannot reach this human-session endpoint. The field stays for published clients;
an agent asks MCP `tools/list` which tools its passport may call. The server
checks its scopes and its human's live seat and grants on every call.

### Settings menus and API reads

The Settings catalog gives each page its own access check. Group headings
name subjects and add no admin-or-ops check over their pages.
Hiding a menu entry changes the menu and grants no right to call its API.
Every API read still runs its own checks, even when the menu shows no link.

Some reads serve members outside Settings. The member roster supports owner
and sharing pickers without `user_admin:read`. Its admin view, including
role keys and team membership, needs that grant. Reading a roster grants no
right to invite a member, change their role or turn off their account.

## The two layers, in detail

**1. Admission: *may this agent take this kind of action at all?*** `Gate.Admit` in `platform/auth`
puts together the agent **scope**, the **seat limit** (a `read` seat may GET, but never change data), and the
**autonomy tier** (below). It works them out again, live, on every call. Object RBAC and row visibility
belong to the store (layer 2), not to `Admit`. Handlers decode the request and encode the response; they
never decide authorization.

**2. Object RBAC + row scope: *may this principal do this to this one record?*** It is checked where the
SQL is, at the entry of the store or service. `auth.Require` checks the object level (does the role
grant this verb on this object type?). `auth.EnsureVisible`, the list scope clause (`ScopeClause`) and
`auth.EnsureLinkTarget` check the row level (may they see this row?).

These often must run inside the same transaction as the read or write they guard; a check in a handler
would read a different snapshot. More is in [rbac-roles-and-teams.md](rbac-roles-and-teams.md). It covers what the roles grant, and how
row scope (own, team or all) and teams decide which rows. It also covers how a share per record adds
visibility on top.

### Keep authority until the transaction ends

`identity.EffectiveAuthorityTx` takes a shared authorization lock before reading current roles,
teams and seat rights. Changes to those rights wait until the transaction ends.
The lock comes before member and record locks. Mail sent later takes it before holding the
rows its words describe, and checks the basis again with the current permissions.

A deal owner change moves pending requests and takes back old notices in one transaction.
Its new notice is queued with that change. The worker takes the authorization lock first. After waiting for the request, it checks that it has not expired.
It checks who is still asked and what they may read before writing the notice and its mail job.
An old job cannot take back the current owner's notice.

For each request that moves, the owner change queues a job. A running job cannot hide a later change.

### Capture privacy, and the one actor it does not hold a row back from

A contact or a company can be kept by the colleague who captured it.
`visibility = 'owner'` answers the row to its `owner_id` alone, and no row scope
lifts that. An admin who reads every row still does not read a colleague's
private list.

Two kinds of actor do read past it, and both have **no human behind them**: the
system principal, and a connector with no `OnBehalfOf`. A provider run is one.
They act for the installation rather than for a seat.

The reason is what the other way costs. A provider run finds its subject, pays
the vendor, and then writes what it got back. Keeping the row from the run
helps nobody. The run still pays, and the write it was for
lands on no row. The record then looks as if no one ever looked it up, the bill
tells a different story, and no screen explains either.

The rule is spelled once, in `platform/auth` (`actsForTheInstallation`). It
covers capture-privacy row scope and nothing else. A connector still answers to
the object RBAC and the grants in its passport. That is why a provider run
declares the grant set it needs, rather than reading past every gate.

### A merge of duplicates, and the one write check it lets pass

A contact case is a group of contacts that may be duplicates of each other. Its members often have different
owners. A rep with `own` scope cannot change a colleague's contact, so without help no single owner
could merge the case.

The same holds for one pair the dedupe queue filed. The rule for who may merge two records is
`contacts.MayMergePair` (`modules/contacts/duplicatepairmerge.go`). It needs write authority over
both, or over the source alone when the pair is filed. So the one-sided merge only gives the
caller's own record away, and the record they cannot change stays with its owner. A rep who copies a
colleague's record, or meets a pair an earlier merge moved, still cannot archive the colleague's
record. The other direction answers 403 `merge_direction`.

Outside a filed pair, a merge into a record the caller may read but not change answers 403
`merge_target_read_only`. Its message is the sentence the merge picker shows for that record. A
target the caller cannot see answers a bare 409, so the refusal does not confirm that it exists. An
id no record holds answers the same 409.

A pair is filed while a live `dedupe_candidate` row names those two records with the disposition
`open`. A `merged` row counts only when this transaction marked it (`disposed_at = now()`). The
queue and the case merge mark their pair that way before the merge runs.

The merge code calls `admitDuplicatePairMerge` after it takes its row locks. When only the filed
pair admits the caller, that function puts `auth.WithDuplicatePairAdmission` on the context. It
names the two records and no owner. Both records must still be live and visible to the caller. The
consent, introduction and grant carriers that the merge calls then pass the same check. Of the
three checks below, the pair admission changes the first two and never `EnsureAssignee`.

`contacts.OfferMerge` asks the rule of both directions for a reader. The queue's `can_merge`, the
case's `merge_mode` `pair` and the Worklist card read it. Their `keep_id` names the record that must
stay.

`auth.WithContactCaseAdmission` (`platform/auth/contactcaseadmission.go`) puts a case admission on
the context. It names the selected contacts and the live owners of those contacts. It changes three
checks and no other:

- `ensureWriteAuthority`, under `EnsureWritable`, lets a selected `contact` row pass the owner or
  grant check.
- `AdmitChangers`, the batch check for several principals, lets it pass for the acting principal
  only. A colleague in the same batch still needs their own write authority.
- `EnsureRunAsOwner` accepts one of the named owners without the caller's write scope, if that
  owner is a live human with a full seat. `EnsureAssignee` asks no write scope of anyone.

It opens up no other table, no other contact and no read. Object RBAC, the visibility check and the
seat limit still run, so a `read` seat still cannot write.

Only the decision code in the contacts module (`admitCaseDecision` in `contactcasedecide.go`) puts
the admission on the context. It first tries the ordinary path: the caller may change every selected
contact, and the new owner passes `EnsureAssignee`. If that fails, it grants the admission
only when all of these hold:

- the stored setting `contacts.shared_merge_reviews` is on (it is off by default);
- the caller holds `contact:update` and acts for a human;
- the caller is the live owner, with a full seat, of one of the selected contacts.

Otherwise the merge is refused. The decision reads the setting in its own transaction, under a
shared lock, so a change to the setting waits for a merge in flight. The audit row of the merge
records the mode (`ordinary`, `delegated` or `pair`) and the setting. The mode is `pair` when the
two picked contacts are the ends of one open pair and `MayMergePair` admits the caller. The kept
record must then be the end the caller cannot change. `owner_id` must be its current owner, so the
owner never changes.

`auth.WithIndividualPerformance` (`platform/auth/individualperformance.go`) puts the installation
setting `installation.individual_performance` on the context. The session and passport checks in
`modules/identity/admission.go` bind it once per request, and the weekly job and a scheduled
capture bind it once per run. `auth.MayMeasureSeat` is the rule every report check asks: the
reader may always measure their own seat, and another seat only while the setting is on. While it
is off, `auth.TeamWeekReachOf` reaches no team, and a refusal is `IndividualPerformanceOffError`
(403, `individual_performance_off`). Setting a team's target or forecast asks `auth.TeamLeadReachOf`,
which the setting leaves alone. Where nothing bound the setting, compose reads it inside the
transaction it holds (`individualPerformance` in `compose/individualperformance.go`).

While the setting is off, `requireNoLoneColleague` refuses a figure holding a colleague's work.
It passes only when the figure holds the work of two or more live colleagues besides the reader. It counts the owners behind each group of
the answer, after every filter.

## Autonomy tiers — how agent actions are governed (🟢 / 🟡)

An action's autonomy tier is declared once in the contract (`x-mcp-tool: { tier: … }`). It is checked
below the transport, so REST and MCP act the same:

- **🟢 `auto_execute`**: the default, for what the passport's holder could already do with no help.
  - A passport holds the granting human's own seat, grants and row scope. So to ask that same human to
    confirm a direct instruction a second time adds work. The send scope grants permission,
    but does not approve messages with nobody there. The runner marks its context as having nobody there;
    `auth.TierFor` makes every send wait for approval, including after a run resumes.
  - It is audited, with provenance that marks the agent. The same reason already settles who may
    *decide* an approval (below).
- **🟡 `confirmation_required`**: kept for the calls where the holder of the credential did not choose
  where the call goes.
  - `enrich` is the standing case. The model names the URL the server fetches. So a prompt that changes
    what the model says reaches an address that nobody with the credential picked. That is a question about
    data leaving, not about rights.
  - Filing activities under a project waits too, even for a user's own agent. It sets a retention floor that
    only a member can undo, so a call naming up to 500 activities does not set it with nobody looking.
  - An installation can also set a verb back to confirm first, per record type, by declaring
    `tier: confirmation_required` on the operation. Every verb still has the staging code that sends
    such a call to a human's inbox, so it does not just end as a refusal.
- **`human-only`** routes (consent purposes, passport issue, retention policy, trusting a stage move to run by itself) refuse
  an agent principal at once. Each one would let a credential add to what a credential may do.
- An operation that changes data and has no tier is **denied by default** for agents. The generator for
  agent policy refuses to ship a change with no tier in the first place; see
  [contract-first.md](contract-first.md).

**Deciding an approval is not in that class.** A passport is a credential a human made and can revoke,
and it holds that human's own seat, grants and row scope. To answer a staged proposal with it is that
human answering. That holds from the chat the call was staged in, as well as from the web app.

What bounds the answer is what bounds the human. That is the RBAC the staged action itself needs, row
scope visibility of its target, the seat limit, and the end date. The caps the human set on the passport
bound it too, because a decision spends what the release spends. A `read` passport lists the queue and is refused
the decision; releasing a held message spends `send`. No passport answers its own step up in volume, the
one decision that `on_behalf_of` cannot make safe. An agent never goes past the current rights of the
human who granted it.

All this rests on a human being behind the call. A scheduled run that no human watches has nobody
behind it, so it cannot reach the decide verbs at all. The catalog allow list of the runner is gated against
them by name. A run that could answer its own staged calls would walk through the confirm first tier by
itself.

Beside the tier, the same note declares the **passport scope** the operation uses
(`x-mcp-tool: { scope: read|draft|write|send|enrich }`). The two are separate gates. The tier decides
whether a human confirms the act, and the scope decides whether the act could be handed over at all.

Scopes are a flat set: `ScopeSet.Has` checks that the one scope is in the set. So holding `write` does not mean
holding `send` or `enrich`. Take a passport whose granting human held back `enrich`. It is refused an
enrich call with `ErrScopeExceeded` before the tier is checked, over MCP or REST.

## The last guard: one transaction seam and the app role's grants

No table has row level security, and no policy exists to read. An installation holds one company, so
the statement and the role that sends it decide what a statement reaches.

- Module statements can only be reached through `database.WithTx`. That seam is the transaction
  boundary an audit can check, because the row, its audit row and its outbox row commit in it.
  `scripts/check-rls-store-path.sh` refuses a module or compose statement sent over a bare pool.
- The runtime role `margince_app` is not a superuser, has no `BYPASSRLS`, and does not own the tables.
  So its grants, which allow only DML, bind it. If not, `compose.AssertRuntimeRole` refuses to serve,
  at boot and on `/readyz`. (Only migrations use the schema owner `margince_owner`.)
- Row scope belongs to the app. `auth.Require`, `auth.EnsureVisible` and the list scope clause in
  `platform/auth` decide what a principal reaches. An object denial answers 403, and a row scope miss
  answers 404.

See [write-backbone.md](write-backbone.md) for the write path that runs inside this transaction.

## How it is wired

- **One gate, put in once.** `platform/auth` is the admission point; no module builds it again. It
  depends on the `ports/authz` seam (implemented by `identity`), so platform never imports a module.
- **At the entry of the store or service**, every exported method calls the gate (`auth.Require` +
  `auth.EnsureVisible`). A fitness test (`rbacgate_test.go`) fails any store entry point that does not.
- **REST** runs through a compose middleware (`agentGate`). For an agent principal, it finds the
  operation's tier and policy in the generated admission table before the handler runs. It denies by
  default a change with no policy. A human caller skips it: their RBAC at the store *is* the approval.
- **MCP** binds the same tool registry and admission gate (`compose.NewRegistry`): one gate, two
  transports.

## The rules that follow

- **Anything that returns a record is a read**, and holds the row scope gate. That includes replay,
  conflict and error paths. A 409 that sends back the id of a hidden row is a leak.
- **A foreign key reference is also a read** (`auth.EnsureLinkTarget`). Naming a deal's company, or the
  link target of an activity, states that the target exists. So it is gated like a read of that target.
- **An object denial answers 403** (`apperrors.ErrPermissionDenied`): your role cannot do this at all.
- **A row scope miss answers 404** (`apperrors.ErrNotFound`). A record you cannot see looks the same as
  one that does not exist. So a leaked UUID buys nothing (it hides that the record exists).
- A record page states what row scope cut from a list. On the company page, the contacts and billing
  contacts lists leave out a capture-private contact the reader may not see. So they, and the finance
  card's billing contacts, carry a `HiddenRecords` object. It states how many entries the reader may
  not see, and the live colleagues who own them. It never carries a hidden record's name, value or
  any other field. So a short list does not read as the whole one.

  The reader also knows who to ask. `storekit.ReadHiddenRows` counts from the same statement the list
  reads.
- **REST, MCP, agents and workers share one gate.** An agent under a passport is capped by the current
  seat and RBAC of the granting human, at the same store entry point.
