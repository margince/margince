<!-- prose:plain -->
<!-- describes: backend/internal/modules/consent backend/internal/modules/privacy backend/internal/shared/ports/commsauthz backend/internal/shared/ports/jurisdiction backend/internal/compose/jobs_privacyretention.go backend/internal/compose/siteleadnotice.go extensions/eu extensions/apac -->
# Privacy, consent & the GDPR engines

## The authorization engine (`consent`)

`consent` records each lead or contact's answer about a purpose and keeps an **add-only proof log**.
It also checks whether one message may go. Most mail rests on a contract, a reply to a thread
the subject started, or a legal duty. The engine works out the message's **category**, checks
its **proof**, and records a **decision** per recipient:

- **The server checks the category.** A caller can claim a category from
  `internal/shared/ports/commsauthz`. The engine needs proof from the thread, linked records or template.

  The send paths refuse a claim to any **subject-serving** category: a security or privacy
  notice, an opt-out, a note that confirms consent or a record. So only the installation
  itself writes to someone in its own name.
- **The basis is proof.** A reply needs a thread the subject opened by captured chat, or by captured mail
  that passed the sender checks, and only for this recipient. An invoice or a contract notice goes to the company's billing contact,
  else to the buyer on the deal. A recipient the record does not name gets `review`. Service,
  account and security mail goes to a contact at a company with an active contract or a won deal.
  Marketing needs consent, for one purpose only.
- **The decision is recorded twice, before sending.** It is made once when the message is staged.
  It is made again right before the provider gets anything, into `communication_decision`, one row per
  recipient. The row holds the category, the verdict, the reason, the basis and a fingerprint of the
  words. So "why could this message go" is one query, not a search through old mail.

  The proof itself goes into `communication_basis`, not on the decision row. A message that reaches a provider
  always has both rows. The second sees a withdrawal, a bounce or an edit to the words that comes
  in between the two.

  The dispatcher asks once more at the wire (`RecheckTransmit`), after pacing and the file read. A
  stop, or a request taken back, recorded in that time parks the message. The same answer records nothing new.
- A request stays with the record it was made on. A merge binds each request on either record to
  that record's addresses (`recorded_for_addresses`). After a wrong merge, one human's request does
  not cover the other's addresses.
- Supporting proof stays with the company that received the request or logged the exchange.
  Moving a user to another company does not move that proof. A source must still be live and
  visible to the sender. An open deal alone does not prove that the subject asked for a follow-up.
  A fact with no company on record can count for the only company, which must be the default. With more than one
  company on file, its scope needs a human check before it can allow a send.
- The composer reuses proof on file. A user can record what was agreed and when for the recipient,
  sending company and deal. This grants no marketing consent and sends no message. The engine checks again.
  A lead stays a lead; when made a contact, its exchange keeps its addresses and sending company.
- **Withdrawals and stops are separate, and both bind.** An unsubscribe is a consent withdrawal. The
  engine reads it **by class** ("has the subject stopped this kind of message"). That is because a category worked out from
  proof may carry no purpose key to match. `communication_suppression` records the other stops: an
  Article 21 objection, a legal limit on use, a subject's request to stop, a hard bounce. No stop
  ends by itself, and no mode turns either one off.
- A `communication_override` row lets a refused send through for one contact, category and
  sending company. No route records a new one, and the rows on file count until revoked. A row
  grants no consent, and each message gets its own check.

  It turns nothing absolute. `Decision.CanBeOverruledByCategory` asks the question only for a
  reading by the machine that is not absolute and that has a category. The `absoluteDenials` below
  and any refusal the subject decided stay out of reach for every user, so a stop by the subject
  still comes first.

  An `unknown_purpose` refusal is out of reach too, for a different reason. It is not
  absolute, but the request named a purpose key the engine does not know. So there is no category,
  and an override per category has nothing to answer. The fix there is to send again with a purpose the engine knows.

  The user must write a reason. The consent panel lists live exceptions by category and company.
  It shows the first author and date only while saved source rows prove them. If the source is
  gone or its mark is missing, the panel says it is unknown.

  An admin with access to change the contact can revoke an exception with a reason
  (`consent.RevokeOverride`). The list uses the same access check as that write. It is paged,
  so older exceptions stay in reach.

  A merge copies the override to the contact that is kept (`consent.CarryOverridesTx`). Each copy
  keeps the company, reason and first `decided_by_level`. A revoke with any copy's ID reaches
  every copy. Each contact's stream names the copies it took back.

  Article 17 erasure and the retention sweep delete it with the rest of the contact's consent
  record. A standing "write to them all the same" must not live longer than its contact. Article 15 subject
  access exports it (the `communication_overrides` part of `privacy.AssembleSAR`). A subject who asks what is
  held about them has a right to the record that a human decided to write to them, and why.

  An address that bounced for good, an opt-in not yet confirmed and a recipient the check cannot
  name must be fixed before a new send. A rep cannot skip these checks or replace a required
  marketing basis with an exception. The limited baseline lets requested mail go and needs
  recorded consent for marketing.

