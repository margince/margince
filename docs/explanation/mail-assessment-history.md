<!-- describes: backend/internal/compose/homerepairdeal.go backend/internal/compose/homerepairdealapply.go backend/internal/compose/aiconfiguration.go backend/internal/compose/maileval backend/internal/compose/mailevalcmd backend/internal/compose/homerepairplan.go backend/internal/compose/homerepairverdict.go backend/internal/compose/homerepairestimate.go backend/internal/compose/homerepairreply.go backend/internal/modules/activities/owedreview.go backend/internal/modules/activities/replyreview.go backend/internal/compose/homerepairlabel.go backend/internal/modules/activities/labelreview.go backend/internal/modules/ai/pricing.go scripts/mail-assessment-inventory.sql -->
# Should a new mail classifier change old decisions?

Leave existing decisions alone. A reviewed proposal for a narrow class of machine mistakes could
earn approval after independent evaluation. A full rewrite cannot establish who last decided each
field. A cheap prediction is still expensive if somebody has to check it or undo a disclosure.

| Option | Decision | Reason |
| --- | --- | --- |
| Leave history alone | Go | No additional disclosure or review. Old mistakes remain. |
| Predict on access | Defer | A view could send private evidence to a provider. A frequent reader would shape which errors get fixed. |
| Target a known failure | Investigate proposals only | Start with fully traceable attention mistakes. A suppressed file notification with a human request is a useful test. |
| Reassess all retained mail | Stop | Old imports can lack identity and edit history. One reader cannot authorize another seat's evidence. |

## What an inventory can establish

Run [the inventory](../../scripts/mail-assessment-inventory.sql) with a read-only account on a
disposable demo database using `psql -X -f scripts/mail-assessment-inventory.sql`. It uses a single
snapshot and rolls back. Stop if the query times out. The result contains counts only.
The source buckets partition current email rows. The total recomputes distinct threads across
sources. A repeated source key flags every matching row. Two imports of one activity count as one
activity and two imports. A mailbox mirror can have different holds on each import.

The revision count covers current snapshots. Purged rows and overwritten revisions cannot be
reconstructed. Archived, restricted, incomplete and unavailable rows overlap. Exclude them before
reading content. An import without a connection and a row without imports both need investigation.
An address declaration or withdrawal anywhere on a seat flags that seat for conservative review.
A matching sender override, counterparty hold or owner thread decision also requires review. Check
every recipient and domain before reducing that set. Counts cannot establish permission to apply.

| Field | Required evidence |
| --- | --- |
| Attention and body | A label and timestamp alone cannot prove machine authorship. Require an unbroken machine decision record, source revision and unchanged authored body, participants, prior context and attachments. An unexplained edit stops the item. |
| Reply | Inspect every human history entry, including a clear to null. A settlement time records a lifecycle fact. It cannot identify a human correction. |
| Audience | Preserve manual audience, sender protections and every seat's owner decisions. A work correction can never change visibility or restore a prior grant. |
| Link and task | Protect human relevance, assignments, reader dismissals, renewals, approvals, settlements, edited and completed work. Preserve these even when a new answer agrees. |
| Owed verdict | A ruleset and timestamp identify a candidate. Require pristine state, a readable complete snapshot and the current writer's permission checks. |
| Audit | Treat delegation, inconsistent attribution, missing field history and gaps in retention as protected. A human action can leave the value unchanged. |

## Why reuse the reviewed repair

[The verdict preview](../../backend/internal/compose/homerepairverdict.go) reads a bounded page,
ends its read transaction, predicts into a sink and seals a review in another transaction.
It can cost money and persist a token. Running it as an inventory would change the system.
[The plan](../../backend/internal/compose/homerepairplan.go) binds a review to its scope and digest.
[The writer](../../backend/internal/modules/activities/owedreview.go) reauthorizes, locks the source
and prior row in order, checks again and compares the snapshot before recording the run.

Reuse the review seal, expiry, operator authority, conflict handling and attribution. Extend proof
per field. An owed verdict cannot prove who owns a private attention choice, whether every imported
copy permits release or whether a promise remains open. A separate executor would duplicate the
locking, audit, replay and recovery work without adding that proof. Estimate engineering effort
only after sampling how many decisions have complete provenance. If none do, stop at inventory.

A future proposal would use a stable run ID, policy version and a fixed upper bound. Page by
activity ID and seat, checkpoint every inspected key including exclusions, store only opaque
revisions, reason codes and before and proposed values in a restricted diff. Keep external calls
outside the [data task transaction](../how-to/add-a-data-task.md). Deduplicate by run, source,
seat, field and revision. Pause on pressure, stale prices, unknown billing or loss of authority.
A kill switch stops new claims and invalidates outstanding approvals.

