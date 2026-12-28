<!-- prose:plain -->
<!-- describes: backend/internal/compose/sellerday backend/internal/compose/homeoutcome backend/internal/platform/auth/activityaccess.go backend/internal/platform/database/snapshotreads backend/internal/modules/activities/admittedrows.go backend/internal/modules/activities/taskwindowsread.go backend/internal/modules/activities/dealactivitylists.go backend/internal/compose/calloutcome backend/internal/compose/suggestionlanes backend/internal/compose/magic/completed.go backend/internal/compose/completedchanges/reader.go backend/internal/platform/database/readadmission.go backend/internal/platform/database/db.go backend/internal/compose/dealstatus backend/internal/platform/database/storekit/leadengagement.go backend/internal/compose/leadworktasks.go backend/internal/compose/attention backend/internal/compose/dayrule backend/internal/compose/attentionseam.go backend/internal/compose/attentionsnapshotseam.go backend/internal/compose/worklistmetrics.go backend/internal/platform/database/statementmeter.go backend/internal/platform/database/planreuse.go backend/internal/modules/activities/waitingsql.go backend/internal/modules/activities/replysettled.go backend/internal/modules/activities/followupsetting.go backend/internal/platform/settings/memo.go backend/internal/platform/database/txmemo.go backend/internal/platform/database/savepoint.go backend/internal/platform/database/degradableread.go backend/internal/compose/integration/worklistcost_integration_test.go backend/internal/platform/testdb/roundtrips.go backend/internal/modules/consent/noticecase.go backend/internal/compose/commitmentdispatch.go backend/internal/compose/commitmentsettle.go backend/internal/compose/weekly backend/internal/compose/weeklyjobs.go backend/internal/modules/deals/closedate.go backend/internal/modules/deals/changeacceptance.go frontend/src/features/brief/brief.queue.tsx backend/internal/compose/slipping.go backend/internal/compose/attentionriskseam.go backend/internal/modules/deals/deal_read.go backend/internal/modules/deals/atrisklist.go -->
# Home and the Worklist: how the day is ranked

Home has one ranking engine behind three views: the Worklist, Home's front page, and the weekly review. The server ranks every row once, by one fixed order of ranking steps. Focus is a cut of that same order, taken before the queue's filter and page limit, so no client can rank work on its
own. Promises read from a conversation reach the queue through one dispatch rule.

Home's completed changes and Worklist history use the same reader in `magic/completed.go`.
It owns admission, grouping, order and receipt identity. History keeps missing-source and lower-bound counts across pages.

The weekly job freezes each member's week and then each team's. A frozen week never changes, except that a team week
with no measured member is replaced by its first real measure. See `your-day.md` and `your-week.md` for the user-facing rules.

- `backend/internal/compose/attention/`: the ranking (`rank.go`, `ranksteps.go`, `bands.go`), the classifiers (`classify*.go`) and Focus (`focus.go`).
- `backend/api/worklist-kinds.yaml`: each Worklist kind's category, screen, owner answers, personal read and Done.
  `backend/tools/gen-worklist` writes it into `attention/kinds_gen.go` and `frontend/src/lib/worklistkinds.gen.ts`.
- `backend/internal/compose/commitmentdispatch.go` and `backend/internal/compose/commitmentsettle.go`: promises and the tasks they become.
- `backend/internal/compose/weeklyjobs.go`, `weeklyteamjobs.go`, `weeklyenrichjobs.go` and `backend/internal/compose/weekly/`: the weekly review.
- `backend/internal/modules/deals/closedate.go` and `closedatesweep.go`: the nightly close date repair; `changeacceptance.go`: **Accept**.
- `backend/internal/modules/notices/store.go` and `backend/internal/modules/automation/handlers_event.go`: stage change notices.
- `frontend/src/lib/router.tsx` and `frontend/src/features/brief/brief.queue.tsx`: old addresses.

The Worklist read still takes `shape=home`. The contract flags it as old, and the web app no longer sends it. The read
assembles and ranks the same lanes, and Focus, the summary, the counted candidates and the figures are the same as the
queue's. It then carries only the day's meeting rows, and skips the page cut, the walk and the rows below the cut. Home
reads `GET /home/deals`, which keeps no answer between reads. The Worklist drawer reads the queue itself when it opens.

Worklist snapshots and ranked search queries share the pool's read allowance in `database/readadmission.go`. They wait for that allowance before they use a connection. The `database.read_concurrency` boot setting sizes that allowance, bounded by half the pool with at least one slot. This leaves room for short transactions such as the signed-in user's profile. The wait ends when the caller leaves or the queue deadline expires.

Joining a snapshot shares its allowance and keeps its isolation and access checks. A single-connection pool can still run one large read. Ordinary snapshots and writes use the pool directly. Statement costs, process metrics and the morning load test count admission wait apart from pool checkout.

The Worklist assembles its lanes in one database snapshot and reuses plans for that read. The waiting queue binds its scan cap so its statement text stays stable across pages, and it keeps named plans inside the snapshot. The personal review also uses a snapshot for waiting mail. Outside those reads, the waiting walk plans with each set of bound values so it can stop at the cap. The privacy notice queue uses a custom plan because its bound state list must be visible to the partial-index planner. The plan-mode scopes restore the mode they found before the next read.

A newer outside message on the thread or a reply that reached the sender can settle a message. We store that time in `reply_settled_at`. The owed check reads it before its full clause, so a settled message skips the costly thread and answer reads. Only the `reply_settled_stamp` job writes it, through the same SQL the full clause uses.

The stamp depends on the confirmed company domains. A change to those domains makes the worker check the messages again in batches. Triggers on `comms_outbound`, `activity`, `activity_participant` and `contact_email` clear it when a write can change it, so a missing or cleared stamp only costs time.

The Worklist asks for contact names, recent contact and company activity, the companies of deals, meeting hosts, rooms and owners in one batch. It checks older contact history when the reader cannot see recent messages. The stage metrics count database calls as well as statements, with a batch counted as one exchange. Internal plan lookups can cost another protocol round trip. The Worklist integration read holds a limit on calls and protocol round trips for a seeded open-task day, held by `worklistcost_integration_test.go`. Its local test pool counts Query and Sync messages, including plan lookups, without keeping SQL or values.

The snapshot sets its plan mode once; task windows share mail identities, and follow-up sources share their setting read in that transaction. A read on another connection loads the setting again. Setting writes clear the saved value, and a savepoint rollback clears the transaction's saved reads.

## The personal review

