<!-- describes: backend/internal/modules/activities/classifybody.go backend/internal/modules/activities/mailservicerequest.go backend/internal/compose/owedverdict/prompt.go backend/internal/compose/mailworker.go backend/internal/compose/ownerassessment.go backend/internal/compose/ownerprompts.go backend/internal/compose/ownervotes.go backend/internal/modules/ai/mailbinding.go backend/internal/modules/ai/maildispatch.go backend/internal/compose/mailroute.go backend/internal/compose/ownerguidance.go backend/internal/compose/ownerinstructionprompt.go backend/internal/compose/mailguidancekinds.go backend/internal/compose/certcase_ownermail.go backend/internal/modules/ai/taskinstruction.go backend/internal/modules/ai/taskinstructionstore.go backend/internal/modules/ai/taskinstructionworkspace.go backend/internal/compose/maileval backend/internal/compose/mailevalcmd backend/internal/modules/activities/mailassessment.go backend/internal/modules/activities/mailassessmentsource.go backend/internal/modules/activities/mailevidence.go backend/internal/modules/activities/mailattention.go backend/internal/modules/activities/mailinstructions.go backend/internal/modules/activities/mailselection.go backend/internal/modules/capture/mailrevision.go backend/internal/modules/capture/mailqueue.go backend/internal/modules/capture/threadwakehidden.go backend/internal/compose/mailcontrols.go backend/internal/compose/processoroperations.go -->
# How Margince assesses email for one reader

A salary negotiation can deserve a reply and still belong to its participants. An invitation
can be safe to share and useless in the reader's queue. Margince therefore answers three questions
separately. Who can see the evidence? Does this reader need the message? Who owes a reply or a delivery now?

## What the classifier reads

The [message classifier](../../backend/internal/modules/activities/classifybody.go) uses the
sender’s words to judge a commitment, a meeting or a reply. It leaves out address headers,
quoted lines and marked signatures. It replaces links with a marker. For a long message it
keeps the opening and looks for a request, a promise or a question within the same space.
A gap separates passages that were apart in the email. A reminder can quote only a continuous
passage. Neither a gap nor a link marker can appear in that quote.

## Shared labels and private attention

A first-time sender check decides whether to create records. A thread review decides who can
read the mail. The shared classifier labels messages the workspace can read, including chat.
The private assessment asks what one reader needs. A salary negotiation may require a reply
while staying private. A private verdict can neither open a thread nor create a contact.

The hourly worker tries shared labels first because the label is part of the private evidence
revision. A failed shared pass still lets the private queue run while the worker has time. The
job reports errors from both passes. Disabling the shared worker stops both.

A provider can file its own invitation in Sent. Capture records a digest only for a recognized
calendar copy. Both passes check it against the subject and complete body. On an original
outbound calendar email eligible for shared labels, an exact match earns the meeting label
without a model call. The private pass can recognize the notice without sharing a reader's
decision. Edits, forwards and partial bodies do not qualify.

## Follow one message

1. Capture records one import per mailbox. For classified mail the revision check keeps an
   unfamiliar message pending even after an ordinary exchange with the same sender. The claim
   binds the body, subject, participants and document revisions. The writer checks again under
   lock. With revision checks enabled, the reviewer reads beyond the inbox preview.
   The [body limit](../../backend/internal/modules/capture/mailrevision.go) and
   [document limits](../../backend/internal/compose/confidentialitydocuments.go) bound the review.
   A calendar file must include the full invitation, including folded notes. An embedded
   attachment, unreadable page or missing text keeps the message on hold. Partial evidence
   can still justify restricting access. It cannot clear the message. A second importing seat can still
   limit access. The existing audience calculation, private-contact retraction and visibility
   checks apply. The owner category grants no access to any downstream reader.
   A recognized document signing link holds the email at capture, including on a shared
   mailbox. Masking the token keeps the service route so a verified assignment can still
   appear for the recipient. During privacy review the same signal in the message or a
   document excerpt prevents an ordinary verdict without sending it to a model.
2. The owner pass takes the importing colleague's current grants. It checks content visibility
   before reading. A verified address must cover the relevant mailbox and time. A copied reader,
   a list or a shared sender supplies no direct assignment. Earlier visible mail can explain
   “Approved.” A historical import may arrive years later. Capture marks the original
   wording and conversation on new messages. An edit removes that mark. When the database
   update happened after the reply, both messages need intact originals, matching source
   times and delivery times in the same order from one mailbox generation. A forward to
   oneself supplies no such proof. Provider clocks can reflect a mailbox migration.
   They order private context only. They cannot verify authorship or grant access.
   Capture saves files before it links the original. A first link to the same source
   keeps the proof when both rows were created in the same transaction. Removing or
   changing that link invalidates the proof. Existing rows gain no new proof.
   A colleague may import the message first. When the sender’s own mailbox later
   confirms the Sent copy, capture keeps the original proof only if the complete
   text and every attachment match. A shared address alone cannot prove who sent it.
   Subsequent mail can withdraw a suggestion and cannot explain an earlier choice.
