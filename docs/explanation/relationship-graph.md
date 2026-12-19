<!-- prose:plain -->
<!-- describes: backend/internal/compose/strength_handlers.go backend/internal/modules/contacts/strength.go backend/internal/modules/contacts/strengthaccount.go backend/api/crm.yaml backend/internal/modules/capture/participant.go backend/internal/modules/activities/participantlog.go backend/internal/modules/activities/provensender.go backend/internal/modules/consent/qualifyingground.go backend/internal/compose/provensenders backend/internal/modules/activities/relinkparticipants.go backend/internal/modules/contacts/participant.go backend/internal/modules/contacts/ensureheld.go backend/internal/modules/contacts/cohortpromote.go backend/internal/modules/search/graphedge.go backend/internal/modules/search/graphedgegen.go backend/internal/shared/kernel/relstrength backend/internal/compose/network backend/internal/modules/privacy/erasure_graph.go backend/internal/modules/search/graphnewpairs.go backend/internal/modules/search/graphworklocks.go backend/internal/modules/search/graphworkqueue.go backend/internal/modules/search/graphedgetargets.go -->
# The relationship graph: participants, the interaction edge & deal coverage

Margince answers the question *is this account cold* from the real parties to each conversation. It
does not guess from the last time someone touched a record. The table **`activity_participant`**
records the parties. The table **`graph_interaction_edge`** folds them into one row per (team member,
contact). The
coverage read turns that into named risk findings on a deal, and a user can open each one to see why.