The app requests a read-only Home grant for eligible signed-in members by default. If a member says no or turns it off, the app leaves it off. This does not enable other agents.

The worker has one slot at the start of the reader's local day. A start in working hours takes the first of up to 8 slots at least an hour apart. A failed job consumes its slot. If the facts change while the model works, the worker checks the answer against the new facts once. The worker checks the last 24 hours of attempts before it reads mail and deals. It checks again under lock in case a refresh took the slot.

If the answer no longer fits and Home has no safe advice, the worker can retry after ten minutes. It has one extra slot per 24 hours for this case. If no slot is free, Home can show the last advice for up to three days after the review.

After that it checks access again and can show the old order without the old reasons. If a check on hidden advice fails, that worker waits until the next hour. A change in access, a new review or a free slot ends the wait. Home can show new work beside the last review and its original time.

The audit keeps the order of actions and why an action left the last review. It uses row numbers and leaves out names and message text. The reviewer reads tasks, leads, deals and both sides of waiting mail. A task on a colleague’s deal stays separate. If advice names a colleague the task does not name, Home uses the task title. A task without a safe title stays in the Worklist.

The Worklist mail reader checks who owes a reply, includes messages filed on a contact alone and leaves snoozed work out. Account owners can reuse routine briefs about quiet deals. A [saved decision](../../backend/internal/shared/homereview/freshness.go) on a lead or deal lasts at most seven local days from the first review. Copying it into a later review keeps the original date. A date the reviewer set or a change to a linked item can bring the work back sooner.

A new task on a different deal leaves that brief in place. A task on the same thread brings the deal back into the review. New deal activity replaces old advice even without a summary. Home keeps the last review time.

Home gives current work room before [older lead notes](../../backend/internal/shared/homereview/fit.go). When only old notes are left, the next review keeps the same order and reads the next notes. This requires the same reader, day, evidence and access, no extra record reads and no deadline crossed. A new message or a change of permission makes Home check the work again.

The reviewer reads a lead without its own advice. Otherwise its last answer would look like new evidence. Home checks the lead facts and opens each saved record again with current permissions. Each [batch of leads](../../backend/internal/shared/homereview/leads.go) needs every record the reviewer opened for it. A changed record leaves other batches alone. If the saved review lacks that link, Home checks all its reads together.

When the app archives or hides mail, Home checks the saved sources at commit. It checks notes, changes to links, the loss of a participant and tasks made from the message. Advice that used none of them stays visible without a model call, and the page still checks for new work. When an old report, model log or stored original expires, Home keeps the review. Erasing a source message removes choices that depend on it. Home checks the other choices against current records and keeps their order and time without text that could quote the message.

Changing a domain for an outside company refreshes Home and keeps the reasons for the review. Removing a domain of the installation’s own company can narrow access to mail, so Home checks access again.

A change to access can hide a shared answer because it can quote several records. The `priority_only` field tells the page and the PDF to use current record details when only the order is safe. Home fetches the review again when the activity feed reports completion, the connection returns or you return to a tab with dated advice. The [plan](../../backend/internal/compose/attention/homeplan.go) checks each source before the page limits the cards. The [saved order](../../backend/internal/compose/sellerday/order.go) keeps the time and references without the words. A withdrawal clears the order.

The worker can restore the words beside new work if the earlier facts still match and the reader can open every source. Partial reviews, tool reads and words from an earlier review still need the full check. If a privacy change clears the review, Home reads direct commitments again from visible sent mail. A reader or the worker can use the next available [review slot](../../backend/internal/compose/sellerday/slots.go).

The briefing and its work list share [one order](../../backend/internal/compose/attention/homepriority.go). A promise you owe that is due soon comes before a buyer waiting for your reply. For two buyers Home uses the order in the plan. A new lead due a reply can come before the plan, and an urgent task can come before a check.

When a deal request becomes your task, it keeps its place if you can read it and the reply still needs action now. Home checks access again when a grant ends. Your own deals keep the full row even while waiting. A deal with no action has a link to open it.

The reviewer reads every time on the reader's clock. A "Not right" on a deal reaches it only while the row still gives the advice that was marked. `homeNotRight` in `homedealsseam.go` reads it as the row does. Later reviews the same day reuse each fact's short label, kept in the stored result, and the next day numbers from 1.

A deal shows its newest three messages, the last of each kind, two notes and two tasks. In the 25 entries read (`historyDepth`), our later mail never hides the last one received. `entryLabel` in `sellerday/entries.go` names each from stored fields, not its words. A mail that bounced or never left says so. Leads owed a first reply come first.

A day too full for one turn is still reviewed. `fit` in `shared/homereview` first cuts older entries, then the newest. A
mail still to answer and a meeting held this week are cut last. Then it drops the quietest facts and marks the review
partial, never a fact marked `Obligation`, which an owed website lead is not. A colleague's work goes first, then
leads that do not wait for us, then sent mail. A deal behind a task or an owed mail goes last.

The [review loop](../../backend/internal/modules/agents/runner/home.go) saves half the output for the answer, with thinking included. The model can open one record on its first turn. With three turns and enough output left, it can then give an answer and correct it.
A failed refresh leaves the last readable review and its time in place. The run keeps a reason without private model text.

The validator checks the whole lead explanation before it cuts the text to fit around the next step. The [review draft](../../backend/internal/shared/homereview/correction.go) asks the model to fix only the items that failed a check. Home keeps the other items in place and checks the whole answer again. If the fix fails, Home can keep the work it could check and mark the review partial. A `wait` on the reader's own task becomes
`routine`, so the task stays listed. A mail that asks for nothing may be left to its deal's brief.

## How a row is ranked

A row gets a hard level that says what kind of work it is (`rank.go`). From the top: `levelPinned`,
`levelWaiting` (a customer, a meeting or a legal clock), `levelPromise`, `levelMaterialRisk`, `levelAgreed`,
`levelBlocking` and `levelRoutine`. A level is never a score. With a score, a big enough pile of cheap work
outranks one customer who waits; with levels, sixty duplicate merges never reach the top.

The first [ranking step](../../backend/internal/compose/attention/ranksteps.go) that separates two rows explains their order.
A crowded row can sort below a row of a lower level. The Worklist says the personal review took part only when
it separates rows still tied after pins, bands and commitments. New leads from the website keep their own order.
The screen shows the facts that admit work, without a sentence for each comparison.
Deadline leads the steps after `level` because an agreed date runs out.

