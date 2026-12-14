<!-- prose:plain -->
<!-- describes: backend/internal/modules/capture/backfill.go backend/internal/modules/capture/backfillpager.go backend/internal/modules/capture/backfillcheckpoint.go backend/internal/modules/capture/backfillyields.go backend/internal/modules/capture/gmail/backfill.go backend/internal/modules/capture/graph/backfill.go backend/internal/compose/costestimate backend/internal/compose/backfilltransport.go frontend/src/features/capture/backfill.tsx backend/internal/modules/capture/mailcoverage.go backend/internal/modules/capture/syncstate.go backend/internal/modules/capture/syncsnapshot.go backend/internal/modules/capture/registry.go backend/internal/modules/capture/registry_connections.go backend/internal/compose/mailcapturecoverageseam.go backend/internal/compose/mailcoverage/coverage.go backend/internal/modules/capture/backfillaccount.go backend/internal/modules/capture/backfillresume.go backend/internal/modules/capture/internalmailhistorystart.go backend/internal/modules/capture/registry_grant.go backend/internal/modules/capture/backfillrecovery.go backend/internal/modules/capture/syncanchor.go backend/internal/compose/capturesettings.go backend/internal/shared/ports/connector/backfilltuning.go backend/internal/modules/capture/backfillfile.go backend/internal/modules/capture/pstimport/pstimport.go backend/internal/compose/historyfile/handler.go backend/internal/compose/historyfile/pager.go -->
# Mail history import: the capped scan back in time and its cost

Connecting a mailbox starts *standing sync*: from then on, new mail comes in. A new connection is also
offered one **capped scan back in time**, the history import, so the CRM does not start with an empty
history. The import spends model budget on old mail the CRM has not seen yet. So it is built around an
estimate the user accepts *before* anything runs.