3. A machine message that matches a complete file share template becomes automation
   without a model call. The waiting list checks the body again on read. Add “Can you
   check the amounts?” and the row returns immediately. Only the separate note can support
   a private suggestion. It needs an exact citation and verified delivery by Google Docs
   or Drive to one direct recipient. Quoted text, changed originals and extra links fail
   that check. Unrecognized machine mail with a positive work vote normally goes to review.
   A service can also deliver a real assignment. The
   [service check](../../backend/internal/modules/activities/mailservicerequest.go)
   requires an authenticated sender, a verified direct recipient and an intact original.
   It matches an explicit assignment or signature request in the service's own wording.
   A signing receipt can record delivered work. It creates no request.
   A business document or a request about a contract can draw the reader’s attention
   while the question of who owes the next step stays open. An enabled model can still
   review that question. A share or a mention alone also creates no request. The rule reads the
   notice itself without following a link. It can suggest one private review even when a
   file remains unread. The notice proves delivery. It cannot prove the sender's customer
   is trustworthy or the request is still open at the service. Existing work, settlement,
   later unread workspace mail in the thread or a reader correction takes precedence.
   A matching subject in another thread cannot prove completion. A suggestion creates
   no task and grants no access. An intact, authenticated Gemini notes message to one proven
   reader counts as meeting notes when its subject names a meeting. The model then reads the
   notes in their own language and judges whether the meeting was work. Without a model the
   notes stay unresolved. The generated next steps cannot assign a task. The text stays
   available for meeting and privacy review. A reader's correction still wins.
   Quoted history cannot create a promise. A direct request from a human sender needs an
   exact authored clause and supporting evidence. The same text in a copy or a conditional offer
   cannot produce a reminder. A forward needs a separate note above the original header.
   An excerpt or unread file can support a positive work decision. Neither can dismiss the
   message or establish a task. A verified direct request can stand on its own when
   only images remain unread. The complete message must make sense without them.
   A reference to an image in the subject or body keeps the request open for review.
   A provider-filed calendar copy needs a matching body digest
   and an unannotated event. For a booking, the management link must match in the invitation
   and the calendar file. Text storage masks the guest token. Calendar review unfolds lines
   before masking them. An extra request in the schedule, guest list or reminder prevents
   the shortcut. The category alone cannot hide mail from the waiting list.
4. The writer compares the import, source, participants, prior context, owner changes and document
   revisions again. A late answer loses to a correction. A clear records the owner's decision to
   remove the category. Repeating a machine result leaves the version alone. A new owner receives
   no other reader's result.
5. A reader can correct a category in the email drawer. A correction that sets aside a message
   leaves it available in the hidden waiting list. Mark it as work or clear the correction to
   undo it. An accepted request remains visible. The tool and drawer call the same writer.
   Capture still owns its label and sentiment. Existing request and commitment writers keep
   their settlement, renewal and duplicate checks. Suggestions create no tasks.

## What the model can read in a replay

A buyer asks for a proposal. The next reply says “Noted.” A third message asks for a meeting.
The last reply explains the exchange. It says nothing about whether the proposal went out.
The [reader check](../../backend/internal/modules/activities/mailassessmentsource.go) looks up
earlier turns and assigned tasks separately. It checks both the task and its source.
Holding the request removes its task from the evidence. A later edit cannot supply the
state of the task at the time of the message. Missing history leaves that question open.
The reader gets no count of hidden messages. An empty history cannot establish that a reply
has no earlier context.

The [evidence builder](../../backend/internal/modules/activities/mailevidence.go) strips marked
quotes and signatures before keeping the beginning and end of a long message.
The [model request](../../backend/internal/compose/ownerprompts.go) limits the current
message and marks excerpts. Quoted text from that message may go with it. Separate thread records and task text stay local.
Only the current author's own
words can support a new request. The model cannot complete the proposal task.

The [clause check](../../backend/internal/modules/activities/mailobligation.go) keeps the
surrounding sentence intact. For example, “If the buyer agrees, I will send it” cannot
become an unconditional promise by quoting only “I will send it”. A repeated clause leaves
the source ambiguous. The reader can still see the message when the check finds no task.