The data comes from two places. Captured messages and calls logged by hand make *participants*; see
[capture-connectors.md](capture-connectors.md) for the capture side. A member's own LinkedIn export
makes *ghosts*, a second tier that never becomes a contact; see
[The second tier: an imported LinkedIn network](#the-second-tier-an-imported-linkedin-network). Most of
what follows is about the first: the graph built from recorded contact. The user steps are in the
handbook, [Relationships, introductions and research](../handbook/relationships-and-research.md).

## The question it answers

A sales user about to write into a new account wants one thing before they draft. Does someone here
already know these contacts, and how well? A cold account and a warm one look the same on a company
page (same fields, same logo, same empty pipeline). What makes them different is who on the team has a
real exchange on file.

Two surfaces answer it, and both read the same `graph_interaction_edge` projection:

- `GET /contacts/{id}/network`: *who on our team knows this contact*, warmest first
  (`EdgesForContact`, one contact).
- `GET /deals/{id}/coverage`: *who covers this deal, and what is wrong with how it is covered*
  (`CoverageFor` → `EdgesForContacts`, every stakeholder at once). That is what ranks the team member
  on our side of each relationship.

One test inside coverage does **not** use the projection. Whether a stakeholder counts as *engaged*
is `deals.EngagedStakeholders`, which walks `activity_link` directly. The engaged test is a question
about a deal's own conversations, not a ranking over a contact's history.

The agent surface asks the same questions through the same seams. `who_knows`, `company_coverage`,
`intro_path_to` and `at_risk_relationships` are all 🟢 read tools under `ScopeRead`; a client reaches the
first three through `read_relationships`. They reach
records only through the row-scoped reads the HTTP surface uses. So a governed tool can never see
more than the human who uses it ([agent-surface.md](agent-surface.md)).

## The whole shape

Two write sources fill one participant table; one projection folds it; two surfaces read the fold.

```text
captured messages / calendar     hand-logged call or meeting
 (capture, in the ingest tx)            (activities)
        │                                   │
        ▼                                   ▼
   activity_participant  ── one row per party per role
        │   user_id = ours · contact_id = a contact
        │   address / channel_user_id = captured identity
        │   (contacts binds eligible identities at the link chokepoint)
        ▼
   graph_interaction_edge  ── the PROJECTION: one row per (user, contact)
        │   counts + exact moments; no id, no audit, no event —
        │   throw it away and rebuild at any time
        │   maintained two ways, converging on one fold:
        │     the cg:graph-edge consumer (incremental) · the nightly reconcile
        ▼
   read-time score = recency × frequency × reciprocity  (never stored)
        │
        ├── GET /contacts/{id}/network    who on our team knows this contact
        │      EdgesForContact — one contact
        └── GET /deals/{id}/coverage    who covers this deal, and what's wrong
               EdgesForContacts — every stakeholder at once
               + deals.EngagedStakeholders, which walks activity_link DIRECTLY:
                 "engaged" is about this deal's own conversations
```

## Participants: who is in the conversation

`activity_link` records which **records** an activity is about. It has no user arm, so it cannot say
which of *our* team members is in the conversation. `activity_participant` records a party in a role.
The [participant schema](../reference/entity-model/activities.md#activity_participant) sets out the
identity columns, roles and uniqueness rule.

The user arm anchors the interaction edge; a contact arm names the counterparty. Captured addresses
and channel accounts keep the party's identity before a contact exists. The link binds that row
when a contact becomes known. A channel match requires an activity already linked to the contact
and an identity that is not archived for the same provider and channel account. If another contact holds that account,
the participant stays unresolved.

### Why capture must write it in the ingest transaction

For personal mail, the mailbox owner is known from the connector principal. `capture_connection` is one per
user per provider, so the registry stamps the human who granted it on the principal that runs the
sync. By the time any other module sees the activity, its `captured_by` reads `connector:gmail`. The
human behind it can no longer be known. That is the agreed reason `capture` writes a table
`activities` owns. `backend/gates/tableownershipwaivers_test.go` carries it word for word, and a waiver with
no reason, or an out-of-date one, fails the gate.

Capture records the counterparty by address or channel account before a contact exists. The tier gate that creates contacts
runs *after* that transaction commits. For a sender on the stop list it never runs at all. Direction
decides the roles and nothing else: our user is `from` on outbound and `to` on inbound. That lets the
fold tell a real exchange from many sends nobody answered.

### Which module writes which arm

The table-owner gate records why each module writes participants:

| Module | What it writes | Why it, and not the owner |
|---|---|---|
| `activities` | **Owner.** The path for calls logged by hand: the human who logged it plus the contacts they linked, with the same roles from direction that capture stamps. A received one names its sender as [below](#who-sent-a-received-message). | — |
| `capture` | Both arms of a captured message, in the ingest transaction. | The connector principal is the only place the mailbox owner is known. |
| `contacts` | Binds email and eligible channel participants when a contact is linked. An answer can supply a held forward's missing author. | Resolving contact redirects and identity links belongs to contacts. Binding and linking commit together. |
| `privacy` | Erasure deletes rows whose only identity is the subject. It sets the subject's arms to NULL on rows that also name one of our users. | The address arm exists for a party who is not a record. So it lives through the `contact_email` delete and would keep an erased address open to read and to a new match. |

Linking updates an existing participant and leaves it alone when the same contact is already
recorded in that activity and role. A colleague's answer can supply a held forward's missing
author. `EnsureHeldChannelCounterparty` records that author under the held activity lock before it names and
links the contact. An activity that is no longer held gets none of those writes.

### Who sent a received message

A follow-up the contact asked for needs a message they wrote. `inboundQualifyingEvent` counts a
received message filed under the contact only when its `from` participant names them. It asks
through `authorIsTheSubject`, the same rule a reply uses. That rule matches the contact record.
On a row that names no record, it matches the recipient's address or channel account.
When a [sender row](../../backend/internal/shared/kernel/relstrength/sender.go) names only a
member, a contact who uses the same address does not inherit that message.
A [data task](../../backend/internal/compose/strengthdates/directionless.go) recalculates
stored contact dates for earlier matches.

A message logged by hand names its sender like this:

- With `sender_contact_id`, that linked contact is `from`, and every other linked contact is `cc`.
- Without it, a message linked to one contact names that contact. One linked to two or more
  contacts names none and keeps each as `cc`, so a group chat is no member's request.
- The stated headers of a logged email win over both.

A contact linked to a received message later becomes its sender only on proof
(`stampProvenSender`). The message names no sender by record, seat or account, and its stated
sender address is that contact's. No other contact holds that address now or held it before. The
data task in `compose/provensenders` applies the same rule to older messages.

When a message's contact link is replaced, the old contact's `from` row never moves to the new
contact. A row that states an address or account stays as a bare sender row. A row that states
neither becomes a `cc` row of the new contact. The new contact is then the sender only on the same
proof.

A sender row that names a contact keeps naming them after the address moves to someone else
(`relstrength.ParticipantNamesSQL`). This holds while that contact holds the address, or once held it.

### Getting history back

Messages captured before participant rows existed have none. So a workspace with years of mail would
read empty. To the user who looks at it, that looks the same as a feature that does not work.
`BackfillParticipantsBatch` gets these classes back, and class 1 comes before class 2:

- **Class 1**: `captured_by` reads `human:<uuid>`. Exact, with no guessing.
- **Class 2a**: `captured_by` reads `connector:<provider>:<user>`. Exact; every row captured since
  that source label shipped.
- **Class `2b`**: older rows stamped `connector:<provider>` alone. These can be put to a user **only**
  when the workspace has a single connection for that provider. With two, the row stays with no user,
  and is not put on a guess. A wrong edge tells someone to ask a team member who does not know the
  contact.

It carries no cursor. The test is "an activity with no participant rows, from which at least one
participant can be worked out". Every activity it chooses gets a row. So the set left over only
gets smaller. The caller runs it until it returns zero, and a batch that fails half-committed is
part of the next run.

The `participant_backfill` dispatcher runs per workspace every `24h`. One run writes 25 transactions
of 500 activities and then stops. A workspace with nothing left stops at the first empty batch.

The contact link reconciler also reads captures named only by a channel account. It uses the same
checks as live capture, so a contact can bind older messages without an email match.

**What it does not get back:** reading raw `From`/`To`/attendee headers out of the stored originals. That pass
reads message bodies and needs its own rules to match addresses. When it fails, it puts a meeting on
the wrong user, and nobody sees it.

## The projection: one fold, two paths into it

`graph_interaction_edge` is one row per `(workspace, user, contact)` holding counted facts and exact
times: `last_at`, `last_inbound_at`, `last_outbound_at`, the 90-day counts, and the all-time count.
It is a **projection**. It holds no fact of its own and carries no id, no record version, no `audit_log` row
and no `event_outbox` row. It can be deleted and built again at any time. That rebuild *is* the
fix for wrong data, which is why the table can carry no audit history.

**The 0–100 strength is not stored.** It is a pure function of `(row, now)`, worked out at read time
by `relstrength.Compute`. A score that drops as time passes is wrong as soon as the clock moves. To
store it would mean either an old number, or a daily job that writes every row again, with values any
reader can work out.

The rule to keep it right is **work it out again, never add one**. The bus delivers at least once, so
adding one counts twice when a message comes again. Merge, archive and erasure all fix history after
the fact, which adding one cannot say at all. To work a pair out again from the source tables gives the
same answer each time, by design.

Two paths keep it true. They meet on the same statement.

- **Step by step**: the `cg:graph-edge` consumer. `activity.captured` / `.updated` / `.archived` and
  `retention.applied` fold again the pairs the activity's participants point to. Those pairs come from
  the participant rows. So a **relink** also folds again the old pair of the activity, which the event could not have named. `contact.merged` drops the source's edges and folds
  the contact that is kept. `contact.archived` / `.restored` / `.updated` / `.created` fold that
  contact again.

  `user.deactivated` does nothing at all. Reads filter through the live-member join, so a user who
  leaves drops out, and no row is written again.
- **Daily reconcile**: `graph_edge_reconcile` walks the workspaces and rebuilds each one. It empties and fills the whole projection in **one transaction**, so a reader never sees
  an empty graph. It runs daily for a reason no event can give: the 90-day window counts go out of
  date by time alone. The migration states that limit. A count may hold up to `24h` too much, while
  recency, which counts most in the score, is exact.

History imports group repeated requests for the same pair on its existing row. A new pair is
read at once; later history mail raises its request number. After the imports finish, a worker
reads waiting pairs in small groups through the same statement. It marks only the request number
that its read covered, so mail that comes in during that read stays due. New mail and changes that
remove access still take effect at once. See the [worker reference](../reference/worker-diagnostics.md)
for the jobs and the rules when a new version starts.

The lock query also records pairs that do not have a row yet. A first insert can wait while
another worker writes a newer result. It folds only the missing pairs its first write returned
once more through the same code, while it still holds their rows. Existing rows and drains need no extra read.

A fixture keeps the two paths in line: a rebuild and a stream of step-by-step updates over the same
history must agree.

To delete counts as much as to write. Say the last interaction that counts for a pair is
archived: the pair's row is deleted. An edge that lives longer than its evidence would point to a team
member for an introduction they can no longer make.

Counting is over **activities, each once**, never over join rows. One message makes a participant row
per party per role. So a contact who is both a `to` and a `cc` would else count that single message
twice. That would count frequency, and so the score, too much on the busy threads a relationship score
should read.

## Every participant role makes an edge, cc included

The set of roles that count is **every role there is**:

```go
const interactionRoles = `('from','to','cc','attendee','organizer')`
```

Most CRM products leave out `cc`: being copied, they say, is not a relationship. Margince counts it.
In the accounts this product serves, the team member always in copy is most of the time the one who
knows the customer. Think of the account lead copied on their team's mail, or the partner copied on
every exchange. To drop `cc` would remove those team members from the answer to "who here knows
them".

The real test sits in the **reciprocity part**, not in a role filter. A team member who is only
copied has messages in one direction, so reciprocity puts them well below someone in a real exchange.
They show up, ranked at their real level, and do not drop out.

Copy still is not writing. Each edge also keeps `sent_count_90d`, the mail and chat messages the
team member sent the contact as `from` (`graphMemberSent` in `search/graphedge.go`). A logged call or
meeting is not a message sent. A contact's Reach row reads its two-way verdict and its one-way writers
from this count, so a team member who was only copied is neither. A reader without activity access
gets the edge without the count. A row folded before the column existed holds NULL, and readers keep
the outbound count's reading until the row is folded again.

The graph's ways in read the same two-way verdict from the same count. The edge and the route
evidence carry it as `sent_90d`. The ranking and the proof line then follow it. One function decides
the verdict for all of them: `twoWayExchange` in `compose/network/memberwrote.go`.

**What does not make an edge**, and why:

- **Anything outside `email`, `call`, `meeting`** (`relstrength.IsInteractionKind`, written into SQL
  from the same list so the writers cannot go out of line). A task is a *plan*, and a note is a
  record of *thinking*. No such record means a real exchange happened. To count them would let a user's own
  to-do list score as a relationship. If the two paths used different lists, a captured note would
  count as an interaction while the same note logged by hand would not.
- **A row no human wrote** (`relstrength.WrittenByHumanSQL`, part of
  `relstrength.InteractionCountsSQL`). A mail with a calendar method is an invite, an answer to one,
  or a notice that a meeting is off. A mail whose sender capture stamped `sender_is_machine` came
  from a sending system: a file-share notice, an automatic notice or a delivery report. A mail
  capture stamped `bulk_mail_attested` carried a List-Unsubscribe header: a newsletter or other
  mail sent to a list, in either direction. A row with origin `system_notice` or
  `system_remediation` is the product writing. The same rule moves the contact and company
  last-touch dates and contact strength, and the read contract names it as `automatic_kind`.

  Such a row stays on every timeline. The nightly `graph_edge_reconcile` folds every edge again, so an
  edge folded before a kind joined the rule loses that count within a day.

  The email reader (`signal_extract`) uses the sender stamp alone, and still reads a newsletter,
  because a customer's newsletter can carry account news. It skips a thread in which every message comes
  from a sending system, so it makes no model call and saves no signal. Such a message also reaches no
  company, so a notice never puts a finding on the sending tool's company. Such mail does not end a quiet
  reminder either. A newsletter moves no stored `last_activity_at`
  (`relstrength.LastActivityCountsSQL`), and raises no `ghosted_thread` signal.
- **An archived activity.** The fold joins `activity … AND a.archived_at IS NULL`, and the prune step
  removes a pair that has lost all its evidence.
- **A seat on a deal.** A stakeholder row is a statement about *who should take part*. Only a recorded
  interaction is evidence of *contact*. That is why a deal can carry 5 seats and still be
  single-threaded.
- **A note with no link.** The path for activities logged by hand writes nothing for an activity with no
  contact link. Such a note is for the whole workspace, not a conversation with a contact.

## Warm is per user, and `none` is not zero

How warm a contact is on these surfaces is the **relationship strength per user**. It is the same
recency × frequency × reciprocity formula as the contact's score for the whole workspace, over only
the interactions *that team member* is in. The contract states what follows: the two **cannot be
added together and are never merged**.

A contact can be warm to the company while the team member beside them has one short exchange with them.
That gap *is* the answer to "who should make the introduction".

**The reader is ranked, never offered as introduction.** Nothing in the route read leaves out the user who
reads. On a contact they write to on their own, the warmest way in *is* them. That is a fact the surface
should report, and never an introduction to ask for. Both writers refuse it
(`introductions.Store.Create` and the account draft in `compose/company360`, each with
`ErrInvalidArgument`). Both surfaces call the reader "you", and do not show the name of the reader back
to them as a third party.

The words on screen are not the same either. The bands per user are `none / weak / moderate / strong`,
and the bands on the card for the whole workspace are `dormant / weak / warm / strong`. So nobody is
asked to set two such numbers side by side.

**A `none` band carries no number at all**: no strength and no 90-day count. *"We have no history with
them"* and *"we have history, and it is cold now"* are different facts about an account. A zero
shows them the same way. The API type lets `strength` be left out and leaves it out, and the card
leaves out the count to match.

Ranking cannot move into SQL. The score is a function of `(row, now)`, so the database would have to
write the formula again. The `relstrength` package exists to keep it single.

`EdgesForContact` returns **last-contact** order. A caller who promises "warmest first" fetches
more (100), calls `SortByStrength`, and only then cuts the list (10). To cut in SQL would cut by
recency. A one-line reply would then push out the team member who has worked the account for a year.

Two gates guard every edge read, and both are needed:

- **The contact gate.** `auth.Require("contact", read)` plus `auth.EnsureVisibleLive`. `EnsureVisible`
  alone returns early, without checking, for a caller with no limit. Either gap would let a known id
  return a contact's team members and interaction counts after the record itself can no longer be
  read.
- **The live-member join.** `app_user.status = 'active' AND archived_at IS NULL`. Both parts count.
  Deactivation sets `status` and leaves `archived_at` NULL. So a filter on `archived_at` alone keeps
  offering a team member who left as a way in. The surface exists to name someone who can *act*.

## Strength reads for integrations

The public API keeps `GET /contacts/{id}/strength` and `GET /companies/{id}/strength`
for integrations. The shared readers are `contacts.Store.ContactStrength` and
`contacts.Store.CompanyStrength`.

The contact read gives the score's `factors` and `contributing_activity_ids`.
`receiptHandlers` adds names only for activities the caller can read.

The company read gives the top score of its current contacts that the caller can read,
with that contact's `factors` and counts. Its activity receipt lists are empty.
It also asks for `relationship:read`; without `contact:read` it gives `none`.

## Deal coverage and its risk rules

`CoverageFor` reads inside **one transaction at one point in time**. Say the stakeholder list and the
engaged test come from different snapshots. Then a view could report a deal as single-threaded while
it lists three engaged contacts. It then folds the facts it read with a pure function, against a
clock that is injected.

**Engaged means a real exchange both ways**, not a seat on a list. It needs both an inbound *and* an
outbound interaction that counts, inside a 90-day window (`deals.EngagementWindowDays`). A target we
only send to, who never writes back, is not engaged, for any number of messages we send. (The engaged test
walks the linked activities of the deal's stakeholders directly; it does not read the interaction
projection.)

Coverage answers this with `deals.EngagedStakeholders`, and the deal-health composite
(`healthActivityEvidence` in `deals/health.go`) calls the same function. One rule serves both screens,
so they agree about a deal.

### The coverage view needs the edge grant, and says when it does not get it

Every seat on a deal is a `deal_stakeholder` **edge**. So to read one needs `relationship:read` on top
of the deal grant. To know a deal does not give the right to learn who is on it. `CoverageFor` checks
that grant **first, before any statement**. A caller it refuses gets a payload that names
`stakeholders`, `our_side` and `risks` in `sections_omitted`, not a 403 or an empty risk list.

All three sections go together: all three are shown, or none is. `our_side` comes from the seats, and
every risk rule but `going_cold` reads them. A named section is **empty, never half full**.
`going_cold` needs no edge and could have stayed. But think of a findings list with one item, under a name
that says the list is held back. It leaves a client no way to say whether the list is complete.

That channel is why the gate could be added at all. Without it, a restricted caller sees an empty
`risks` list, which every surface shows as *"Nothing flagged — this deal passes every coverage
check"*. That would be a **wrong verdict on deal risk**, which does more harm than the pair it stopped
showing. The same duty reaches the agent surface. `company_coverage` adds a `section_withheld`
notice, and the at-risk sweep sets `coverage_withheld` on a report whose gaps would else read as deals
with no risk.

The health composite has no such channel and needs none. Its engaged part is a count of edges against
a target number. So a refused caller gets **no score**, not a smaller one.

Every rule is a **pipeline** rule: a coverage view whose deal is not `open` folds to no findings at
all. To tell a user that business they already closed is single-threaded would make them stop reading
the flag.

| Kind | The rule, as coded |
|---|---|
| `single_threaded_theirs` | A touched deal with at most `account_coverage.max_engaged_seats` engaged contacts (default 1). `reporting.SingleThreaded` holds the rule, and Account coverage judges by it too. Their side: too few contacts stand for the customer. |
| `single_threaded_ours` | One team member holds ≥ `ourSideDominanceShare` (0.8) of at least `ourSideMinInteractions` (5) 90-day interactions. A separate rule from `single_threaded_theirs`, with its own kind. |
| `coverage_gap` | Seats on the deal, but no *engaged* champion. Not the same as single-threading: three engaged contacts and no champion in that group is a deal nobody inside is pushing for. |
| `champion_left` | The built-in `champion` seat has left the account. |
| `stakeholder_left` | Another seat has left. Two kinds, not one, because they are different sentences to a user. To fold them into one would handle a small case and a serious one the same way. |
| `going_cold` | No captured touch for `goingColdDays` (30) days, with the real day count beside it. One limit ships. The 60-day view is the same finding filtered on `days_since_touch`, and a second kind would let a deal at 61 days show on one surface and not the other. |

The floor of 5 on `single_threaded_ours` counts as much as the share. Without it, say one team member
sent the only two messages in a deal's whole history. That deal would flag as one-sided, when it is
only new.

The coverage read refuses to guess at two facts.

- **Leaving needs evidence.** A contact counts as having left only when *both* parts hold. There is a
  job at this account with an end date that has **passed**, and no live job there now. An **archived**
  job is not evidence of leaving. To archive takes back a statement (someone recorded the job by
  error), while an end date records a real fact.

  Say a team member fixes a typing error, and the product reports that someone left their job. That
  wrong flag makes a user stop reading flags. "Still has a job there" is written the same way here and
  in the two places that ask whether someone has left.
- **A zero `LastTouchAt` means "do not judge".** The gap between *we have not looked* and *nobody has
  any history* is the whole finding. To read the first as the second would flag every deal in a
  fixture that never set one. On a real read, the last touch goes back to the day someone created
  the deal. A deal nobody has touched counts from the day someone wrote it down.

## Every risk carries the ids behind it

A flag a human cannot open to see why gives them nothing to act on. Each finding carries `contact_ids`
and `user_ids` as **ids, not names**: the stakeholder who is not engaged, and the team member who
carries the thread. So the caller shows them under its own row scope.

Only `going_cold` carries `days_since_touch`. To send a zero on the others would read as "touched
today". That is wrong on a finding about someone leaving, which says nothing about recency at all.

The server also owns the **words**. `summary` is the rule's own explanation, so the same flag reads
the same on the deal card and in the AI chat. The client does not change the order or the words.
Either would be a second copy of the score formula or the rule text, and the two would disagree as
soon as either changed.

## The second tier: an imported LinkedIn network

A member's own LinkedIn export answers one question: does someone here know someone at this account?
Its rows are **ghosts** in `linkedin_connection`. An export lists third parties who never agreed to be in
any CRM, so turning them into contacts would be a consent problem. The migration that made the table
states that rule.

A ghost is in no search, list, contact screen or record tool of the assistant. Nothing writes to it,
and no send path reaches it. Confirming a match is the one thing it gives a real record. The
connection's own profile URL goes on the contact as a `linkedin` handle, unless the contact already has one.
The member's own URL is never used, because it would put the wrong address on every confirmed contact.

### Ownership: `/me` and human-only

The owner of every row is the signed-in caller, never a field in the file. Every path is under `/me/…`
and marked `x-agent-access: human-only`, so it takes a session cookie and refuses an agent passport.
No path leads to another member's account or connections, for any seat, admin too. The onboarding
LinkedIn card only stores the profile URL with `PUT /me/linkedin-account`, and `connected` stays false.

```sh
curl -X POST http://localhost:8080/v1/me/linkedin-connections \
  --cookie 'crm_session=<session>' \
  -F 'file=@Connections.csv;type=text/csv' \
  | jq '{rows, imported, skipped, confirmed, suggested}'

curl --cookie 'crm_session=<session>' http://localhost:8080/v1/me/linkedin-account \
  | jq '{connected, connected_at, profile_url, connections}'
```

The upload is `multipart/form-data` with a part named `file`. Its limit is `uploads.linkedin_import_mb`,
8 MB by default; see [configuration.md](../reference/configuration.md). `confirmed` and `suggested` are the
member's totals, not the change from this upload.

The importer finds the header row by its content, not its place, and knows English and German headers.
It allows the `Notes:` text LinkedIn puts above the header.

| Answer | Cause |
|---|---|
| `422 unreadable_export` | No header row the importer knows; nothing is imported |
| `422 invalid_multipart` / `422 required` | Not `multipart/form-data`, or the `file` part is missing |
| `413 body_too_large` | Over the upload limit; the message names the limit that applies |

### Matching

Matching runs inside the upload. Only an email address is an exact key, as on the capture path. An
exact name with a matched employer and no other candidate confirms on its own. A folded name ("André"
and "Andre") becomes a `linkedin_match` approval, one for each match. Two candidates, or a name with no
employer match, give nothing.

The employment must be live today: `archived_at IS NULL` and `(ended_at IS NULL OR ended_at > today)`.
The matcher never suggests a contact that another ghost of the same owner is already confirmed against.
It skips a ghost that already has a decided proposal, so a refusal lasts across imports.

An approval goes to any user who may write the contact and see it. The decider learns only that a
contact they can already read is in someone's network. The link always goes on the exporter's network.

Two passes match ghosts that waited on records not yet captured. The `cg:linkedin-match` consumer acts
on contact and company events already in the outbox. The `linkedin_rematch` sweep runs every hour for
each workspace, so an export uploaded at onboarding meets the capture backfill the same day. Both look
only at ghosts with no match, and both run with the **owner's** rights. With system rights, a one-row
CSV of a guessed address would reveal whether a hidden contact exists.

### The reach read and the unresolved count

`GET /me/linkedin-reach` counts, per account, the owner's ghosts and the confirmed matches among them.
Rows sort by connection count, then name, then id, so two reads give the same order.

```sh
curl --cookie 'crm_session=<session>' 'http://localhost:8080/v1/me/linkedin-reach?limit=25' \
  | jq '{accounts_total, unresolved_connections,
         accounts: [.accounts[] | {display_name, connections, contacts_on_file}]}'
```

`unresolved_connections` holds every ghost not placed at an account the caller can read. That covers
an employer that matched nothing, useless employer text, and an account outside the caller's row
scope. The three are one number. Counting the last apart would let a member upload one row
per guessed company name and list accounts they may not see. `accounts_total` counts every account
reached, not only the returned page.

### Importing again

Importing again updates rows instead of copying them. CSV rows key on (owner, normalized name,
normalized company, connected-on date). That is a dedupe key, not an identity claim. Stale keys are
fixed before the upsert, so rows an older normalizer wrote still match. A later export wins on the
profile URL and keeps the stored email when the new row has none. A row an earlier export dropped comes
back, and its tombstone is cleared.

A row with no usable name is counted in `skipped`. A row matching the erasure block list by address is
refused and not counted in `imported`. So an erased subject cannot return through a colleague's export.
The audit row and outbox event for an import carry only `rows`, `imported` and `skipped`. Saving the
profile puts the URL in the member's own audit row, but not in the event.

## Privacy: dropped in the transaction, not by a consumer

The graph tables exist to hold a party who is *not a record*. That is what the address arm of a
participant row and a LinkedIn ghost both are. A contact-keyed sweep alone leaves the subject named,
open to reach and open to a new match. So `privacy/erasure_graph.go` reaches the subject by
more than contact id.

Participants match by address and channel account id. Ghosts match by address,
LinkedIn handle, or name plus employer. Edges use the contact id alone. All of it runs inside the same
Article 17 transaction as the rest of the erasure:

- **Participants**: delete rows whose only identity is the subject. A participant row must name
  someone, so it cannot be left empty. Set the subject's arms to NULL on rows that also name one of
  our users. The team member is in that conversation, and that is not the subject's data to erase.
- **Ghosts**: delete on evidence only good enough to *point to* a match, as well as on a confirmed
  match. Matching asks for more proof, because a wrong link puts someone else on a customer record.
  Deleting goes the other way. To delete one ghost too many costs a new import of a file the team
  member still has. To delete not enough ghosts leaves a named human's data behind after we said it is deleted.
- **Edges**: `DELETE FROM graph_interaction_edge WHERE contact_id = $1`, **here**, not in the
  `cg:graph-edge` consumer.

Erasure deletes edges in its own transaction. An Article 17 duty carried out by an event fails, and nobody
sees it, when the bus is behind. The table-owner gate records this as the agreement for `privacy` writing a
table `search` owns. The projection holds who interacted with the subject, how much and how recently.

Two other rules follow the same shape:

- **Deactivation** deletes the leaving member's imported LinkedIn network in the single deactivation
  transaction. It is all one transaction with the revoke of their sessions and passports. The rows are
  deleted, not turned into a tombstone, because a tombstone still holds the names.
- **Retention** of an activity uses the *one* fold in its own transaction, because a delete statement would
  leave a pair with old counts. It folds only the pairs on the activity. While any `activity.updated` for it
  is not sent yet, or without `WithEdgeWithdrawal`, it folds every pair of everyone on it. On
  `retention.applied` the consumer folds only the pairs on the activity. An admin who ends a restriction
  early does not send that event. Making a contact anonymous deletes that contact's edges.

Both tables are reached only through `database.WithTx`, as every other module statement is.
See [authorization.md](authorization.md) and [privacy-and-consent.md](privacy-and-consent.md).

## Limits we know of

- **The 90-day counts may be out of date**, within a limit the contract sets: up to `24h` too much
  between daily reconcile runs. The migration states it; recency is exact and counts most in the score.
- **Calendar attendees from history are not filled in.** The history pass gets back the mailbox owner
  and the linked counterparty. Reading attendees out of stored originals is separate work.
- **`CompanyLinkedInReach` is wired to nothing.** The ghost count per team member, per account,
  exists in `contacts`, and tests run it. But no HTTP surface, agent tool or screen reads it today.
  The shipped answer at account level is the member's own `/me/linkedin-reach`; see
  [The reach read](#the-reach-read-and-the-unresolved-count).

## Short rules

- **Work it out again, never add one.** The bus delivers at least once, and history is fixed after the
  fact.
- **The projection holds no fact of its own.** To delete it and build it again is always safe,
  and is the fix for wrong data.
- **The score is worked out at read time**, never stored, because a number that drops over time is
  wrong as soon as the clock moves.
- **Every role makes an edge, cc included.** The real test is reciprocity, not a role filter.
- **Anything that returns a record is a read**, and carries the contact gate plus `EnsureVisibleLive`.
- **The live-member join hides members who left.** No row is written again.
- **Erasure runs in its own transaction**, never through an event.

## Where the code lives

| | |
|---|---|
| Participant rows for captured mail (both arms, ingest transaction) | `internal/modules/capture/participant.go` |
| Participant rows for a call or meeting logged by hand | `internal/modules/activities/participantlog.go` |
| Address → contact at the link chokepoint | `internal/modules/contacts/participant.go` |
| Getting participant history back (class 1 / `2a` / `2b`) | `internal/modules/activities/participantbackfill.go`, job in `internal/compose/participantbackfilljob.go` |
| The interaction projection: fold, prune, rebuild, reads | `internal/modules/search/graphedge.go` |
| The `cg:graph-edge` consumer + the set of events it acts on | `internal/modules/search/graphedgegen.go` |
| The score (recency × frequency × reciprocity, bands, the 90-day window) | `internal/shared/kernel/relstrength/` |
| Coverage read (deal facts, who has left) and the pure risk fold | `internal/compose/network/coveragefacts.go`, `risk.go` |
| The network/coverage HTTP surface | `internal/compose/network/handlers.go` |
| Engaged stakeholders, used by coverage and deal health | `internal/modules/deals/engagement.go` |
| Agent-tool seams (`who_knows`, `company_coverage`, `intro_path_to`, `at_risk_relationships`) | `internal/compose/networkseams.go`, `introseams.go`; `internal/modules/agents/tools_network.go` |
| Erasure of participants, ghosts and edges (one transaction) | `internal/modules/privacy/erasure_graph.go`, `retention_graph.go` |
| Deactivation deleting a leaving member's network | `internal/modules/identity/users.go` |
| Cross-store agreements for every table above | `backend/gates/tableownershipwaivers_test.go` |
| The tables | `backend/migrations/core/0001_baseline.up.sql` (`activity_participant`, `graph_interaction_edge`, `linkedin_connection`, `linkedin_account`) |
| The REST contract | `backend/api/crm.yaml` (`getContactNetwork`, `getDealCoverage`) |
| The job contract (schedule, runs per workspace, batch sizes) | `backend/api/jobs.yaml` (`graph_edge_reconcile`, `participant_backfill`, `linkedin_rematch`) |
| The contact's **Network** tab | `frontend/src/features/contacts/contactnetwork/`, reading `getContactGraph` through `frontend/src/features/contacts/contactgraph.tsx`; `getContactNetwork` has no screen of its own |

## Where to go next

- How a user imports their network and reads its reach:
  [handbook/relationships-and-research.md](../handbook/relationships-and-research.md).
- Where the participant rows come from (the connector seam, the one Sink, the three capture modes):
  [capture-connectors.md](capture-connectors.md).
- The write shape every change to a source table commits through, and the outbox both consumers read from:
  [write-backbone.md](write-backbone.md).
- Why the erasure writes tables it does not own, and how each write is agreed:
  [privacy-and-consent.md](privacy-and-consent.md).
- Where the cross-module edges above are injected: [composition-layer.md](composition-layer.md).
- What every module owns, including these tables: [reference/modules.md](../reference/modules.md).