A separate approval would be needed for any writes. Under ordered locks, rebuild the complete
dependency set and reject a changed digest or intervening decision. Only the owning writer can
commit changes, a restricted before-image, audit and outbox together. Never promote a sender,
merge a contact, touch a task, widen access, notify anyone or replay a workflow. Reject any writer
with downstream effects that cannot be isolated. Rollback requires a fresh grant and an exact
machine after-image including provenance. Keep a subsequent human edit even if identical.
No job or migration is registered for this investigation.

## Re-run the owed verdict on chosen mail

An admin who holds a known, narrow failure can review the owed verdict of specific mail. The
verdict preview (`POST /v1/admin/home-repair/preview` with `source` set to `verdict`) takes an
optional `activity_ids` list, an `occurred_from` bound and an `occurred_to` bound. It reads only
stored content and never asks a provider for the mail again. A window larger than one page of 25
is read in order with `after`, so a range can run as one block or in several smaller calls.
Each preview predicts within its own budget, so a repeat of one range may differ; a message the
current ruleset agrees with is left as it is. An empty `activity_ids` list is refused.

Nothing runs until the admin activates the page the preview returned. The same repair as above
holds the rest: a human edit, a thread another reader holds and any untraceable state stay
protected and show a reason. Preview reads and model calls need `data_task:read`; activation
needs `data_task:update`, the access the existing repair already requires. A rewrite is audited
with the run, the old verdict and the new one.

A `reader_id` narrows the preview to mail that colleague's own mailbox imported, alone or with
the other bounds. Mail held by several mailboxes matches each of them.

Setting `estimate_only` to true on the verdict preview asks no model and issues no preview
token. It answers with an `estimate`: the most mail the scope would read, and the price of the
model calls. The price comes from the last seven days of served calls, or from the work shape
when there are none, as the history import prices its window. It is advice, never a gate. It is
absent when no rate applies, and the count then stands alone. Mail a colleague edited, or whose
context is withheld, is counted and then protected, so the figure is an upper bound.

## Re-run the reply verdict on chosen mail

The same preview takes `source` set to `reply` for the reply verdict the capture classifier
judged on inbound mail. It re-asks that classifier about the stored text only, and a confident
answer that differs from the stored one is offered as a rewrite. It must narrow the mail with
`activity_ids`, `occurred_from`, `occurred_to` or `reader_id`, so it is never a walk over every judged
message. One lower bound alone is allowed and can select a long range; page it with `after`, 25
messages at a time.

`estimate_only` works here as for the owed verdict, and still needs one of the bounds or a
`reader_id`. It counts the mail this review pages over and prices the capture classifier's calls.

A verdict is rewritten only while its history and audit show a machine as the last author. Any
human correction or an earlier reviewed rewrite, and a mail with an incomplete body, stays
protected and shows a reason. Archived mail and mail the reader may not read, the model may not
read or a restriction covers is left out before the preview and does not appear on the page. A rewrite adds a history row and an audit entry naming the run, and a
rewritten verdict is itself protected from a second rewrite. Access and activation are as for the
owed verdict.

## Re-run the attention label on chosen mail

`source` set to `label` re-asks the capture classifier for the attention label of chosen mail,
with the same narrowing, paging, review token and access as the reply verdict. The result is
shown as `before_label` and `after_label`.

The label keeps no author record, and nobody can edit it. So every stored label stays protected
unless the record proves a machine wrote it and nothing has touched it since. Two things prove
it: a label written together with a reply verdict in one step, shown by a machine history row
and a machine audit entry at the label's own time, and a label an earlier reviewed rewrite
wrote. Any other label, such as one on an outbound mail or on an inbound mail without a reply
verdict, shows a reason and is not rewritten. A cut-off date is not used, because age proves
nothing about who wrote a label.

A rewrite records an audit entry that holds the old label, the new one and the run. That entry
is what lets the next review prove the label it wrote. The classifier's own label write stays
unaudited, so ordinary labelling is unchanged. A rewrite also emits the activity update event
its audit entry pairs with.

## Re-run the deal verdict on chosen mail

The same preview takes `source` set to `deal`. It reads each open deal that the reader owns and
that the reader's own imported chosen mail is filed on. A deal is read once, however many chosen
mails sit on it. A colleague's copy of a mail never selects a deal, and the scope needs
`activity_ids`, `occurred_from` or `occurred_to`, 25 deals to a page.