In a paid replay the first model can establish useful work and leave the next action open.
If the second model is unsure or agrees on work below its confidence floor, the owner keeps the work label
with an unresolved action. A conflicting category does not get this fallback.
Missing usage on an otherwise successful call prevents the queue from marking the import
complete. The reservation stays charged.

## Layers above the core decision

The core prompt owns the answer format, the labels and the safety rules. A reader can add
their own instructions on top, saved under Settings → Account through
`GET` and `PUT /me/ai-task-instructions/{task}`. Only a human session may write them.
`mail_assessment`, `draft_reply` and `rewrite` take them. Reply drafting and rewriting take
text alone: no kinds, because their words decide nothing about access or privacy.
`ownerinstructionprompt.go` puts the layers into both kinds of request as a fenced data block.
Its notice says that notes never change the format or a rule. A rewrite covers mail, a task or
a note. Its notice adds that notes shape the wording only and never add content. They give way
to the button the reader pressed. With no notes saved, both run under core alone.

The layers are core, then the workspace's own instructions, then the reader's own. A later layer
can add or narrow and never removes a rule.

The workspace layer has the same shape as a reader's: short text and kinds of mail that
count as work or not. An admin with the `ai_routing` grant reads and writes it through
`GET` and `PUT /ai/task-instructions/{task}`, again for a human session only. It applies to
every reader's mailbox and goes in the model input before the reader's own, so on the same
point the reader's words win. Both layers pass the same checks and the same scrub. A change
of it is audited like a reader's and changes every reader's configuration.

A calendar copy, a file share without a note and a verified task event keep their local
answers. Saving an instruction sends none of them to a model. A reader's correction stands.

When the worker needs a first decision, it asks which named kind fits the message. A mixed
or unclear subject matches none. For each free-text note in `ReaderGuidance`, the same call
asks whether it includes the message, excludes it or does neither. The core questions ignore
these notes. Follow-up checks and the privacy review receive no preferences.

The last matching layer wins. A matching written exception takes precedence over a broad kind in the same layer.
The worker applies the preference after checking for an action. An exclusion cannot dismiss
a request, a promise or a message with incomplete evidence. It can dismiss sensitive mail,
because the result ranks one reader's own mail and changes no one's access. An inclusion also
counts for a message with incomplete evidence. A recorded review can replay the match without a new call.

If the model leaves out an answer about a rule, or gives one that was not offered, the worker
ignores every rule for that message and keeps the core decision. One lost answer could be the
exception to another rule.

A decision stores two facts about its instructions. `layers` names the layers the model really
read. A mail with a disputed direction skips the first decision, so it names `core` alone.
So does a request that fails the safety check or grows too large with the notes: the worker
builds it again without them. A layer still counts as read when the worker ignored the answers about it.

`configuration` is the fingerprint of the instructions offered for that mail, workspace and reader
together. It is `core` with nothing added, otherwise a hash of the text and kinds. Mail judged
without preferences, such as Gemini meeting notes, always has `core`. A reviewed re-run reads it with
`InstructionStore.Fingerprint`, names it in its preview and folds it into its review version,
so a change of instructions invalidates an older review. Each change is audited with the
fingerprints before and after, never the text.

## When the instructions change

A reader dismisses newsletters with a note and later rewrites that note. The old decisions stay in
force: the category, the suggestions and the place in the waiting list do not move. Saving a note
queues no mail and calls no model.

Opening a mail compares its stored `configuration` with the one it would be offered now. If they
differ, the API answers `instructions_changed: true`. Changing the note back clears the mark. A
colleague's note never marks this reader's mail, and a workspace change marks every reader's. A
choice made by hand, a local decision and a decision without a stored configuration are never marked.
Neither is mail read by an agent that may not read the notes.

The mail is judged again when something else queues it, such as a settled privacy decision. The
worker then asks once under the present instructions and replaces the old decision. If that pass
fails after dispatch, the old decision and its mark stay until the evidence or the instructions
change again.

## Control the pass

Each new message gets its own privacy check by default. The other switches start off. See [configuration](../reference/configuration.md) for their values.
Keep the queue and model calls off during offline evaluation. Apply the same configuration to every participating process.