The sections below follow one import from start to end. They cover what the user sees and where that
estimate comes from. Then they cover what the run does per page, and what keeps happening after the
progress bar fills.
For how a connector works (the split between normalize and the Sink, credentials, the OAuth sign-in), see
[capture-connectors.md](capture-connectors.md). For how the estimate works out a price, see
[ai-runtime.md](ai-runtime.md#cost--the-meter-collects-tokens-a-rate-table-prices-them). To
connect a mailbox and try this, see [how-to/connect-a-mailbox.md](../how-to/connect-a-mailbox.md).

## The screen the whole design serves

After a mailbox connects, the user chooses a window and sees this:

```text
  Import your mail history
  Choose how far back to import. You'll see the scope and estimated cost
  before anything runs — and you can skip this entirely.

    Import window: [ 6 months ▾ ]
    Import emails since 14 March 2026.

    ┌──────────────────────────────────────────────────────────┐
    │ Messages in this window: ~3,436                          │
    │ Estimated AI cost: ~0.84 USD                             │
    │ An estimate, not a bill — actual usage is metered and    │
    │ visible as it happens.                                   │
    │                          [ Start the import ]            │
    └──────────────────────────────────────────────────────────┘

  Skip the history import
```

Setup and Settings share one drop-down list. It offers 3 months, 6 months, 1 year, 2 years, 3 years,
5 years, 7 years and 10 years. 6 months is the default. The preview names the real start date. The
choice *none* is made by not starting: it goes to zero at once, with no provider call at all.

The start date names the day of the preview edge; Microsoft also filters by the time within that day.
Windows are measured back from today in calendar months. Starting later works out that moving window
again. Going back more keeps the emails that already exist. Messages the old and new windows share
are scanned again, and the duplicates are dropped.

When the preview reached its cap, both screens say the count is a floor. They explain that the estimate
covers only the counted messages: the full import may hold more and cost more.

Internal mail needs a separate authorization. The admin adds the source and
allows a history start date. The mailbox owner then previews that scope and
chooses to include it in a new run. The run keeps its authorization in
`capture_backfill.internal_mail_authorization`; ordinary runs never use it.
`capture/internalmailhistorystart.go` checks the preview again inside the
existing start transaction. The same worker and paging limits run both kinds.

Every section below answers a question from that screen.

## "~3,436 messages": counting the scope without reading the mail

The count is a real provider call, and on Gmail it reads **ids only**. The preview pages through
`messages.list?q=after:<date>` and counts what comes back. That is a list of `{id, threadId}` values, with
no headers, `snippet` or body. The call that fetches a message is used by the import loop, never by the
preview.

A shared mailbox has its own preview, `POST /shared-mailboxes/{id}/history-import/preview`. It counts the
window the same way and prices it the same way, so the import dialog shows the same count and AI cost.

A shared Gmail mailbox lists by date only, with no label filter, so it reads mail under every label that a
default Gmail listing returns. A shared IMAP mailbox reads one folder, `INBOX`, and has no setting to read another.

Two decisions shape the count:

- **The provider's own count is refused.** Gmail returns a `resultSizeEstimate`, and it can be wrong many
  times over: a window of 1,300 messages can read as ~200. The count also goes into the spend estimate,
  so a wrong count means the user consents to the wrong spend. An id count costs a small number of calls and
  is correct.
- **It is capped.** 500 ids per page, 40 pages, so up to 20,000 messages are counted one by one. A
  larger mailbox reports the counted floor instead of turning a preview into a long scan. The user
  consents to a cap on the scope; the cap is not a promise of the last count.

Microsoft mail takes neither path. Graph answers a correct `@odata.count` for the date filter, so the
preview uses it directly. There is no cap, and the count is never a floor.

## "~0.84 USD": pricing work that has not happened

An imported message lands in the timeline and also starts AI work. There are three passes, each with its
own unit:

| pass | one unit is | what it produces |
|---|---|---|
| classify | a message | the label for how much it needs a human: `commitment` / `meeting` / `other` |
| enrich | a newly created contact | contact fields read from the mail signature |
| embed | a record | the vector that lets search find it |

So the estimate is `Σ per-pass (expected units × per-unit cost)`, and both parts are measured:

```text
  expected units ◀── this connection's last completed import
                     (how many messages one scan captured,
                      how many contacts it created)

  per-unit cost  ◀── this workspace's last 7 days of real model calls,
                     each repriced at the model that will actually run it now
```

Each part falls back on its own. With no completed import, the units come from a built-in ratio. With
no call history, the cost comes from a **work-shape floor**, derived from the size of the real prompt
text. Either fallback marks the whole estimate `heuristic` instead of `observed`. The API returns
this label, so a reader can tell a measured number from one made up from defaults.

Rules for missing or zero prices:

- If nothing can be priced at all, the cost field is **dropped**. It never shows as `0`, because
  the user would consent to a spend number that was made up.
- A local model's `$0` is a real price, and it *does* show.
- If the estimate read fails, the preview falls back to a plain message count. It never blocks the user.

Nothing in the import path refuses to run because the estimate is large or missing.

## Starting: one page at a time, and it can go on later

The run is a row with a state machine, paged by the worker:

```text
   queued ──▶ running ──▶ done
                 │
                 ├──▶ cancelled   (the user or their agent stopped it, or the connection changed under it)
                 └──▶ error       (a non-transient fault, or too many consecutive transient ones)
```

The worker calls one step at a time. Each step pulls a bounded provider page and pushes
messages through the same Sink that standing sync uses. Gmail first saves the exact listed ids,
then saves the ids still to read and message counts together after small groups finish. Header checks
can finish later ids before an earlier message needs its full message, so a count alone would
skip mail on retry. The saved list also works after a change to the provider's next listing.

The page's final commit adds only counts not already saved and hands off the next provider token.
A failure repeats at most work since the last save. Other providers keep their page-end save.
The [worker](../reference/worker-diagnostics.md#gmail-quotas-and-saved-page-work)
state the shared Gmail quota and worker change rules.

Two cases make that commit fail by design. Both mean *this page no longer belongs to the run
being written*:

- the run reached an end state at the same time (a cancel), or
- the connection was closed and opened again while the page was out at the provider.

Before a page starts, it checks that the mailbox still belongs to the run's account.
It does this before reading credentials or calling the provider. A different account cancels queued and running work in the grant transaction
and keeps its saved counts. A new credential for the same account keeps its saved place.
If the account changes during the page, its later writes stop; messages already stored stay.

Account changes and new runs share the connection lock. Their stored times follow that lock's
order, so a transaction that started earlier cannot put a run in the wrong account's history.

**Each failure is handled by its kind.** A rate limit, an internal fault or a provider that cannot be reached is waited out.
The wait is twice as long each time. The wait keeps to the provider's own `Retry-After` when that asks for
longer, since coming back early only gets refused again. Anything else ends the run at once.

The ladder is capped at 10 failures **in a row** without saved progress. Saving more mail or completing
a page sets it back to zero, so faults already passed do not end the import.

A run whose member may no longer capture ends with the class `forbidden`, before the page reads a
credential. The start is refused the same way (`403 role_cannot_capture`). An admin can give the
member a role that captures again. The next sync that works then puts the run back in the queue,
as it does for a run a revoked credential ended.

## Slow an import down

Four settings pace every history import on the installation. Each one is 0 by default, and 0 keeps
the connector's built-in value. The values and ranges are in
[configuration.md](../reference/configuration.md).

- `capture.history_page_size`: how many messages one page lists.
- `capture.history_fetch_workers`: how many messages one page fetches at once.
- `capture.history_lookahead`: how many messages a page may fetch before the earlier ones are
  saved.
- `capture.history_page_delay`: how long an import waits after it saves a page, before it starts
  the next.

When an import puts load on the database or the worker, raise `capture.history_page_delay` first.
It spaces out the pages and leaves each page as it is. Fewer fetch workers lower the load on the
provider and on the network of the worker, and make each page take longer. A smaller page makes each
step of the import shorter.

These four only slow an import. `capture.history_hold` stops it: queued imports wait, and no new page
starts until the hold is off again.

## What the run learns about itself

While it pages, the run measures its own yield, and that makes the *next* preview correct.

The counterparty resolver reports what each call did. `contacts_created` counts contacts **created**. A
sender matched to an existing contact is not counted, and it starts no enrich call either.
`companies_created` counts something different: **domains this run queued for a company verdict**,
because capture creates no companies at all. A run with 12 new domains did that work whether or not the
site reads have answered yet. Reporting zero would make that work look like none.

Each new row commits with its run's count through the existing ledger. An entry names the run,
kind and subject. Replaying it changes no count; a failed transaction keeps neither the new row
nor its count. A cancel or a changed connection does not discard counts already committed.
The page's checkpoint never adds those counts a second time.

A sender queued for a verdict keeps its run id, so a contact made later can count for that run.
Completion checks the ledger once and keeps any higher old count. The ledger and its writes are
in the [capture entity model](../reference/entity-model/capture.md).

So a run that reports
zero contacts created is read as **"ratio not known"** instead of "zero contacts". A window whose senders
were all known, blocked or deferred reads zero, while a longer window would create many. Showing `$0`
for enrich off that zero would make the spend look too small. So the estimate uses the floor instead and
says `heuristic`.

## After the bar fills

AI spend goes on after the import ends. The three passes the estimate priced are sweeps on a schedule
over whatever work is waiting, outside the paging loop:

- **classify** runs every hour,
- **enrich** runs daily,
- **embed** runs have their own lane.

So a newly imported mailbox has its timeline at once, and its labels, contact fields and search
vectors fill in behind it. That has two results. The estimate covers work that lands after the progress
bar completes. And the live meter, not the preview, says what the import cost.

One thing does run on the completing edge: the same-day digest. So a newly imported mailbox shows on the
morning screen instead of waiting for the daily pass. It runs only on the single step that moves a live
run to `done`. So two steps that both try to complete the run can never produce a wrong digest.

While it runs, the status surface reports `messages_scanned`, `captured`, `skipped`, `contacts_created`
and `companies_created`. Next to them it reports the estimate the run started with, as the progress
total.

## A stored file instead of a provider

A mailbox whose history exists only as an Outlook data file (`.pst`) goes through the same engine. Two operations feed it. `uploadConnectorHistoryFile` reads the file and previews its folders. `startConnectorHistoryFile` opens the run. Status and cancel are the history run's own.

A shared mailbox has the same pair, `uploadSharedMailboxHistoryFile` and `startSharedMailboxHistoryFile`, next to `startSharedMailboxHistoryImport`. They are for an admin in a signed-in session, and the stored file is the admin's. A file run on a shared mailbox has no owner, so it refuses an upload by any member or admin until it ends.

- **Upload.** The file is read before it is kept, so a refused file stores nothing. It is refused if it is of another kind, locked, broken, in the old format, over 2 GiB or holds too many items. The file and a small index of its folders go under one prefix for each member.
- **One file per member.** An upload clears the last file of that member. Each upload also declares its keys in the stored-object ledger. A file that no live run reads is removed after one day, and a run that finishes declares its file again so that day starts then. It is refused while a run is live on the mailbox. It is also refused while a file run is live on any mailbox of that member, because they share the one file.
- **The run** is a `capture_backfill` row with a `source` (file key and chosen folders) in place of a window. With no window, it never moves the widest window the owner chose. It never settles the unread time of the connection. The live-run index still allows one run for each connection. It reaches back no further than the widest window this installation offers. A message with no received time is left out when that limit applies, because it cannot be shown to be inside it.
- **Paging.** The page token is the place in the plan and how many messages of that folder are read, written `folder.message`. The plan is the chosen folders, ordered by path and then id. A reader that can go to a message does so. One that cannot reads past the earlier messages of the folder.
- **Capture.** Each message goes through `mailmap` and the same Sink as every provider import. The check for a message seen twice, the rules for left-out mail, the internal-only gate and audit apply as before. The Sent Items folder, found by its English name, marks the owner as the sender. A folder rule written for an Outlook folder id cannot match a folder of a file, because the file has no such id. The folder path is used in its place.
- **Where the bytes live.** The worker copies the stored file to a local directory once, and reads it from there. One copy serves every page. It is removed when no page uses it and it failed, went stale or the worker holds more than two files. So a finished import can leave its copy until another file pushes it out. A worker that stops half way leaves its copy, and the next worker start removes copies older than a day.

## Known limits

- **The contacts and company yields count short** on deferred senders, as above. This is by design, and
  the zero case is handled by name.
- **The scope count is capped** at 20,000 messages; beyond that the preview reports a floor.
- **The estimate expects new mail** to be like past mail. Longer mail costs more. The line under the
  estimate says it is an estimate and that use is metered.
- **The web UI does not use the label.** It does not read `observed`/`heuristic`. It shows the cost each time the API
  returns one, `$0` included. But the signal of how good the estimate is never reaches the user, even
  when the API returns it.

## Where the code lives

| part | where |
|---|---|
| run control (start, status, cancel), scope count | `internal/modules/capture/backfill.go` |
| the paging loop, commit, failure ladder | `internal/modules/capture/backfillpager.go` |
| yield measure | `internal/modules/capture/backfillyields.go` |
| the count and page fetch at the provider end | `internal/modules/capture/gmail/backfill.go`, `.../graph/backfill.go` |
| the cost estimate code | `internal/compose/costestimate/` |
| HTTP surface | `internal/compose/backfilltransport.go` |
| a stored data file as the source | `internal/modules/capture/backfillfile.go`, `.../pstimport/`, `internal/compose/historyfile/` |
| the consent screen | `frontend/src/features/capture/backfill.tsx` |

## Where to go next

- [capture-connectors.md](capture-connectors.md): how a connector works, and the one Sink every
  captured record goes through.
- [ai-runtime.md](ai-runtime.md#cost--the-meter-collects-tokens-a-rate-table-prices-them): the model
  routing, the token meter, and the rate table the estimate prices against.
- [privacy-and-consent.md](privacy-and-consent.md): what happens to imported personal data later.
- [how-to/connect-a-mailbox.md](../how-to/connect-a-mailbox.md): connect a mailbox and run one.

## What the history can prove

A date on a contact or deal describes recorded mail. It cannot prove that nobody replied outside
these records. The [capture read](../../backend/internal/modules/capture/mailcoverage.go) reports
what the calling human can check about their own mailboxes, for the time window the card asks about.
It passes no mailbox address or colleague account to the card.

A sync that works is not proof of a complete Inbox and Sent history. Neither is a cursor or a
finished history import. The import has a cap. Some messages can fail, and a provider can start
again from a later point. The read cannot call that full history.

A Gmail sync whose history cursor expired lists only the 50 newest messages and stores a new cursor.
It records the span from the last good sync to the earliest message it read as the connection's
unread span (`unread_from`, `unread_to`). The owner's connection row serves it as
`unread_period`, beside `last_success_at` and the import's `done`, so neither reads as a complete
mailbox. Connecting the same account again keeps the cursor and replays nothing.

After the sync that records the span commits, it queues a recovery: a history import over the span
alone (`queueGapRecoveryTx`). It queues none while another import is queued or running. The span then
stays marked without a recovery, and a later sync asks again.

A recovery has no window (`window_months` is null). It reads from `recovers_from`
to `recovers_to` through the connector's `GapBackfiller`, so it reads neither the mail after the
gap nor any before it. The owner's status, widest window and the failed run a new start picks up leave
it out (`chosenWindowRun`). The connection row reports it as `unread_period.recovering`.

A span gets one recovery. When that one stops or fails a message, the span waits for the owner's
own import, whose window reaches back over it. A span that grows at its end is a new span. An import the owner starts stops a live recovery.
A recovery reaches no further back than the installation's import cap, and the older part stays
unread. Gmail and Graph both implement `GapBackfiller`.

Either run reads through the same Sink as a sync. A message already captured lands on its provider key and writes no
second activity, link, import row or audit row. Sender blocks, thread holds and audiences apply as
on a first capture. A finished run that failed no message and reaches over the span clears it
(`settleUnreadPeriodTx`). `TestASyncThatLostItsCursorRecoversTheMailItLeftOut` holds the recovery
and `TestAHistoryImportRecoversASentFollowUpTheLostCursorLeftOut` the owner's import, both through
the real Gmail connector.

A calendar connection supplies no mail history. A reader who cannot read connections gets no claim of complete history.

The connection keeps the last try and last success apart. A failed try moves `last_synced_at`,
while `last_success_at` stays at the last good sync. Health and the connection screen use the good
sync when they say when mail last came through. A new account does not keep the old account's
sync times. A pull that returns after a disconnect or a new grant cannot mark that new grant failed.

Each good sync adds to `sync_revision`, even when no new mail moves its cursor.
An older pull cannot replace a newer good result. A good pull can clear a failed try from the same starting point.
The cursor, number and health commit together.

Deal and contact cards share this read and the notice it draws. Their words name missing *recorded*
mail. Tasks a human kept and requests on record stay in place even when capture has gaps.