Bands are headings drawn from the level and the source, never stored (`bands.go`). `bandOrder` is `now`,
`keep_momentum`, `build_pipeline`, `review`, `more`. Crowding moves a row down and never up. Past the first group of waiting customers, the rest leave the `now` band but stay ahead of upkeep work. Without that rule a hundred
replies would fill the page with one kind of work.

The classifiers hold the windows. `waitingStaleDays` (14, `classifywaiting.go`) moves an old wait out of the
top band, since two weeks of silence has already cost what it will cost. An old wait on an open deal stays in recovery.

`classifylegal.go` lifts a privacy notice duty 7 days before its deadline. Then `openedOverdue` ranks a duty recorded
more than 24 hours after its deadline as routine, with the reason `opened_overdue`. That is imported history, not
today's breach; a duty that fell due while on record stays urgent. `recoveryHorizonDays` (14, `classifyrisk.go`) makes
deal recovery urgent when the expected close is past or inside it.

A meeting that starts within `meetingHorizon` (2 hours, `rank.go`) is `levelWaiting` until the reader says
**I’m ready** (`classifyMeeting` in `meeting.go`). Then it keeps its `meeting_soon` reason at `levelAgreed`.
The store keeps that answer per attendee, with the start, the guests and a fingerprint of the invite's own
description. A change to any of them asks again; a note typed into the meeting does not.

## Views and later tasks

`view` (`attention/views.go`) splits the ranked day into **Today**, **Decisions** and **System** by category.
The split comes before the page is cut, so a walk never reaches another view's rows. The cursor binds the view.

A task due in the `upcomingHorizonDays` (14, `feed.go`) after today takes the `upcoming` category (`classify.go`),
unless it is late or its reminder is due. Such a row is shown only when the filter asks for `upcoming`, and `summary`
never counts it, so later work cannot raise Today's total. The lanes read no task due after that window.

## Deal suggestions need current facts

`admittedBriefItems` in `attention/briefadmission.go` checks each brief suggestion before counts, filters and pages.
It uses current deal facts and the risk facts already read for this caller.
A stored signal or finding cannot create current work alone. Suggestions without current facts stay in the stored brief.

Home and Worklist use the same typed reasons. Deal values and dates keep their own fields.

Current deal actions use the deal page's rules over one batch of owning reads. They are read for every brief and at-risk deal row on the page. A deal the tail reached carries the action it would carry in the ranked top.
They share the Worklist's database snapshot. A failed advice read keeps the work and names the gap.

Saved model words are an earlier view, with their written date. They never admit work or change its rank.
A reader must still have access to the source records used to write those words.

The action has no separate stored copy for an event handler to refresh.
Owner writes keep their normal audit and outbox path. Late or repeated jobs cannot make an old card supply a current action.
The client keeps its existing live reads and refreshes after writes.

A task from this action carries its rule and source basis into the normal task writer.
That writer checks the same rules again inside a `Serializable` transaction.
A changed basis returns a version conflict. Only one task can commit from the same basis.

The other prepared actions check that basis before opening. Tasks you create keep their existing write path.

Stored findings follow the current audience of their cited activities on both run reads and item read-backs.

## Ownership comes before scan limits

`backend/internal/compose/attention/recordowners.go` resolves the queue's owners before the deal risk read.
The deal store applies these owners and the caller's visibility rules before limiting either the quiet or overdue scan.
An empty set reads no owners. No set means the visible workspace view.
Team reads keep work from former team members and work with no owner.

Company and lead duplicate pairs and tag suggestions have no requested decider.
**Mine** and chosen member views skip those sources before building the decision page and counts.
**Unassigned** and wider views keep them. Approvals keep their requested-decider query.

A deal suggestion (source `deal_suggestion`, `attention/suggestionlane.go`) belongs to its company's owner.
Its list and count take the same owner set as the deal risk read.
So each view reads only the suggestions for companies its owners hold.
The row names the company's current owner as its requested decider, read at request time.

A change of company owner moves the suggestion with no write to it.
A suggestion for a company with no owner shows under **Unassigned** and in team views.
`GET /attention` answers for the acting reader, so its suggestion lane and count hold only the reader's own companies.
An owner who may not read all of a suggestion's evidence does not get the row, and no other reader gets it in their place.
The suggestion ranks as a possible deal, at the level of a held customer send.
It sits below customer replies, promises, deal risk and agreed tasks, and above routine work on records.

Contact pairs reach the queue as contact cases (source `contact_case`, `attention/contactcaselane.go`), never one pair at a time.
A case is a group of contacts joined by open pairs, and its row id is the lowest member id.
The case read binds the page's owner before it ranks.
So **Mine** and a chosen member view show every case with a member that owner owns.
The row names that owner as its requested decider, so each owner of a member sees the case on their own page.

**Unassigned** shows the cases where no member has a live owner.
A wider view names the reader if they own a member, then an owner in the team the page shows, then the first owner.
**Done** hides a case for that owner alone, and the other owners keep it.
Cases count into the open duplicates total, and they come first in each round of the decision lane.

The final scope cut still checks the owner. It cannot add candidates a source has already left out.
Home, Focus, source reach and summary counts use the same scoped day.

## Totals and the rows below the ranked top

Only the first rows are ranked. Ranking needs every candidate in hand, so each lane reads to its cap.
The ranked rows are those candidates, frozen as a walk (`walk.go`). Totals come on the first page, with no
later counting pass and no background job. A source is counted in SQL when the count fits the first page's budget.
Otherwise it stays a floor, for the measured reason the census gives.

A category states an exact `total` only when every source behind it was read whole or counted by its store
(`withTotals` in `attention/totals.go`). The count runs the source's own admission rules in SQL, so it
matches what the list holds. `attention/backlog.go` holds the counts and runs them only for a source its lane cut.
A count that fails leaves the category a floor and does not fail the page.

Once the ranked rows run out, the next pages load a tail (`attention/backlogtail.go`). Each cut source goes on
from its own keyset, skipping the rows the ranked top already holds. The tail rows go through the same admission,
scope, Done, view and filter steps as the top. The reader's Done marks are read for the tail rows too.

Every tail row heads the last band, `more` (`pastTheRanking`), so a walk never reopens a band. Tail rows
carry no `above_next`, and the ranked row above the first one claims no order over it. The client draws a
heading per run of one band. Our own mails that wait for an answer form one group after Now. A later page can add to it.

The cursor carries where each source stopped, and binds the same scope, owner, view and filter as before. The list ends when
every source in the tail is read to its end. A source that fails while the tail loads is named in
`sources_unavailable`, and the list stops short of it.