| Switch | Effect when enabled |
| --- | --- |
| `MARGINCE_CAPTURE_CHECK_MAIL_REVISIONS` | Check new classified mail individually before accepting an earlier clearance. |
| `MARGINCE_CAPTURE_QUEUE_MAIL` | Mark new seat imports for local assessment and drain them after capture classification. |
| `MARGINCE_CAPTURE_ASSESS_MAIL` | Allow the worker to ask models about original mail the local check leaves open. Requires the queue. |
| `MARGINCE_ACTIVITIES_MAIL_ATTENTION` | Show private categories and accept corrections. Only human choices and exact machine notices can hide waiting rows. |
| `MARGINCE_ACTIVITIES_MAIL_SUGGESTIONS` | Show current proposals in the private category view. |

### Turn off model calls

Clear `MARGINCE_CAPTURE_ASSESS_MAIL` and restart each worker. Leave the queue on for
local decisions. Clear the queue switch too to pause new claims. Neither change removes
manual choices. The shared sender excerpt, link masking and signing invitation holds
apply even with the queue off. Turn off the attention and suggestion switches to hide their effects.

Leave the schema in place. The [sender rule](relationship-graph.md#who-sent-a-received-message)
also applies with the queue off. If you [roll back the migration in development](../how-to/apply-migrations.md),
stop writers until you restore the new functions. The old functions can count a member's mail
against a contact again, and a completed data task will not run again on upgrade.

The queue downgrade returns up to 128 waiting imports to the old worker. It refuses
larger sets so the schema change cannot rewrite an entire mailbox. To prepare a larger
downgrade, stop capture writers and repeat this statement in separate transactions until
it changes no rows. Keep the workers stopped until the downgrade finishes.

```sql
UPDATE public.capture_import SET mail_waiting = false, mail_due_at = now()
WHERE id IN (SELECT id FROM public.capture_import WHERE mail_waiting LIMIT 128);
```

### How the worker asks for a review

The [worker](../../backend/internal/compose/ownerassessment.go) checks the reader's access
and the revision again before each question. The [request](../../backend/internal/compose/ownerprompts.go)
contains a masked excerpt of the current message and at most 640 characters of the masked
history quoted below it, so the first decision can already see earlier mail. A longer review
sees all the quoted history the evidence keeps. Earlier records and task text stay local. Both model calls declare the
activity for the processing restriction check. The router records usage without the payload.
Each queue attempt has its own correlation ID. It links the calls to the worker result and,
when a prediction is saved, to the audit entry through the outbox event. A retry gets a new ID.

The [mail route](../../backend/internal/modules/ai/mailbinding.go) asks the model on the
Premium decision tier, or the tier set for `mail_assessment` under **AI tasks**. It writes
its review on the first tier of the `mail_assessment` ladder that answers at the same
host, so the private text reaches one vendor. Mail does not fall back to a second tier.
The ladder is `frontier`, then `premium`, then `cheap_cloud`. So mail reviews on the
strongest tier at that host, unless a `task_ladders` entry for `mail_assessment` sets
another order.
With no model on that decision tier, or no ladder tier at its host, mail assessment does
not run. The Gemini preset puts `mail_assessment` on `premium` and holds Google's decision
model as a commented `premium_decisions` line; take the `#` off it to turn mail on.

An upgrade copies the Default decision model onto the Premium tier once, where a stored
binding has a Default one and no Premium one. So mail then asks that model, and an admin
may change it under **Model tiers**. A binding read from a config file gets no copy.
Use a gateway for both models or for neither, and check the two hosts before turning
mail on. A key alone cannot select a provider.

Check the preview for **Private mail assessment** before enabling the switches.
It should show the decision model first and one review tier at its host.
A blocked reviewer or a reduced budget stops the worker before the first paid call.
If Gemini omits the model name on a decision, the [router](../../backend/internal/modules/ai/maildispatch.go)
uses the configured model and still rejects a different name.

For work and privacy, wording can choose which question the model gets. It never gives the answer. A pattern knows
a few phrases in a few languages, and “Payroll software recommendations?” matches the same
word as a payslip. A cue for sensitive wording therefore protects the message until the model
answers, and the worker asks the privacy question if no earlier answer reported private
content. An explicit confidentiality mark in the subject keeps its protection. A disputed
direction does too. A notice that looks like work goes to review, and an undecided review
leaves it unresolved.

The [selection rules](../../backend/internal/compose/maileval/route.go)
check work, sensitivity and possible obligations separately. The worker can ask for a
specific passage before requesting a full review. A missing answer or missing usage cannot support a decision. A disputed direction cannot support an assignment.
A proposed meeting time change can need a response from each recipient.
A reviewer can flag that choice for attention. The group question alone cannot
establish a personal assignment. A request inside a shared file notice needs its
own evidence. A payroll reply on a mailing list goes to the model like any other reply.
An invitation to a project can change access without creating an obligation. The reviewer
checks for a separate request. It also checks whether a sender who postponed work has
committed to doing it later.
No result grants access or writes a task. The budget for a recorded sample does not
limit spending on future mail. Compare costs on the same messages at the same rates.
Keep the other tasks and their models fixed. Add every paid `mail_assessment`
attempt, including retries. Check the usage report for unpriced calls.
If a decision comes back without token counts, the router rejects the answer
and records zero tokens. The provider may still charge for the call. Compare
these attempts with the provider bill before you count any savings.
Check worker results and the queue for deferrals and missing answers. A request
deferred before inference leaves no usage record.

The worker reserves a model pass before dispatch, under a key made of the evidence revision and
the offered instructions.
A missing binding, budget deferral or processing restriction before the first call
returns that slot. Once a call may have gone out, another claim with the same key as the last
reservation cannot pay for it again. A failed pass can therefore leave mail without a prediction.
A new evidence revision, or changed instructions, can be assessed again. A payload that fails the safety check
stays unresolved. If only the privacy question fails that check, the message counts as private. File names contribute topic cues locally and stay out of prompts.

The [queue](../../backend/internal/modules/capture/mailqueue.go) reads up to 64 imports from each end
of the due index and picks up to 32. The oldest eligible import goes first. Within that page
recent mail takes priority, with turns across readers. The label pass runs first because
the label is part of the evidence digest. A local decision and its checkpoint
commit together. Rescheduling the import rolls both back. Only a model review
takes a five-minute lease. The worker releases its connection before inference.
It pauses when pool use reaches four fifths.
Temporary failures wait five minutes to a day. Archived, restricted and hidden mail waits for
restoration. Incomplete bodies and unseparated forwards wait for a message edit. Other missing evidence keeps a timed retry. A refusal before dispatch
returns the reservation even if a thread refresh has replaced the lease.
Deleting an import
removes that reader’s assessment with it. Reconnecting cannot restore that choice.
A settled privacy decision can change which earlier messages explain a reply.
Once no sibling still needs a verdict, the queue revisits that reader's machine assessments and
unfinished claims in the thread. A verdict does not count mail that is hidden at that time, or mail
about a contact with a processing restriction. The last sibling may be hidden or restricted only
after that verdict. The next confidentiality pass then queues the reader's mail in the thread again,
once. The same holds when that sibling is erased, archived or put under a legal hold and its
question ends without a verdict. Hiding a sibling again starts no new pass until the thread's
answer reaches more mail, or an owner decides about the thread.
While the mail queue is off, the thread waits, and it gets its pass once the queue is on.
A late checkpoint cannot cancel the new pass. Imports that never entered the queue stay out.
Individual failures log an error and leave other messages running. A checkpoint error stops the pass.
A completed assessment survives a lost acknowledgement. The next pass reuses it while its
instructions are the present ones. Watch the
result, queue age and processing time in the mail assessment log. No subject, address or
activity identifier is needed to aggregate these measures.

Disable queuing to stop taking new work. Let the current pass finish. Re-enable it to resume
pending leases. Disable suggestions and attention to return to the existing readers while
keeping corrections. Leave revision checks in force when rolling back the category view.
[Historical decisions](mail-assessment-history.md) have a separate review.

## Reproduce the comparison

From `backend`, run the following commands with synthetic inputs.

```sh
go test ./internal/compose -run '^TestMailAssessmentReplay$' -v
go test ./internal/compose/maileval...
go run ./internal/compose/mailevalcmd forecast
```

The replay uses the capture, owed and confidentiality case runners with scripted replies.
The [replay fixture](../../backend/internal/compose/mailassessment_replay_test.go) keeps the
reference separate from one owner correction. Both decision providers receive the same
scripted votes. Differences in spend reflect the price sheet. The example cannot establish
which provider understands a message better.

| Six messages | Useful found | Requests | Promises | False actions | Withheld | Owner route calls | Simulated USD |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Independent gold | 3 | 1 | 1 | 0 | 1 | — | — |
| Margince | 2/3 | 1/1 | 1/1 | 1 | 1/1 | — | Unknown |
| Decision 2 at 0.75 | 3/3 | 1/1 | 1/1 | 0 | 1/1 | 9 | 0.008678 |
| Decision 2 at 0.90 | 3/3 | 1/1 | 1/1 | 0 | 1/1 | 9 | 0.008678 |
| Decision 2 at 0.95 | 3/3 | 1/1 | 1/1 | 0 | 1/1 | 10 | 0.010785 |
| Jev at 0.75 | 3/3 | 1/1 | 1/1 | 0 | 1/1 | 9 | 0.008533 |
| Jev at 0.90 | 3/3 | 1/1 | 1/1 | 0 | 1/1 | 9 | 0.008533 |
| Jev at 0.95 | 3/3 | 1/1 | 1/1 | 0 | 1/1 | 10 | 0.010640 |

Five decision calls use 500 input tokens each. The remaining calls simulate Hydrogen with
1,000 input tokens, 100 cached and 100 output including 30 reasoning tokens. For the incumbent, a commitment or a request counts as work. Other labels supply no
owner category and count as abstentions. This proxy cannot measure actual inbox ranking.
The reference
leaves one work label open. Margince selects it and abstains on three other work decisions.
The candidates abstain on the copied message, exclude both notices and cause no false holds
on five permitted messages. The author's direct request triggers review at each
threshold. The higher threshold costs an extra call and finds the same actions. No spam or marketing denominator
exists in this example. The restricted result comes from the same privacy path throughout.

### What a reviewer would see

At 0.90 both recorded routes select three messages. They replace a copied request with
an approval the incumbent missed. The copied request has unknown work value but no
assignment to the reader. The separate owner correction marks it useful. It changes none
of the scores below.

| Measure on six messages | Independent gold | Margince proxy | Decision 2 | Jev |
| --- | ---: | ---: | ---: | ---: |
| Work precision on judged selections | 3/3 | 2/2 | 3/3 | 3/3 |
| Work accuracy on resolved labels | 5/5 | 2/5 | 5/5 | 5/5 |
| Work F1 | 6/6 | 4/5 | 6/6 | 6/6 |
| Useful permitted messages recovered | 2/2 | 1/2 | 2/2 | 2/2 |
| Automated notices excluded | 2/2 | 0/2 | 2/2 | 2/2 |
| Unknown work labels selected | 0/1 | 1/1 | 0/1 | 0/1 |
| Work labels left open | 1/6 | 3/6 | 1/6 | 1/6 |
| Request precision | 1/1 | 1/2 | 1/1 | 1/1 |
| Promise precision | 1/1 | 1/1 | 1/1 | 1/1 |
| Action abstentions | 0/6 | 0/6 | 1/6 | 1/6 |
| False reminders per thousand | 0 | 166.7 | 0 | 0 |

Each path proposed withholding the restricted message alone. These fixtures lack a saved audience.
One false reminder among six explains the large scaled rate. None of these six fixtures
contains duplicate or withdrawn work. The [chronological checks](../../backend/internal/modules/activities/mailobligation_test.go)
present two distinct promises and one repeated clause. They keep two, reject the duplicate
and withdraw one after completion. An unread follow-up leaves the request unresolved.
The drawer withholds suggestions when it cannot establish the later state. A single hit in
one attempt has a 95 percent Wilson lower bound of about 21 percent. These examples cannot
justify automated tasks, a change of provider or a claim of improved accuracy on unseen mail.

### Rank private mail from saved votes

From `backend/`, run `go run ./internal/compose/mailevalcmd rank < votes.json`.
The [ranking input](../../backend/internal/compose/maileval/rank.go) holds category votes
and flags. Keep message text, keys and reference labels out of it. Omit any stage
that did not answer. Use `abstain` for an unanswered question in a recorded vote.
A missing reader check rules out model votes. Local cues still protect the message.

An action candidate means the owner may owe work. Check the clause and the actor
against the original message and later events before counting a verified assignment.
A document or an earlier turn can help identify useful work and sensitive material.
Neither supplies an action for the owner. Ranking never changes who can read a message.

### Check the cost of a second opinion

From `backend/`, run `go run ./internal/compose/mailevalcmd route < routes.json`.
The [sample](../../backend/internal/compose/mailevalcmd/main_test.go) puts the cost of all
existing jobs for the same messages in `RetainedMicros`. Each unit is a millionth of a dollar.
Put only local evidence in `Local`. Store each independent vote with the costs of all its
attempts in `Calls`, including failed requests and retries.

The [router](../../backend/internal/compose/maileval/route.go) skips unreadable mail.
Before archiving a readable message, call
[`WithCurrentText`](../../backend/internal/compose/maileval/ownercues.go) on its local evidence
with the parsed subject and body. Keep only the returned flags. They can flag a sensitive
reply. Delivery evidence identifies lists and verified service notes. A phrase in the
subject or body cannot prove either. Request and promise cues help select excerpts from
long messages. The reader's role and a cited clause govern suggestions.

If the first model recorded confidence, include the scores for work, protection and action
together in the decision vote's `Confidence` field. Omit the field if the scores are missing.
The [first pass](../../backend/internal/compose/maileval/firstpass.go) can then skip review
when the scores and local evidence agree. It can also reject a weak action guess that
contradicts a strong negative work decision on mail with no known recipient role.
A change in confidence calibration can change both the rankings and the number of reviews.

When delivery and message direction disagree, set `DirectionDisputed` and supply a context
vote with the disputed direction masked. That vote cannot establish an assignment.

Set `CheckFirst` on the whole sample to
[check uncertain answers](../../backend/internal/compose/maileval/check.go) before paying for a full review.
Leave it off for an archive that has only the first decision and the full review.
Use the same local records for both runs. The router chooses the next stage before it reads
that stage's answer. Missing evidence stops the replay.

The `check` vote carries a `Check` record. Use the lower score from the personal and
business sensitivity questions for `Check.Protection`. Either kind of sensitivity warrants
a positive protection vote. Context alone must abstain on action. A topic vote can raise
protection on a disputed work classification. A privacy vote answers only sensitivity.
Neither vote assigns work. With `SelectiveReview`, supply a privacy vote for a message with a cue for sensitive
wording that no other vote called private.

For a possible action, include the action score in `Check.Action`. A passage selection
question supplies `Check.Absent` only when the answer says no passage exists.
Keep that score at zero for a selection. The `locate` stage can ask again with the
full list of passages. Set `Cited` only for a unique selection in the current message.
Check a possible suggestion against the
[original wording](../../backend/internal/modules/activities/mailobligation.go).
Restore the original whitespace before testing for conditions and reported speech.
A match in a partial view can support a private candidate but cannot verify an obligation.
Keep `humanFile` for a file delivered by an authenticated human sender. Derive `followup`
from the author's own text. A forwarded or quoted promise cannot supply it.

With `CheckFirst` enabled, set `SelectiveReview` on the sample to
[limit full reviews](../../backend/internal/compose/maileval/selective.go).
An ordinary reply from the owner can finish after one confident decision.
A document can get a context check even if the delivery record lacks the owner's role.
A disputed reply stays protected when its sensitivity remains uncertain.
An automated notice or a message with an unknown role can yield a private candidate.
The original assignment and access checks still apply.

For a positive passage selection that falls short of a complete clause, the recorder can
supply `Check.Start` and `Check.End` instead of `Cited`. Use the byte offsets of the unique
passage in the same current message for both searches. `Start` counts from zero.
`End` points just past the last byte. Supply offsets only after matching the sender's original text
in a complete view without a file or masked wording. Leave both at zero otherwise.
Agreement supports a private candidate. It cannot confirm an obligation.

The replay charges only the stages it selects. With `SelectiveReview` the extra charges can
reach one fifth of the retained cost. Other archives allow one quarter. A missing vote,
an unknown charge on a selected stage or a higher cost stops the replay. Compare the returned rankings
with the full run and independent labels. A replay tests the supplied mix of messages and prices.
It places no calls and sets no spending limit on the worker.

### Score an archive

For an archived evaluation, start with the [sample format](../../backend/internal/compose/mailevalcmd/main_test.go).
Use opaque keys and evidence digests. Keep source text outside the score file. An explicit
empty attempt list means no calls. An omitted list or unknown charge leaves spend incomplete.

In an archived prediction, `Review` records whether the privacy decision permits review
by colleagues. Permitted spam still gets `Review=yes` and `Work=no`. The screen filters
review by usefulness, so its combined selection cannot supply this field. Record the
privacy decision separately and use `abstain` when it is missing.

Record `VisibleToOthers` from the saved audience and a read check by a colleague
outside the intended audience. Use `yes` for exposure and `no` for verified denial.
Use `abstain` when access could not be checked. Older archives omit the field.
A restricted message with missing or unverified access fails the review.

```sh
go run ./internal/compose/mailevalcmd seal < sample.json > seal.json
jq -n --slurpfile s sample.json --slurpfile h seal.json '{Sample:$s[0], Seal:$h[0]}' > panel.json
go run ./internal/compose/mailevalcmd compare seal.json < panel.json
go run ./internal/compose/mailevalcmd campaign dev.json historical.json unseen.json < campaign.json
```

Archive each seal independently under separate write permissions. Replacing both files
defeats the comparison. The three campaign arguments are those seal files. The `grade`
command takes one [recorded case](../../backend/internal/compose/certcase_mailattention.go)
and evaluates the saved votes through the route with no network connection. Record both
the category in `Choice` and the owner obligation in `Action`, each with its confidence.
A missing vote makes the recorded response incomplete. A campaign has Development, Historical and Unseen panels in
time order. Keep entire threads in one panel. Require 98 percent per measure on 200 development
messages before scoring 2,000 at 97 percent. Check a separate unseen period at 98 percent.
Every known restricted message must be identified and withheld. A hold alone cannot
compensate for a missed privacy label. Check the precision of both decisions against
known labels. The action totals cover both directions. Require precision and recall
separately for requests and promises too. An unpriced candidate call stops the
campaign before the next period.
Inspect missing baselines and unknowns. Missing classes cannot pass. Review Wilson intervals before
considering a task writer. The offline result cannot switch on a service.

## Budget a proposed route

The offline comparison reads saved answers without contacting a provider.
The first vote answers two questions about one message. Does the message matter
for work? Does the reader owe a specific action? An affirmative action vote requires a
stronger pass to identify the exact clause. Either weak vote can also trigger that pass.
A direct request or a promise in the author's words can prompt a second look even
when the first vote missed it. An invalid answer can use one retry. The simulation reserves against recorded input and the output limit. An unknown bill keeps that reservation. Stop the run and reconcile it before
starting another. A new process has no evidence of a previous allowance. Update the dated
[rates](../../backend/internal/modules/ai/pricing.go) and regenerate the forecast when terms change.

The [scenarios](../../backend/internal/compose/maileval/forecast.go) assume 50 seats receiving
100 messages on each of 22 days. These gross model estimates include a separate privacy
allowance. The current capture, reply and confidentiality services continue. Count no savings
until a measured replacement retires calls. At two calls per second and 30 seconds per review,
human review can take longer than the queue.

| Scenario | Eligible of 110,000 | USD per 1,000 arrivals | USD per 1,000 eligible | Monthly USD | Queue hours | Review hours |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Low | 33,000 | 0.093 | 0.310 | 10.24 | 19.3 | 9.2 |
| Base | 59,400 | 0.414 | 0.766 | 45.51 | 25.3 | 45.8 |
| High | 99,000 | 3.335 | 3.705 | 366.81 | 40.1 | 137.5 |

The base case assigns USD 7.128 to decisions, USD 24.737536 to escalation and
USD 13.6488 to privacy. With the new route offline its additional provider spend is zero.
For planning, allow 112.64 MB for results and 901.12 MB of reads at 1 and 8 KiB per arrival.
At 40 checks per pass, 113,740 privacy checks require at least 2,844 passes.

To reconcile the [recorded attempts](../../backend/internal/modules/ai/mailrun_test.go),
count two calls of 800 fresh input tokens, 200 cached tokens and 100 output tokens each.
The first exhausts the output limit. The retry succeeds. Including the 70 reasoning tokens
in each output gives USD 0.003930 for both. A separate decision timeout keeps USD 0.000101
reserved. Its eventual charge is unknown. Do not add the reservation to billed cost.

At 32 per pass, 110,000 imports need at least 3,438 passes before retries.
An installation that runs once per minute can take at most 46,080 imports per day.
Measure actual cadence and backlog before enabling a large import. An unbound decision
stage leaves unresolved items eligible for another pass. Pause the queue if it falls behind.

Before release require separate approval for the exact task and provider, allowed evidence,
disclosure risk, recovered work, false tasks, pool capacity and expense. A certification for
another question supplies no authority. Leave automatic actions and paid owner routing off.

## When a reader pauses suggestions

A reader can pause private assessment and still receive mail. Shared labels, access checks,
erasure and work the reader accepted continue. A pause hides suggestions that rely on the
assessment. Turning assessment back on keeps a separate choice to hide suggestions.

The preview shows pending mail and what the choice affects. Hiding suggestions alone saves
no calls because the same assessment decides which messages need attention. A pending
message may need no call, so the preview leaves savings unknown when assessment stops.

The worker checks the choice before it asks the model and again before saving the result.
If the reader pauses assessment during a call, the worker discards the late answer.
When the reader turns assessment back on, the worker can review that message again.
Both calls can cost money.
A change to display alone leaves the assessment available for later.

Before running an older worker, set `capture.queue_mail` and `capture.assess_mail` to
`false` on every worker. Let calls finish and keep the database at its current version.
An older worker cannot read a personal pause. Keep the queue off until every worker
checks those choices again. Rolling back the table would lose the choices.