- **A restricted subject still gets three message kinds.** Three categories still reach a
  restricted subject through a registered template: `security_notice`, `privacy_notice` and
  `optout_confirmation`. A subject is not helped if they cannot learn that their account is under
  attack, or that the product recorded their opt-out. A hard bounce stops even those, because
  no template makes an address that bounces work.
- **Every category ships enforcing, even when left out.** `consent.authorization_modes` can move one
  to `observe` or `warn`. Those record the engine's answer without binding it. That is an operator's
  way back; the shipped mode is enforcing. A category the stored map does not name enforces.

  A map with entries that leaves out any category is refused at write time, naming the ones
  it missed. So a half-written setting cannot leave mail with no check. An empty map is accepted and every
  category enforces, the same answer as storing nothing at all.

  The older purpose-key gate decides only where **no** recipient's category enforces, so turning one
  category changes not as much as it looks. Some reason codes are absolute (`absoluteDenials` in
  `commsauthz`) and refuse in every mode, for any setting. They are the four above, a
  double opt-in not yet confirmed, and a recipient that matches no single subject. Also a consent
  withdrawal, a legal cap on how much marketing a place allows, and a request whose claimed category
  goes against the engine's own.

Marketing consent needs the subject to answer a mail. A double-opt-in purpose needs a confirmed `consent_event`,
completed **only by the data subject**. They complete it with a single-use link mailed to their own
live primary address. No operator holds a token, because a token an operator can read and hand back
proves nothing about the mailbox it should reach. The proof row keeps the address and device that
answered (`confirm_ip`, `confirm_user_agent`, from `httpserver.ClientIP`); the access export leaves both out. A confirm link works only while the record still holds the address it was mailed to.

A refusal names only the address and tells nothing new. The engine is written once
(`consent.NewGate`) and **injected into the send path** (activities) at the composition root. So
consent never becomes an import edge between siblings. Every consent *state* write also adds a
proof row (Article 7(1): the duty to show consent). A fitness test (`consentproof_test.go`) fails any
state write that skips its proof.

## What a refusal leaves behind

**A review is the refused message.** It can still go on. `communication_review` holds one send
attempt that stopped. Where the attempt carried a mail payload and the hold worked, the review points
at the held `scheduled_send` that holds it. Resuming works from there.

Two cases leave a review
with nothing to resume. One is a refused channel reply, because `scheduled_send` carries mail. The
other is a hold that itself failed. That error is not passed on: the user has a right to the refusal
they can act on, not an operator's problem they cannot.

The refusal keeps the status and code it already holds (a consent refusal stays
`409 consent_not_granted`) and adds the review ID beside them. Every client and test already knows
the status. The ID adds a handle a machine can act on. So an agent that gets a refusal can hand the
question to a human, not only report text.

States name what is needed, not who is blocked. `needs_context` is a fact about the message and
stays true for every reader. "Waiting for Anna" stops being true when Anna leaves:

| State | What it means |
|---|---|
| `needs_context` | More proof could answer this. The engine has no reason for the message to stand on. |
| `needs_repair` | No proof can answer it. Something about the message or the address is wrong. |
| `resolved` | Someone closed it. |
| `superseded` | A newer attempt at the same message stands in its place. |
| `cancelled` | Nobody plans to send it. |

Resuming uses the held message again, so a resumed review stages one delivery and not a second copy
of the message. A review can be read by the user who started it, or by a user who holds
`communication_exception:read`. Any other user gets 404, not 403. The fact that a refused message
about a named subject exists is itself something to keep private. A principal that is neither a user
nor a user's agent is refused before the query runs.

The exception dialog shows each refused address, its purpose, company and reason. A new review or
warning version starts with its check box empty.

**An instruction overrides one refusal, by name.** It is a named user sending one refused message all
the same. At times the installation has a reason the engine cannot see. It may be a contract clause, a legal
duty, or a subject who asked in a meeting nobody logged. `communication_instruction` records that decision.

An instruction is never recorded as a consent grant. The refusal stays where it is, and the
instruction sits beside it, naming who overrides it and the reason they gave. A subject may ask later
why a message reached them. They must be shown the refusal and the decision; a grant nobody made would
tell them something wrong.

The refused recipient's decision row keeps the verdict the engine gave it.
That is `deny`, or `review` where the refusal is a reading by the machine. The row carries
`execution_authority='instruction'` beside it. So a query can tell a message that is never refused
from one that is refused and sent all the same.