The tail merges its sources by one order every store can sort by in SQL (`attention/backlogmerge.go`). Each row has
a time: a task's due date, when a waiting customer's message came in, or a deal's expected close date. Rows go
from the earliest time to the latest, and an undated task or deal goes last. A tie goes to the source's name, then to the store's own order. So the
longest-standing work comes first, whichever source holds it. Approvals and suggestions have no time in this order,
so they come after the dated rows.

Which day it is depends on the screen. Your own lists read the day in your own time zone: your Worklist, your Home and
your brief. A screen that puts the work of several colleagues side by side reads the installation's time zone, so every viewer sees
one day end. A reader with no zone of their own falls back to the installation's. One function answers this for every
reader (`compose/dayrule`), and the same rule in SQL is `occurredday.ZoneSQL`.

Each source reads a batch after where it stopped. A row is shown only once no source with more rows could still hold an
earlier one. Each source then moves to the row after the last one it gave, and reads the rest again on the next page.

The first page decides which sources the tail reads: those its lanes cut. After that, a source leaves the tail only
when its own read finds nothing more, so completing tasks above never ends it. The cursor also keeps the first page's
time, day end and time zone. Every later page reads that same window, even once the day has changed. Its fingerprint
names the tail's version, so a binary without the tail refuses the cursor instead of ending the walk early.

These sources are read on in the tail today:

- Tasks (`WithTaskBacklog`, `compose/attentiontaskseam.go`). Its today window and its later window each have a
  count, taken on the first page only. A team page reads and counts the roster's tasks and nobody's in SQL, as its
  scope keeps them. Its task totals are exact only when the roster was read whole. A roster cut at its cap, or one that
  failed, leaves every category of the page without a total (`withTotals` in `attention/totals.go`).
- Customers waiting (`WithWaitingBacklog`, `compose/correspondence/waiting.go`). Each read judges a fixed number of
  messages in SQL (`modules/activities/waitingcards.go`) and folds them as the lane does. A conversation of requests
  is one card, and other mail is one card per sender and subject. The category has no count: judging every message
  costs more than the first page may spend.
- Approvals (`WithApprovalBacklog`, `ApprovalsAfter` in `compose/attentionseam.go`). The tail goes on with the
  approval engine's inbox read, under the lane's own query and its check of who may decide, newest staged first. It starts
  just after the last approval the ranked rows hold (`approvalTailStart` in `attention/backlogapproval.go`), so no
  approval is skipped or served twice.
- Deal and tag suggestions (`WithDealSuggestionBacklog` and `WithTagSuggestionBacklog`,
  `compose/suggestionlanes/seam.go`). Each goes on with its store's own list, newest first, under the lane's
  owners and visibility rule. Each starts just after the last suggestion of its kind the ranked rows hold
  (`decisionTailStarts` in `attention/backlogsuggestion.go`).