The preview asks the deal verdict about each deal and does not change any deal. A non-empty preview stores a hashed review token, the reviewed plan and an audit entry, and expires after 15 minutes. Activation writes a close
date or a win probability only while the stored value is untouched machine output. A value a
colleague wrote, or one no audit entry explains, stays protected and shows a reason. An empty close date with no audit entry is not protected and can be filled. The write
runs as the owner's agent with the owner's switches and an Undo, as the nightly reading does.
An amount or a stage change is never written by the run. Activation puts each one to the owner
as an approval card of kind `deal_change_proposal`, staged by their agent, and only while the
owner's switch for that correction is on. The owner's accept writes it through the deal update or
the stage move, and a deal edited since the card refuses it. A change the owner declined once is
not asked again.

The page names the AI configuration it judged under. The configuration is part of the review, so
a page made before the instructions changed is refused at activation. A layer that adds
instructions per user joins through `WithAIConfigurationReader`, and until one does the core
prompt and rules are the configuration. Access and activation are as for the owed verdict.

## Synthetic checks and stop conditions

From `backend`, run `go test ./internal/compose/maileval... ./internal/compose -run 'TestRepairDryRun|TestMailAssessmentReplay|TestForecast'`.
The [dry run](../../backend/internal/compose/maileval/repair_test.go) treats each distinct item as a
separate synthetic thread. One repeat delivery drops out. Of twelve items, seven are protected,
one fails and one has an unknown reference. Among the three judged proposals the independent
reference calls one useful and two suppressible. Margince has one correct decision, one miss and
one undecided. The proposal gets one right, reverses a correct decision and turns the undecided
case into a false selection. One verified fix costs the illustrative $0.012 batch spend. The
conservative net is minus 83.3 per thousand inspected. Stop. Those constructed cases
test accounting and cannot estimate prevalence.

The six-message [composition replay](../../backend/internal/compose/mailassessment_replay_test.go)
uses fixed provider answers. The independent reference has three useful messages, one unresolved
work label, two obligations and one restricted message. Margince retrieves two of three useful
items. The candidate recovers the short approval too. Both withhold the restricted message.
At a 0.90 threshold the candidate recovers both obligations with no false proposal. Margince
recovers both and proposes one extra action. One owner correction stays separate. See the
[threshold comparison](mail-assessment.md#reproduce-the-comparison) for the missed request
at a lower threshold and the limits of this evidence.

## One-time model budget

From `backend`, run `go run ./internal/compose/mailevalcmd forecast`. The [scenarios](../../backend/internal/compose/maileval/forecast.go)
use [seed prices](../../backend/internal/modules/ai/pricing.go) and the runtime pricer. The inputs
are illustrative. The table shows USD for low, base and high demand in that order. On access
assumes 5% distinct reads during the estimate period, targeted review inspects 20% and full
review inspects 100%. Leaving history alone costs zero extra in every case.

| Retained messages | On access | Targeted | Full |
| ---: | ---: | ---: | ---: |
| 30,000 | 0.14 / 0.62 / 5.00 | 0.56 / 2.48 / 20.00 | 2.79 / 12.41 / 100.04 |
| 100,000 | 0.46 / 2.07 / 16.67 | 1.86 / 8.27 / 66.69 | 9.31 / 41.38 / 333.47 |
| 1,000,000 | 4.65 / 20.69 / 166.73 | 18.62 / 82.75 / 666.93 | 93.11 / 413.77 / 3,334.65 |

The base monthly example has 50 seats receiving 100 messages on 22 working days. Of 110,000
arrivals, 44,000 exit attention rules and 6,600 reuse exact results. The remaining 59,400
decision calls cost $7.13. Another 8,910 stronger calls and 178 retries cost $24.74. Allow
$13.65 for 113,740 separate seat privacy checks including machine notices. Total $45.51 rounded
after summation, about $0.414 per thousand arrivals or $0.766 per thousand eligible. Low and high
totals are $10.24 and $366.81. This is gross incremental spend if every call is new. Keep existing
capture, sentiment and privacy spend in the operating budget. Subtract only displaced calls
verified from metering. An unknown bill leaves total spend unknown and reserves the ceiling.

Each scenario reports duration at two attempts per second, review at 30 seconds per flagged
item, 8 KiB read and 1 KiB stored per inspected item. A full base million reads 8.192 GB,
stores 1.024 GB and needs about 417 review hours. Allow a second copy of the changed subset for
rollback and a read and write per reversal. Add local storage, I/O and labor rates separately.
These estimates exclude indexing, outages, contention, review delays and retention overhead.

Before approval, an operator must verify independent unseen quality, zero new disclosures and
zero overwritten decisions, coverage across seats and languages, net corrections after regressions,
the cost ceiling, queue capacity, reviewer availability, retention, cancellation and a rollback
drill. Any missing proof keeps that item protected. No historical execution is approved here.