The legal cap counts mail the provider took and mail about to go out. It joins each delivery to its
transmit check, also under an instruction. Mail parked before the provider took it does not count.
The count is per address, so one recipient's delivery cannot consume another's allowance.

Using an instruction checks these facts:

- **The decision is still live.** A revoked decision, one marked expired or one already used
  allows no send.
- **It is this message.** An instruction is made against one review, and that review holds one message.
- **The scope still fits.** New instructions freeze the recipients, sender, purpose, attachments
  and other message context. A change to that scope needs a new decision.
- **The wording is approved**, where there is a fingerprint to check. After an approved send fails,
  the sender may confirm a small edit keeps its meaning. They must have given the original approval; [Sending mail](../handbook/sending-mail.md) names the allowed edits. The original approval stays
  fixed; the edited message has a separate fingerprint. Other edits need a new decision.
  Older instructions with no fingerprint keep their existing send behavior, but cannot keep approval through this edit.
- **It is used once.** The row moves to `consumed` and names its delivery inside the same transaction
  that stages the message. So a retry, a double click or a job delivered twice cannot use it twice.

An old facts window does not by itself ask for another statement. Each retry checks current
support and stops. The original author, approval, scope and dates stay on the record.

Directing a send answers to `communication_exception`, its own RBAC object, not a part of
consent's settings. The two are different authorities. Consent's settings decide who may change the
rules. This decides who may act against the answer those rules gave about one contact. An
installation that handed over the first has not handed over the second with it.

The check is `requireAHumanAtTheKeyboard` plus the grant, so only the user takes the decision, in a
session. The route is human-only, and no agent or connector records one. `directed_by` names the user.
`directed_by_agent` is never written; older rows may carry it.

Every role that sends mail holds the grant: `rep`, `manager`, `management` and `admin`. Only the
message's author may direct it, since it sends from their mailbox (`heldreason.RefuseAnotherSeat`).
Anyone else gets 403 and no `direct_send`. The grant alone does not say which refusals a seat may
send past. Each refusal reason declares what can resolve it in `commsauthz.RemediesFor`.

- A contact's own stop lists nothing, so nobody sends past it, an admin included. That covers an
  objection, a withdrawal, a limit on processing and a request to stop. It also covers a quote that
  rests on a request alone when the contact opted out of marketing after that request
  (`opted_out_after_request`). A request recorded after the opt-out carries the quote again.
- Every other policy refusal lists the plain exception, so the author can send one message past it
  with a recorded reason. That includes a missing marketing basis, `marketing_consent_required`,
  `frequency_cap_reached` and an opt-in not yet confirmed. Consent rows and the verdict stay as they were.
- A hard bounce and a recipient that resolves to no single contact list nothing. No decision makes
  a dead address accept mail, and an unresolved recipient was never checked for its stops.
- A decision sends the reasons its user was shown (`shown_reasons`); a changed review is stale.

`Review.DirectableBy` is the check both `DirectSend` and a refusal's actions ask.
Staging and the transmit check ask `DecisionSet.ExceptionMayAnswer` and
`instructionStillAnswers` again. A refusal the review did not show, or a stop or withdrawal
recorded after the decision, leaves the direction not used. A new grant lets the held message go
on that basis and records no exception instruction.

A contact can be written to about a thread when three things hold:

- They were To or Cc on an inbound mail a connector captured on that thread.
- Someone who is not one of our seats wrote that mail.
- One of our seats sent a captured mail on the same thread, of the same kind and provider.

Mail our own side sends never counts. Capture files a colleague's mail as outbound, so it never
counts either. So a seat cannot make this ground by copying the contact.