- Deals at risk (`WithRiskBacklog`, `compose/attentionriskseam.go`). The lane reads two sweeps of 50: quiet deals and
  deals past their close. The tail reads both as one predicate (`AtRiskWindow` in `modules/deals/atrisklist.go`),
  by expected close, and draws each deal as the lane does.

  A deal a waiting card names is left out, even when that card is far down the waiting source (`DealsWaiting`). So
  is a deal with an open task due within 7 days (`TasksOnDeals`, judged by the ranked page's rule). A deal a brief
  row above already names is left out too, so one deal is one row. A reader can mark a tail deal done, and the Done check reads the tail for it.

Mail a sending system wrote is left out of the waiting lane and its tail, unless it asks us something. Capture and
the activity writer stamp it on `sender_is_machine` with the one Go rule, and the tail drops stamped mail in SQL.
The lane and the tail also ask the rule itself, so mail from before the stamp is judged as before.

Mail that carried a List-Unsubscribe header (`bulk_mail_attested`) waits only once a human took it on as a request.
An `asks_us` verdict from the classifier alone does not put a newsletter on the lane (`owedSQL` in
`modules/activities/answered.go`). Our own newsletter waits on no reply, and a newsletter on a thread answers nothing,
because the follow-up rule reads `relstrength.WrittenByHumanSQL`.

The approval engine counts approvals under the lane's own query, so a cut lane still states their exact total. The
tail reaches every row it counts. A team page states no approval total, because the count does not judge by the
team's roster (`exactSources` in `attention/totals.go`). Deal and tag suggestions state their stores' counts the
same way, in scopes that include them.

The decisions total and the Worklist's `review` count the same set of rows, by `readerSettles` in
`attention/readings.go`. An approval counts also while its preview is stale or blocked, because the reader can
refresh it. A duplicate pair without verbs waits on someone else and does not count. Where the total is stated,
`review` is that total, so Home and the Worklist show one number.

The changed-since-brief link ends at the ranked snapshot its badge counts. It counts the rows
left after grouping and Done, and each page keeps their changed flags. Without that filter, the
Worklist still loads later rows.

Every other cut source leaves its category a floor, and the list ends at the ranked rows for it.
The reasons each one is not counted yet are in [the source census](../reference/worklist-source-census.md).

## Personal work needs its own owner

The mail request writer and waiting read share the direct-recipient rule in
`activities/mailresponsibility.go`. Owning a contact or being able to read shared mail does not assign its reply.
A personal or chosen team member view applies that rule before the source limit, counts and Focus.
A chosen member view uses that member’s choices, while access checks still use the viewer.
Team keeps its shared view.

The capture writer keeps the mailbox owner's parsed To and Cc roles without creating another contact.
A delivery record alone is not a To role.

Record task lists, project counts and deal next-step checks share
`activities.CurrentTaskClause`. Old automatic work needs current source evidence or a real human change.
Import audits and record filing do not count as human changes.
Raw history keeps the original records and their status.

An automatic mail task also needs a current request addressed to the user who holds it.
Editing the displayed body cannot change that evidence.
The request writer and current task readers share the recipient rule and mail horizon.
Reads hide old automatic work even before a background job runs.
A later email to a contact does not show that a task or promise was done.

A deal's standing is the one exception to the rule that a seat must be live to answer mail. The
deal's owner may no longer sign in. The standing still counts the buyer mail addressed to that owner,
and the owner's reply reminder for it. The owner's addresses count only on their own deals
(`storekit.InactiveOwnerMailIdentities`).

Every other read leaves that mail to nobody. An address a live
colleague holds stays the colleague's. A removed member's addresses do not count.

Advice to review a lead uses the source event's time and the same horizon.
An answered inbound stops being a new reply; that does not settle a separate request.
A booked meeting keeps its state, including a future meeting or one called off.
A meeting invite still waiting on an answer keeps its band, and the meeting it books does not move it. Its move is none, not a drafted reply.
Filing old mail keeps the source without making the advice new.

A later calendar mail that moved, renamed or canceled a meeting has no move either.
Neither does a guest's answer. Only a proposed new time keeps the drafted reply.

The writer and open-task readers share this admission, so stale tasks cannot block a new reply.
A task to review a lead or report a new arrival has no generated deadline.
The date of an old task that no human changed is not an overdue date.
Human changes keep their chosen deadlines.

## Focus is a cut of the same ranking

`focusOf` in `focus.go` sorts the whole assembled day, keeps the rows `focusEligible` accepts, and cuts at
`focusLimit` (6). It runs before the queue filter and the page limit, so a filter or a short page can never
hide a card. It is a projection of the one ranking, not a second scoring system.

`focusEligible` keeps rows under `levelRoutine`, with four rules by source. A notice must be urgent work. A
task with a future deadline counts only when it is due today. A meeting counts only when it is unprepared
and starts within 24 hours. An admitted deal suggestion counts when current facts call for action.

The counts on `WorklistFocus` in `backend/api/crm.yaml`:

| Field | Meaning |
|---|---|
| `focus.total` | Eligible cards before the cut; a group counts once |
| `focus.by_category[].total` | The same eligible cards per category, in ranked order; a category with none is left out, and the totals add up to `focus.total` |
| `focus.urgent_remaining` | Urgent rows no card names one by one, in the units of `summary.urgent` |

A group card does not prove each member is urgent, so `urgent_remaining` takes off only the rows a card
names. Source limits, failed reads and held-back reads keep their own meaning on the enclosing worklist.
Neither the last page nor a full Focus proves that every source was read in full.

## What the brief may claim

These rules hold the morning brief to what it read:

- A failed source is named with a retry, never shown as zero. A source the reader may not open is `withheld`, and one that did not answer is `failed`.
- Deal values leave out deals with no price and say how many (`attention/readings.go`). The value is not a forecast.
- A close date the repair set is a reason to confirm the forecast, not evidence of a customer promise. Cards keep the provisional flag and the forecast group.
- Meetings count calendar entries still to come. The brief does not claim a user is prepared unless the source says so.
- A pin changes the reader's order only, never how urgent a row is.
- A task never takes on advice made for its deal.
- A weekly commitment with a due date enters the day on that date, in the installation's time zone (`attention/planlane.go`).

## Close dates and Accept

The nightly sweep in `closedatesweep.go` replaces a missing or past expected close only when
observed history supports an estimate, and keeps any future date. `proposedCloseDate` in `closedate.go` takes today plus the median days per stage of won deals in the
pipeline, times `StagesToGo`, rounded up to whole weeks. The floor is 7 days. Below `CloseDateMinHistory`
(20 won deals) it keeps the date as it is. You still need to confirm estimates. They record the observed
won-deal count, median days per stage and stages left.

A stalled deal keeps its future date while its forecast category drops one step. A missing or past
date still needs enough observed history before it can be replaced. Only a replaced date is
provisional; a future date a human set stays theirs.

`setCloseDate` in `closedatecorrect.go` and `setWinProbability` in `winprobability.go` write only a real change. The sweep sees a quiet deal again every night. Without that guard, the audit log would show a forecast that moves each night while it stands
still.

No screen asks the reader to sign off a change Margince made, because each change carries its Undo.
`PendingChangesOwnedBy` in `changereport.go` lists a change for 7 days. Undo goes through the guarded
stage undo for a stage move, and through the record history for a date. **Accept**
(`acceptAppliedDealChange`, `changeacceptance.go`) stays in the API for older clients, marked to be
removed. It records an audited review and takes the change off the list, but writes nothing to the deal.

## Promises read from a conversation

`CommitmentDispatcher` in `commitmentdispatch.go` is the one rule every extractor calls, for meetings and
mail alike:

- A customer's promise is filed as a claim on their contact and watched. It never becomes a task, since nobody here can do it. `GET /deals/{id}/commitments` lists the open ones for the deal's account. A new one stages a follow-up task for the member who owns the conversation (`followUpOf`). The task shares the claim's source and evidence key but is not the claim's task, so its **Done** leaves the promise open. Settling the claim completes the follow-up (`commitmentsettle.go`), and later mail to the customer on the thread asks **This may be done** about it (`ClaimsOnOrChasedByTasks`).
- A named colleague's promise becomes their task. At or above `CommitmentTaskConfidence` (0.85) the task is written at once, captured by the extractor's `agent:` principal. Below it the promise is staged as a `commitment_task` proposal.
- If no colleague can take the promise as a task, it stays an open claim on the contact. No task or proposal is made. This happens when nobody is named, when the named seat is an agent or has left, or when they may not read the private mail.
- In private mail, `PrivateTo` keeps the promise with its owner, and the task is readable by its holder alone.

`commitmentmeaning.go` checks what the words ask someone to do before the dispatcher creates work.
Completed work, an offer, a request without agreement and work that depends on something that has not happened yet create no task or proposal.
The reading keeps that reason with the source. Missing or invalid meaning stops the reading so it can be retried.
A deadline such as "next week" keeps its quoted range and sets no due day. A day needs its own source words.

Before writing new work, `CommitmentAdmissionEvidenceTx` checks the source and any later mail. The dispatcher uses the source date saved by capture, or reads the original mail date for older rows.
Its rule version is `CommitmentAdmissionVersion`, in `backend/internal/modules/activities/commitmentadmission.go`.
The commitment window uses `automaticCommitmentHorizonDays` (30). A promise or agreed deadline within that window stays current, as does a deadline still ahead.

Unknown times and unread later context stop new work. This does not mark the promise done.
Human changes keep tasks current. A machine claim without a current admission stays with its source for review. It does not become personal work because the reader owns the contact. Assigned promises use the task lane; claims without tasks name no personal owner.

Canceled meetings create no new work after their scheduled start. A future booked meeting waits until it has taken place.
Promises that need review do not create fresh open account signals.

A history read adds the newest bounded thread window, without moving the history cursor past unread older messages.
`extractContextMessages` bounds both windows together. A gap or unread new text stops admission. A cut counts as read only when every line left out is quoted history; an inline answer below the cut stays unread.

`activity_commitment_admission` keeps the reason, source quote, rule version and read time under the source's access rules.
The activity audit stores decision metadata without copying source text. Later read times stop stale results from replacing newer ones.
Contact and company timelines show commitment review counts on sources and their threads.

Open **Commitment review** in the source drawer to see why no work was created. Readers can check later replies and add a follow-up from a linked record.
This is the bounded review route for threads with more later context than the read window holds; the scan still moves forward.
A transcript reading also reports why a commitment needs more evidence.

Partial delivery leaves the original promise open. A repeated promise keeps the original source and quoted clause, so it cannot create a second task for the same work.
A stated renewal records its message and source time. It can update the deadline on an open automatic task and its claim; human changes and completed or archived tasks keep their state.
The dispatcher locks the original source before applying a renewal. An older renewing message cannot replace a newer one, even when a later pass reads it.

Completion follows the stored source and the quoted clause's key. Pending task proposals end only after every recipient claim for that promise is done or dismissed.
A completed commitment task can end its proposal when no contact claim exists. A blank key proves no link.

One promise to several known recipients creates one task with a claim for each recipient. Home and Worklist show each visible recipient and their status. Different asks keep separate tasks.
A later reading that leaves out a recipient does not remove an existing claim. A human can dismiss a claim that is no longer owed.

A later recipient joins automatic work directly when no human has changed it. A task a human accepted or changed needs approval to attach that recipient.
That approval names the existing task and changes no task fields.

Automatic completion counts all claims for the promise, including recipients whose attachment needs approval. Completing one recipient's claim cannot complete work still owed to another recipient.

Completion events use the original member's current access. A task completion read later checks the task again and leaves reopened work alone.
The notice worker removes notices for proposals that ended; the source and audit stay available under their access rules.

The day folds an approval's notice into its decision before counting or paging. The approval engine checks ownership and access by identifier, even beyond the loaded decision page.
Titles and target records prove no link. A notice keeps its place when no pending decision is in scope.
`notices_more_available` keeps the original scan bound after folding; Worklist derives its notice coverage from that same field.

Signal and transcript readers use the `premium` tier by default. Their certification cases check meaning, ownership and recipient attribution.
Each reading uses tokens at that tier. Work waits in the queue when the budget runs out.

The task threshold applies only after the meaning of the promise admits work. A soft offer cannot become a task through confidence alone.
`TestAutomaticTaskConfidenceFitsCertifiedCommitments` checks the threshold against current certification records. The corpus also checks that soft offers create no work.

`commitmentLocator` keys a promise on its source, side, party and quoted words, built by the server and not
from the model's text. A new reading that words the summary another way still finds the old promise. The key
covers archived tasks, refused proposals and dismissed claims, so none of them comes back.

`commitmentsettle.go` keeps a promise and its task in step, as consumer group `cg:commitment-settle`. A task
marked done settles its readable open claims. A claim settled as done completes its task only when no recipient claim stays open. Each side does nothing
when the other is already done, so the pair cannot loop. Opening the task again leaves the claim kept, and
dismissing a claim leaves the task alone: a kept promise that was reopened was still kept. The write runs
as the human behind the event, so it cannot settle a claim or a task that human may not change.

A confirmed email request becomes a task through a separate hourly pass, `owedclassify.go`. The task is
undated unless the request states a deadline after a word such as "Deadline" or "by". Its
rules are on [customer-requests.md](customer-requests.md).

## The weekly job

`weekly_review_generate` ticks hourly (`backend/api/jobs.yaml`) so it can reach personal delivery
windows. Reviews keep the installation's last closed reporting week. Later working days allow
catch-up within that week; once the next reporting week opens, the candidate query asks about the
newly closed week. Existing review and mail claims keep repeated ticks from sending a second copy.

`measureWorkspace` in `weeklyjobs.go` measures every due member first, each under their own authority.
Model text and mail come after, because a stalled relay must not cost a member the review itself. One
member's failure does not stop the others; the job fails at the end with all of them joined, and retries.
`narrateBudget` (40 seconds) bounds the model call for one member.
The sentence is asked for in the member's saved language, else the installation's;
`recipientLanguage` in `maillanguage.go` answers that for the weekly mail too.

`snapshotTeams` in `weeklyteamjobs.go` skips a team while any of its members failed on this run, so a team
total never stands on a missing member. It reads the team as a member who has the rights to open it, trying each in turn. Not every member may read a team's week. A team with no live members gets no
snapshot, because an empty week would claim the team did nothing. While the installation setting
`installation.individual_performance` is off, `measureWorkspace` freezes no team week at all, and
`readTeamReview` refuses every stored one with `individual_performance_off`. Both read the setting
in their own transaction, and `teamWeekWithdrawn` reads it again before a weekly mail that names a
team's members goes out.

`team_weekly_review` is written once per team and week (`teamreviewstore.go`). The one exception is a
snapshot that counted zero members: its first real measure replaces it, keeps its id, and writes an audit
row. A snapshot that counted anyone never changes.

## Who a notice names

Stage change notices come from `stageChangeNotify` in `handlers_event.go`. A notice keeps the actor and time
of the stage move through live and retry delivery. A dedupe key per recipient and event stops a second
copy. A move the recipient made is dropped before delivery. `notTheReadersOwnStageMove` in `store.go` drops
it from every unread list too, before the page limit, and the deal history keeps it. An unknown author is
never read as the recipient.

Older notices got their facts back in migration
`1789335792_stage_notices_recover_the_change_they_report`, by following the event that created each notice
to the stage change that caused it. It never matched by deal name or nearby times, since neither names one
move. Recorded stage names come first; without them, only a stage setup nobody has edited gives a name.

## What a row offers

The verbs on a row that change a record come from its `actions`, which the server sets. So the screen never
offers a write the server would refuse. A task row (`taskActions` in `taskactions.go`) offers `complete` and `snooze`, and `take`
when nobody holds the task. `take` shows on every scope, because nobody holding a task is a fact about the
task and not about the view.

A meeting owed an outcome (`meetingOutcomeActions` in `meeting.go`) offers `decide` and `cancel`.
The four answers record held, no-show, canceled or moved. A past booking invite may end
canceled without a calendar command or guest mail. A future invite still owns the meeting's time
and words: `PATCH /activities/{id}` refuses that cancel with `calendar_managed`.
Record pages ask the same question through `Activity.awaiting_outcome`, which uses the lane's rule
without its look-back window.

A reader who may see a task or meeting and not change it gets no verbs. The reason `read_only` says why,
so an empty row does not look broken.

## Addresses

Home's address is `#/home` in every language. `parseHash` in `router.tsx` sends `#/brief` to Home with its
query kept. `WorklistRedirect` in `brief.queue.tsx` sends `#/worklist` and its owner or `unassigned` form
to Home with the queue open, its `queue_scope` dial set and its filters kept. The queue drawer has its own
`queue_scope`, so changing it never changes the Morning or Weekly view behind it.

`openQueue` opens the drawer on a new entry, so Back closes it. `closeQueue` goes back to the Home entry under it. When none is there, it replaces the entry of the drawer with Home, without the dials of the drawer.

Quiet relationships use the same scoped read and row renderer in a separate optional
list. They join the work queue and Focus only when the reader pins them. A pin
keeps the routine meaning and names the reader's choice; it adds no deadline or
deal dependency. Existing tasks and waiting replies remove duplicate suggestions.

### One check of which activities the reader may see

Home shows activities in many lists. Each list first finds the ids it can show, then asks `auth.ActivityAccessOf` which of them the reader may see, and only then reads the rows. Postgres plans the long access rule once for each connection, which keeps the first read on a new connection short.

- The rule stays in `platform/auth`. The answer says two things apart: the reader may know that the activity exists, and the reader may read its words. A row with only the first is listed without its words.
- A page limit counts only rows the reader may see. When hidden rows fill a page, the list reads further. A count checks every id. An id that fails the check goes into no answer, count, log line or error.
- The answers are kept for one database snapshot and one reader (`snapshotreads`). The next read asks again, so a restricted or archived activity is gone from it.

## The new Home screen

The front page draws from one read, `GET /home/deals`. The Meetings page also reads the member’s calendar through `GET /activities` with `my_meetings`. It answers the deals that need the reader, the open leads and the other work due today. It also carries today's meetings, the header values and the counts.

The read is in `frontend/src/lib/homedeals.ts`. Its key sits under the Worklist's own key, so a write that refreshes the Worklist refreshes Home too. The screen is the Daily, in `frontend/src/features/brief/daily*.tsx`; the read, the queue and the drawer are in `home.*`.

Home separates the reader's actions from deadlines on a colleague’s deal. Review shows the overdue task and its due date. The source shows who has the task only when the reader can see that name. Opening the summary shows how it was written. An exchange date alone does not say who owes a reply. A pause keeps the deal out of call suggestions.

The Daily has one page and three tabs for more detail.

- The head shows the day and the time of the review, which the section pages show at the foot. **Today**, **Weekly** and **Add task** stand at the two ends of the tabs' row, and on a phone in a row under the name. The tabs **Front page**, **Deals**, **Leads** and **Meetings** stay at the top. The address dial is `daily`, and the first page needs none. The page stands on `VoicePaper`, which prints the sentences Margince wrote as plain text and says so once at the foot. No row repeats whose words it holds, but a task that a colleague holds names them.
- The page opens with the meetings of seven working days on one line. Margince gives the first step and its reason, with the next steps beside it. When there is no first step, Home says why and offers **Open Worklist** if the queue holds work.
- The **Deals** section lists up to five deals, the reader's own first. **See all {count} deals** opens the full list. A row opens the drawer for work the reader can do or the deal record for the rest. The next column shows what moved, what the reader sent, [**Customer payments**](../handbook/customer-payments.md) and **Done for you**. When an extension hides the deals, the look back stands under the other work.
- A deal row shows the win chance from the saved review. A deal the review holds no chance for shows the live one from `chances.WinChances`, as the deal page does. All such deals share one read. When that read fails, the rows stay and show no chance.
- The Leads section (`daily.leads.tsx`) shows up to three lead cards: the reader's own, late ones without owner, and new ones they hand out. Messages from the past 24 hours with no reply come first, newest first, even when the same lead writes again. This includes vendor offers and leaves out messages marked `spam`. Dormant imports have their own count. The review reads old notes once and keeps its reason and next step until the facts change. Home counts all quiet leads but shows only the first 50 links after it ranks them.
- **Other work** holds tasks and meetings with no open deal and all decisions that wait on the reader. It groups them under **Other tasks**, **Decisions** and **Waiting**. Each row writes through the existing Worklist writes. `Review` opens the decision, `Done` completes the task and `Snooze` holds it until the next day. `Dismiss` marks it as not for the reader and `Open` opens the detail. Each write shows its own receipt with Undo.

  A decision about the reader's own deal is here too, because a deal row has no place for it. A decision counts as due today: its date is when it expires.
- The foot has **Back to the top**, **Open the Worklist** and **Get newspaper PDF**. The browser draws A4 pages (`daily.press*.ts`) and offers **Download PDF** and **Print again**. The pages are pictures, so their text cannot be selected. The file leaves out hidden values.

Home says "Your day is clear." only when all sources answered and the reader has no work or other items. It shows the time of the check and **Add task**. An empty tab offers its next step.

Labels and rule sentences come from the English, German or Vietnamese catalog, and the model's sentence shows only in the reader's language. On a phone the sections stack and the column beside the deals follows them. The drawer fills the screen, and the queue and the panel are two steps.

Every section shows one of the five displays through `SurfaceState`. They are loading, current, last checked, partly available and confirmed empty. The last good check is shown with the time. A partly available section names the failed sources. The front page never says the day is clear while a section could not be read.

## Recording a call outcome

`POST /home/call-outcomes` is the one write behind the outcome list of a Home row. The code is `backend/internal/compose/homeoutcome`. The rules for the next attempt and for the time a seller enters are in `backend/internal/compose/calloutcome`, and they read no database.

- One press makes one logged call, one change of the row's task and, for some outcomes, one change of the deal or lead. They commit together. The calls go through the activities, deals and contacts stores, so each keeps its own audit row and event.
- The attempt count has no column. It is the number of live calls that ended `not_reached` or `voicemail` and name the task as their source. The next attempt time is the due time of the task. Taking a call back lowers the count by itself.
- The second attempt falls four working hours after the first, and every later one on the next working day. Working hours come from `identity.WorkingHoursOf`. When the buyer named a window and the next attempt would fall after it, the attempt moves into the window. It is 20 minutes before the window ends. It is never sooner than 15 minutes from now. If that does not fit, the answer says `window_cannot_be_met`.
- A time of day may not be in the past. A day may not be before today. The write takes an RFC 3339 moment and a flag that says whether it names a time of day. Words such as "tomorrow" are the screen's to turn into a moment.
- `not_interested` on a deal only proposes the close. The deal closes as lost when the same request comes again with `confirmed`. On a lead it closes at once.
- The server finds the row and its task itself, in the same transaction. A deal's task is the one its stored standing cites, brought up to date first when that standing does not agree with the open tasks. A lead's task is its soonest open task. A `task_id` that is not that task is refused. Only the deal's owner or the seller the task is for may record. A `wrong_contact` contact must work at the company of the row.
- A deal closes as lost through `deals.CloseLostConfirmed`, which shares the lost-stage lookup with the close Margince makes on its own.
- The answer holds the changed deal row in the shape of `GET /home/deals`. It is read in the same transaction, after the deal's standing was stored again. It leaves out the three parts that need the whole list, so the screen keeps those of its own row. No Home is built.
- The receipt is kept on the server, in the `raw` field of the logged call. It holds the seller who recorded it, the task as it was and the version each write left. It also holds the stage move that closed the deal. The answer names only the call.
- `POST /home/call-outcomes/undo` takes the call id. It checks the seller and archives the call, which uses the receipt up. Then it puts back the task, the contact, the deal or the lead. It does so only where each is as the outcome left it, to the version. A second undo answers `nothing_to_undo`. The row it answers is read from the facts as they are.
- A task with a time of day that the seller set for later today stays Scheduled until that time. A task with only a date acts for its whole day.

## The advice follows new buyer activity

An open Home follows a new mail, call or meeting within about a minute. The page reads `GET /home/deals` every 60 seconds while its tab is visible. It reads again when the tab gets focus, and at the next due time.

On a quiet deal, Home can show the date and a few words from the last email the reader may open. A pause ends on the date saved on the deal. Home does not turn “next week” into a due date. Home marks a failed send for review when the email never left or when it came back from the only address it went to. Home clears the warning when a second send ends without an error. A change to the send updates Home for the owners of the deal and the company.

Each seller has one day version. It adds up the rows of that seller in `home_day_version` and all rows in `home_day_version_everyone`. Triggers raise a row in the same transaction as every write that can change that Home. A writer raises only the row of its own database backend, so two writers never wait on each other. An hourly job (`home_day_version_compact`) folds the rows of connections that have ended into one base row, and the total stays the same. The read answers it as the `ETag` (`HomeVersion` in `backend/internal/compose/sellerday/version.go`).

The tag holds a format number, the counter, the time the next grant ends and a ten-minute step of the clock. The reader's user id keeps each tag private to one seller. Raise the format number when Home needs a field that an older response lacks. The answer and the 304 both say `Cache-Control: private, no-cache` and `Vary: Cookie, Authorization`. When the browser sends a matching tag in `If-None-Match`, the answer is 304 and nothing is built. A quiet open Home costs one statement a minute, plus one build each time the ten-minute step moves.

Whose counter moves:

- A deal moves its owner and the owner of its account, old and new. A change of account owner moves both owners and the owners of the account's open deals.
- An activity moves the seller it is assigned to and the owners of the deals and leads it is filed on. Filing it on a deal or lead, or taking it off, does the same.
- A lead moves its old and new owners. A lead with no owner moves the team members who can take it. Lead changes raise the counter of each seller once per transaction. They skip fields Home does not use. The version needed to take a lead with no owner counts too.
- A contact, its email or its phone moves the owners of the deals and leads it is filed on. A dismissal or a stored sentence moves its seller.
- A change of language, zone or working hours moves that seller. A change of display name moves every seller.
- Each of these moves every seller: a team, a team member, a role, a field mask, a record grant and a consent. So does a stage, an exchange rate or an installation setting.

A grant that runs out writes nothing, so the tag holds the time the reader's next grant ends. When that time passes, a held tag no longer matches. The clock step covers what no trigger raises: system issues, approvals, the evidence behind a live win chance, and a due time that only passes. Each reaches an open Home within ten minutes (`homeVersionBackstop`).

The gate `TestEveryTableHomeReadsRaisesTheDayVersion` reads the SQL of the files that build Home's rows. It fails when a table named there has no `home_day_version` trigger.

What counts as buyer activity has one owner, `relstrength.BuyerActivitySQL`. It is an exchange that a human wrote and the seller did not send. Mail the seller sent, mail from a system and a call nobody answered are noise. Noise does not move a deal in the brief.

It does not bring a dismissed deal back and does not lift a snooze.

- A reply that says the buyer is away does not reach the timeline. It moves one planned next call attempt to the return day when four things hold. It answers a mail we sent to that address. The domain passes DMARC where a result exists.
- The return date is within 30 days and still ahead. The attempt is one of the seller who sent the mail. It was made before the reply was sent. It is filed on the deal or lead of that mail.
- The task title then says "Out of office until the date, next try moved". The move never fails the capture. When two sellers could own the work, nothing moves.
- A bounce flags the address through the existing stop on hard bounces. Neither moves a deal to Review or Act now.
- A reply from the buyer ends a waiting state only when it answers mail we sent. It must share the thread of that mail and come from the address the mail went to. Then it closes the planned call attempt of the seller who sent it, for that buyer and that deal or lead. Mail logged by hand with no thread closes nothing. The attempt count starts again, because it counts the calls of one task.
- A buyer who books a slot on the public booking page proves only that they know an address. The booking settles no request. The row shows "Booked by the buyer" and the time.
- The source line names the mail, call or meeting with its time, such as "Mail from the buyer, today 10:40".
- A buyer time window that has passed says so and offers a new time. This follows the clock and needs no write.
- In the drawer, a read may change both the evidence and the advice of the open deal. One line above the advice then says what happened, such as "Mira replied at 10:40. Advice updated." It says replied only when the source has `is_reply`. Otherwise it says wrote. The draft of the seller stays.
- New buyer activity may move a deal into Act now or Review from a state that asked for no action. The deal owner then gets one notice of kind `buyer_activity`. It is raised where the standing is stored, in `compose/dealstanding`.
- The notice rests on the activity the new standing cites. That activity must be buyer activity and current by its own time, so a backfilled mail raises nothing. The owner's seat decides what it may rest on.
- The `DedupeKey` is the deal and that activity. A second capture or a rewrite of the same mail raises nothing. The notice follows the setting of the owner for the `system` class. Leads do not raise it yet.

## The sentence under a deal

Home no longer asks a model for a sentence for each deal. The stored standing still supplies the facts, and the reader must have access to each source.