The rule reads the thread key and records its basis against that thread. So it never becomes
standing permission for the contact. It never supports a message the sender calls marketing.
`copiedOnThisMatter` holds the whole rule. A follow-up the contact asked for rests on a message they wrote; [who sent a received message](relationship-graph.md#who-sent-a-received-message) says how the record names that author.

An open deal the contact is a stakeholder on supports a follow-up only when the record shows them
asking about that deal (`requestedNegotiation`). That is mail they wrote or a meeting they joined,
filed on the deal. It can also be a request recorded about the deal, or the request they came in with
when it names the deal. A deal we created is not their request, and a request about one deal does
not carry another. A picked deal with no such request is refused with `deal_not_requested`. The
answer a rep gives in the review form is recorded about that deal, so it is asked once.

A quote on a deal reads only the requests about that deal or about no deal. So a newer request for
one quote does not lift an opt-out for another.

## Reaching the subject without the message that carried the link

Three records exist so a subject's own acts do not rest on a mailbox, a session or a token that has since rotated.

- **A withdrawal credential lives longer than its mail.** `withdrawal_credential` is separate from
  `preference_token` because the two allow different things. The token to read and edit the profile
  rotates, and a withdrawal must live through that change. An old link and an RFC 8058 one-click
  POST still work after the read token has rotated, with no session and no more read authority.

  The credential itself lives two years. One that lived longer than every copy of the message that carried it
  would keep nobody safe. There would be no link left for a subject to click, only a working credential
  for the next user who finds one.

  Leads get a withdrawal credential too, which is what gives a recipient who is only a lead an
  opt-out. A lead who clicks the all-marketing scope records an objection to every marketing message.
  A lead who clicks a credential for one named purpose records a stop for that one purpose, on
  `communication_suppression.purpose_id`. The engine binds it only to a marketing send with the same
  purpose. It leaves the subject's other marketing purposes running, which is what "unsubscribe from
  this list" means.

  As with an all-marketing objection, it leaves the other categories alone: an objection of
  either kind says nothing about an invoice. A marketing message is allowed only once it has a
  purpose. So no marketing send without a purpose exists for a narrow stop to miss.
- **A stop records its maker and its reach.** An Article 21 objection to direct marketing and a
  request to stop all contact are different legal acts with different reach. The objection binds
  marketing alone; the request binds everything but the three categories above. Of the public links,
  only a live preference link can make it. `communication_suppression` records the kind, `source`,
  seat, deciding level and `recorded_through`, which every copy keeps. `lift.go` refuses any lift that the level of the user who lifts it cannot override.

  A passed-on **marketing objection** is marked `decided_by_level='subject'`, because Article 21 is
  the subject's own act. An admin may still correct one a user typed in error, with a reason the
  audit row keeps (`stopcorrection.go`). One the subject pressed on a mailed link stays theirs. A
  passed-on **subject request** keeps the seat's level, so an admin can fix a wrong "stop
  everything" note a user typed from a call. `GET /{contacts,leads}/{id}/consent/stops` shows each user
  which stops they may lift. Nobody lifts a limit on processing here, because that owes the subject
  notice first, and Margince sends none yet.
- **A public fix or erasure opens a case.** A subject who types into a confirm link opens a
  `data_subject_request` in the same transaction. The case gets a reference number and the last day to answer it.
  No row is left behind for nobody to work.
- **A closed case keeps a proof.** The transaction that closes a case writes one
  `privacy_request_proof` row (`backend/internal/modules/consent/requestproof.go`). It records the
  number, the address the request came from, the arrival date and the kind. It also records the
  identity check, the result, the closer and the answer date. The proof holds no other contact
  data, so an erasure leaves it standing. A `not_verified` check closes a case only as rejected.
- **The erasure counts its own work.** `Eraser.EraseContactCounted` runs every step of the erasure on a
  `tallyTx` (`backend/internal/modules/privacy/erasuretally.go`). It counts the rows each writing
  statement touched, by table and verb, so a new arm is counted without a change here. A row two
  statements touch counts twice. Objects outside the database, such as attachment files, are
  named as not counted. The tombstone carries this account, and so does the proof.
- **A request certifies its erasure once.** A replay of reason `dsr:<request-id>` runs the whole
  erasure again, so text written about the subject since the first run goes too. It writes no
  second tombstone or event, and answers the account the first tombstone carries. So a close that
  failed after its erasure committed stores the first account when it is retried.
- **A proof lasts three years past its year.** `ProofKeepUntil` dates it to the first day of the
  year after that, with the year and that day both read in `installation.timezone`. The
  `privacy_request_proof_expiry` job deletes it in the first month of that year, unless the case
  has `dispute_open` set.
- **Expiry takes the requester off the case.** The pass ends the case with the tombstone the
  erasure writes on a subject's other cases (`RetireExpiredRightsCaseTx`), injected by compose. It
  writes an `anonymize` audit row on the case. Every audit reader hides the images older than such
  a row. So the reference copied into the audit row that opened the case is no longer shown.
- **Old cases get a proof too.** A data task writes proofs for cases closed before proofs
  existed. It takes the closer from the latest audit row that moved the case into its status. It
  finds the erasure by its reason, since the case's own reference may be a tombstone. What no
  record shows is marked `unknown`.

## What the engine reports about itself

**A counter shows what the engine decides now.** `margince_communication_authz_decisions_total`
counts transmit decisions since the process started, labelled by verdict, category and mode. The
labels are those three and nothing else. The recipient is not a field of the count and must never
become one. A metrics endpoint is the last place a subject's address should show.

**A report shows where engine and gate disagree.** `DisagreementReportSince` reads that per category
from the verdicts already recorded on every transmit row. A daily sweep runs it, so nobody has to
ask for it. It decides nothing and writes no domain row.

To enforce is a setting a human changes after reading the report. A pass that turned a category
itself would be a second authority over what may be sent. Since every category ships enforcing, the
report is how someone notices a category refusing mail the old gate would have allowed.

## The privacy engines (`privacy`)

`privacy` owns the GDPR code a granted request runs. The DSR **case queue** lives in `consent` (the
`data_subject_request` rows and their HTTP surface). The composition root injects privacy's engines
into consent's handlers.

- **Article 17 erasure** (`Eraser.EraseContact`) clears personal values from domain rows and audit
  images. It removes raw capture, embeddings, attachment bytes and webhook bodies, and cancels kept
  outbox copies ([what stays](erasure-leftovers.md)). Audit IDs, actors, actions and times stay fixed.
  One transaction per subject records the proof and audit marker. A subject under `legal_hold` cannot be erased. Erasure drops preference links first, matches originals by whole address and keeps held ones.

  Removing an attachment queues its object key in the same transaction. The hourly `stored_object_reap`
  checks live references and removes bytes after 24 hours (`ProvisionalObjectGrace`), for up to 4 minutes.
  A later remove renews the intent. Files no record needs go within 25 hours; a long queue can take another run.

  Background tasks use earlier proofs and stored links to clear old copies while keeping later
  edits and held content. Request references go after their linked copies.

  Weekly items cleared in full also match their erased label. A user can edit that label, so it
  can match the wrong copy. Closed requests whose identifiers the machine retired match too. Any hold, a case with
  `dispute_open` set, or a conflicting CRM write defers these fixes. Nightly retention retries them.

  Full names and addresses are removed from notes without a contact or lead link. Other text stays.
  Held notes, name matches, shared text, signatures and matched uploads get a notice for human review.
  Files and search copies stay as they are. Possible matches stay out of subject exports.
  An admin must restore review access before retrying when no reviewer can read the record.
- **The suppression list** hashes each erased address and handle. Capture, import and typed creates
  refuse a later match. Public booking can still create one; refusal there would reveal erasures.
- **Article 15 subject access** (`AssembleSAR`) requires `contact.delete` and full row scope.
  One audited export (`action=export`) includes the subject's records, consent, kept copies and mail sent or received, not mail filed on their employer alone.
  Held mail can supply the subject's verdict and party facts; its content audience still applies.
  The contact who made the link gets their role and state, with the target's notes and id left out.
  Each weekly-plan audit image must prove its own subject link; a later link proves no earlier label.
  Private mailbox content stays hidden.
- **The daily retention check** runs as the `privacy_retention` River job every `24h` by default.
  `RetentionService.EvaluateInstallation` applies each policy in one audited write per overdue record.

  Each workspace's failure stays on its own job. Held records and activities linked to held
  contacts, companies or deals are kept as they are. An unknown policy scope is skipped with a logged error.

  `consent.SeedDefaultRetentionTx` supplies the defaults. Time alone archives rather than destroys
  domain records, so they can be restored. Other defaults erase copies or derived data: raw provider
  originals (`raw_capture`, 90 days from import), AI call payloads and deal-risk day rows.

  `activity/transcript` and `contact/no_consent_no_deal` start with no policy row; an admin can add
  one. Transcripts follow the activity archive policy. Only Article 17 destroys contact data.
  `backend/gates/retentionseedcoverage_test.go` records why each scope without a row has none.

  Retention never deletes a stop. `anonymize` binds stops and withdrawals to address hashes
  (`address_hash`, `privacy/retentionstops.go`), keeping no addresses. A merge first binds each stop
  to its own record's addresses. Later stops use `contact.anonymized_address_hashes`.

## The single-transaction cross-store exception

`privacy` writes tables it does not own when a transaction must erase a subject.
The allowed writes and their reasons are in `crossStoreWrites` in
`backend/gates/tableownershipwaivers_test.go`. The table ownership gate holds each one.

Four of those show *why* nothing else can reach them:

- A **channel identity** is the key an inbound message would bind the subject by again. So it must
  be deleted in the same commit that hashes it into the suppression list.
- A **LinkedIn ghost** holds the subject's name, company and address, imported from a user's export.
  The subject is never asked. No contact-keyed clause can see it, because a ghost is not a
  contact row.
- The **interaction edge** would be left to a bus consumer without this. An Article 17 duty carried out
  by an event fails, and nobody sees it, when the bus is behind.
- A participant's **address arm** exists for a party who is not a record. So it lives through
  the `contact_email` delete and would keep the erased address open to a new match.

A data-subject duty must reach **every** store that holds the subject, in that one transaction per
record. To route each delete through the module that owns the table would give up the all-or-nothing promise.

Privacy's deletes are one of the agreed cross-writer exceptions to "a module writes only its own
tables." Every such write is **agreed per table** in `backend/gates/tableownershipwaivers_test.go`, with a
reason that stands alone. A waiver with no reason, or an out-of-date one, fails the test. See
[reference/modules.md](../reference/modules.md) for the map of who owns what and
[write-backbone.md](write-backbone.md) for the write shape these deletes still follow.

## What an erasure reaches in the AI telemetry, and what it does not

With payload capture on (`ai.capture_payloads`, opt-in), `ai_call_payload` holds each model call's
request and response, unless [ai-egress.md](../reference/ai-egress.md) says it is not kept. A reading
of a meeting transcript sends the transcript, so that is the longest copy of someone's words here.

An erasure reaches that table two ways, and they cover different calls.

**By the named subject.** A call that said which record it is about carries that record on `ai_call`
(`subject_type`, `subject_id`). The erasure deletes the payloads of every call that named the subject,
an activity of theirs, or a lead erased with them. This is the path that reaches a transcript. A
transcript gives names, not addresses, so it can hold a whole meeting without one address in it.

**By content.** Any payload whose text names one of the subject's addresses is deleted. The match deletes too much by design: to delete too much captured telemetry can be put right, while to delete not enough
personal data cannot.

**The named subject covers only calls carrying one.** A call whose input covers more than one record names
none. A list that is right half the time is a name nobody can trust for a delete. Those calls are
reached by the content match or not at all.

What reaches them in the end is the `ai_call_payload` retention window
an installation sets. `backend/gates/aicallsubject_test.go` is the census that keeps the covered half
complete. Every model call in the tree either names its subject, says why it is about no single
record, or is listed as owing one.

## The installation's jurisdiction

An installation runs under one jurisdiction, stored as `installation.country`. It comes from
`workspace.country` in `margince.yaml`, from the setup claim, or from the Jurisdiction settings page. Packs are extensions (`extensions/eu`, `extensions/apac`, `extensions/us`), built in through the
`ports/jurisdiction` seam; see [extensibility.md](extensibility.md), and [messaging-policy-packs.md](messaging-policy-packs.md) for where their rules are read. Core code never names a
jurisdiction.

The selected pack is the default legal entity's jurisdiction, its only one. Someone acting uses their own
entity (`legal_entity_member`, else the default); a record nobody acts on uses its owner's
(`consent/recordentity.go`). Messaging rules: [Which rules a send follows](#which-rules-a-send-follows).

- With no jurisdiction set, requests get one calendar month (GDPR Art. 12(3)). Retention keeps the
  longest floor of every compiled-in pack, so a new release exposes no mail that was kept safe the day
  before.
- A change to a weaker floor carries the old one. The change writes `privacy.retention_floor_carry`
  in the same transaction. Mail sent or received before the change keeps the old floor until its window
  closes. The carry is never lowered.
- An owner's delete of captured mail, and a retention erase, check the floor in force again inside the
  transaction that destroys. So a change between choosing and destroying cannot destroy mail the floor keeps.
- Boot refuses a stored code with no compiled-in pack, in the api and in the worker.

`privacy.ResolveFloorPolicy` resolves the floor once per decision. Every path that destroys data passes
it down.

### Which rules a send follows

`consent/ruleselectors.go` holds two selectors. Each recipient of a message is put to them on their own.

- **Marketing rules follow the recipient's jurisdiction**: the advertising cap and label, how to
  object, the opt-out receipt and the marketing exception. A jurisdiction a human stated for the message
  wins; else the contact's `address_country`, then their primary employer's, or a lead's company's.
- **Data protection follows the sending legal entity's jurisdiction**: the controller, its legal
  name and address, and the privacy contact in the foot. `storekit.LegalEntityOf` reads the sending
  user's membership; none, or an archived entity, gives `installation.country`. Staging stores the entity.
  A recipient pack that sets `data-protection-follows-recipient` takes disclosures and deadlines.
- **The legal basis follows both, the stricter winning**, and its warning cites both laws (see
  [messaging-policy-packs.md](messaging-policy-packs.md#which-country-judges-a-recipient)).

A recipient whose record states no jurisdiction, or one no pack covers, has no recipient pack
duties. The sending entity's pack alone judges the legal basis. Marketing still needs consent, as
the verdict asks for it everywhere, and the send path always adds the unsubscribe link. The email
domain, the jurisdiction of the user who sends and the least strict pack never stand in for the recipient's.

Each decision row records its recipient's ruleset (`ruleset_codes`, `ruleset_version`, and a compiled
pack's `ruleset_digest`) and the `data_protection_country` of the user who sends. Preview and staging refuse an advertising subject without a recipient's label (`subject_label_missing`).
They also refuse recipients whose packs fix different labels (`subject_labels_conflict`); no exception passes either. `CheckMessage` parks a delivery that got past them at transmit; all three ask `subjectLabelCheck` in `internal/modules/consent/requirements.go`. One message goes to every recipient, so its foot carries
each recipient's marketing duties.

### Request deadlines

A pack may declare a deadline per request kind (`SubjectRights`), in calendar units or in hours. A kind
it leaves out gets the GDPR month. The confirm link and a request filed by hand share one resolver.
Each request stores the rule as `due_rule`, such as `gdpr` or `vn v1`.

A request filed by hand may carry an earlier date, stored with `due_overridden`. A later date gets
`422`. A row filed before this has a NULL `due_rule`.

### Retention floors

A retention action that destroys data must not break a legal floor. The **`de`** (German) pack
declares GoBD retention classes.

The retention check takes the selected pack's floor for business correspondence, or the longest
built-in floor when no jurisdiction is set. It keeps outside business correspondence (a *Handelsbrief*) from being destroyed
before that floor. An internal note or task is not correspondence and carries no floor. A fitness test
pins that line (a 400-day email lives on; a note as old as that is erased).

**What makes correspondence a *Handelsbrief*.** Either of two things, each recorded on the record
itself when it happens, not worked out again later:

- **A deal it is filed under goes through**: `won`, or carrying an offer past draft.
- **It is filed under a project.** A project is business work from its first day. So its
  correspondence records a real transaction whether or not a deal on it has closed. This reaches mail
  from a deal the customer turned down, and from delivery work years after the deal that started it. The deal
  rule alone misses both.

**Only Undo filing removes the mark.** To take the activity off the project, to archive the
project, or to end it all leave the class standing. The proof behind it cannot change either. The
project's name is copied when the activity first counts, so a later rename does not change what the
record says. The one way out is **Undo filing** (`POST /activities/{id}/project-filing/undo`). It is
a decision only a human makes: a named user who holds `activity.update`, with a written reason.

- It removes the activity from its project, and removes the class together with the proof for the
  project filing. One transaction carries that change, the audit entry (the reason and the name of who
  decided) and an `activity.updated` event carrying `project_filing_undone`.
- It is allowed only when the project filing is the **only** basis. A `won` deal, a sent offer, a
  pin set by the data controller or a deal link that still counts keeps the class (`409 other_basis_remains` /
  `qualifying_deal`). An activity a statutory retention hold has already restricted always keeps it
  (`409 restricted`). A legal hold on any record it is linked to, the project included, comes before
  the undo (`409 legal_hold`).

  A project the user cannot see still holds the activity
  (`409 hidden_project`). The read shows such a project with no name, and a decision about it as only a
  time. `GET /activities/{id}/project-filing` gives the same answer, plus the decisions already
  made, so the screen and the write cannot disagree.
- The database enforces the same rule below. The class may be removed only inside a transaction that
  declares the undo for that one activity. The row must not be restricted, and must have no proof and
  no project link left. The declared undo may delete project-filing proof and nothing else. Every other
  change to the class or its timestamp is still refused.
- An agent never decides it, even with an admin's passport. It can stage the new link that files an
  activity under a project, and release it outside a built-in scheduled run. It can do so only while the undo could
  still take the filing back. In three cases a member releases the new link in the CRM. The activity is restricted, held
  through a link, or covered by an open erasure request. There, that filing would
  last for good.

To keep data too long is something a privacy authority may question later, while destroyed data
cannot come back. So the undo is narrow, and the database refuses what the writer refuses.

## A website lead is told before it is kept

A site read can name somebody on a company's team page. Accepting them as a lead
also sends them the Art. 14 privacy notice, before any other message. It is the
same `privacy_notice` controller mail a contact gets, in the installation's mail
language. Its link opens the same disclosure page.

- **One transaction.** Spending the approval, the lead's capture and the
  staged notice commit together. When the notice cannot be given, the capture is
  undone and the record of why commits in its place
  (`sendArticle14Notice` in `internal/compose/siteleadnotice.go`). A failure of
  the transaction itself commits nothing, so deciding again retries it.
- **A published address is required.** Somebody whose page printed no address is
  never kept.
- **An address another lead holds keeps nothing.** The website's copy is not
  stored and no merge is proposed. The existing lead is left as it is.
- **A failed notice deletes the lead.** No address, a refused send or a hard bounce
  deletes the lead, its notice mail and its captured original. The contact's entry
  in the site read is removed, and the accepted proposal is emptied
  (`privacy.EraseUntoldLeadTx`).
- **A lead waits for its notice.** It cannot be made a contact, claimed, given
  an owner, routed or merged until its notice has been sent for 72 hours without
  a bounce. When the provider took the notice but its receipt was lost, the 72 hours
  count from the handover to the provider. A website lead with no notice record is held too.
- **Only the accept can make a website lead.** The website source
  (`provenance.WebsiteLeadSource`) is reserved: no create request or import may
  set it, and nothing changes it later. The notice and the erasure check the
  proposal and the proof row the accept wrote, not the lead's own columns.
- **The proof row names nobody.** `lead_privacy_notice` records the wording
  version, the language, the delivery and the outcome. After a failure it is the
  only record left, apart from rows under a statutory hold.

A notice mail under a statutory hold stays until the hold ends. Ending a hold
clears the delivery the same way an erasure does, which empties its recipients.

The lane stays closed until a reviewed wording is named. `siteLeadNoticeReviewed` holds the
`privacy_notice` version that passed legal review, and zero means none has. Staging, the check
before a decision and the accept step all ask `siteLeadLaneRefusal`.
`TestSiteLeadCaptureOpensOnlyWithAReviewedNotice` fails when the accept path stops calling the
notice step. It also fails when the reviewed version is not the version the build sends.

## A contact who reaches out

Mail from a contact shows that they gave their own details; for `bulk_mail_attested`,
`inbound_sender_authenticated` must also be true. Before closing old cases, the data task reads
the stored mail with capture's parser and checks that proof. Mail with no proof stays unknown.

An unknown source needs review. It has no legal deadline and no send route. A missing mail, a
reply from our team, or a capture date cannot prove where the details came from. A source with a notice duty keeps that duty when its date is unknown. The capture date gives the latest possible deadline; the notice may already be due.

A user with privacy access answers how the details came in and gives the proof, in **Settings →
Privacy** or a drawer on the contact page. Both sit under the same access check. Each answer maps
to one existing source kind and changes only the notice duty and the disclosure text.

Send permission reads the original source record, so a confirmed source never lets a send through.
A contact who gave the details needs no separate notice. A known past date is used as given; a
missing one uses the capture date as a bound. The clock never starts again at review.

A data task moves live cases with an unknown source to review. It keeps their audit history,
finished decisions and mail already on its way. If a send fails, the source is checked again.

When a contact writes to us or books a meeting, every still-owed notice duty closes. The same holds when they send or accept a meeting request. This holds for every original source. The confirmed source stays recorded. The closure and audit name the mail or meeting.

Queued disclosures and finished outcomes stay as they were. The opener, source preview, event consumer, failed-delivery handler and repair task use one evidence rule.

When an operator turns on [security release notices](../how-to/run-margince-securely.md#security-release-notices), the API asks GitHub for a public file. GitHub sees the network address and time. The request carries no version, installation ID, cookie or workspace data. The check starts off.

## Where the code lives

| | |
|---|---|
| The authorization engine | `internal/modules/consent/authorize*.go` (`AuthorizeStagingTx`, `AuthorizeTransmit`) |
| The shared names | `internal/shared/ports/commsauthz/` (category, basis, phase, verdict, mode) |
| Decisions per recipient | `communication_decision`, `communication_basis`, `communication_suppression` |
| Standing user overrides | `internal/modules/consent/override.go` and `internal/modules/consent/overridecarry.go` (`Allow`, `RevokeOverride`, `CarryOverridesTx`, `communication_override`), with `internal/modules/consent/overridechain.go` holding the path a revoke takes across the copies a merge made, and the lock that keeps a merge from running before it; the merge reaches the carry through `internal/modules/contacts/overridecarry.go`, which owns the port and not the table |
| Consent state + proof log | `internal/modules/consent/` (`consent_purpose`, `contact_consent`, `consent_event`) |
| Article 17 erasure | `internal/modules/privacy/eraser.go` (`NewEraser`, `EraseContact`) |
| Article 15 SAR | `internal/modules/privacy/sar.go` (`AssembleSAR`) |
| Retention check | `internal/modules/privacy/retention.go` (`RetentionService.EvaluateInstallation`), run per workspace by `internal/compose/jobs_privacyretention.go` in `cmd/worker` |
| Refused sends and who directed one | `internal/modules/consent/review.go`, `instruction.go`, `instructionconsume.go` (`communication_review`, `communication_instruction`) |
| Withdrawal credentials | `internal/modules/consent/withdrawalcredential.go` (`withdrawal_credential`) |
| Duties to tell | `internal/modules/consent/noticecase.go` (`privacy_notice_case`) |
| A website lead's notice | `internal/modules/consent/leadnotice.go` (`lead_privacy_notice`), `internal/compose/siteleadnotice.go`, `internal/modules/privacy/erasure_untoldlead.go` |
| Decision counters | `internal/modules/consent/decisioncounter.go`, exported by `internal/compose/authzmetrics.go` |
| The engine-and-gate report | `internal/modules/consent/authorizedisagreement.go`, run daily by `internal/compose/authzdisagreement.go` |
| Cross-store agreement | `backend/gates/tableownershipwaivers_test.go` |
| Jurisdiction packs | `internal/shared/ports/jurisdiction/`, `extensions/eu/`, `extensions/apac/` |
