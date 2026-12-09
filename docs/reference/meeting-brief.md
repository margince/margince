<!-- prose:plain -->
# The meeting brief

The brief is the file a user reads to get ready for one booked meeting, at
`GET /activities/{id}/meeting-brief`. It answers two questions in one read:
**what we know** about this meeting, in `sections`, and **what to do** in the
room, in `plan`.

## The three rules that always hold

These hold when all else changes. Each is stated in
`backend/internal/compose/meetingbrief/doc.go` and checked by the tests next to
it.

1. **Never stored.** `generated_at` is always the time of the read, and the
   records are read on every open. For 15 minutes the same prompt gets the
   model's same answer back, with no wait. The prompt carries the day, not the
   second, so two opens on one day can share one answer. A change to a record
   field the prompt carries changes the prompt.
2. **Every sentence is cited or dropped.** A sentence whose sources do not point
   to records the caller can open is dropped *whole*. It is never shown without
   a source. The rule lives in `internal/compose/claims` and is shared with the
   company and contact briefs.
3. **An empty section is not there**: a section with nothing to say is not shown. A
   reader never scans a header that turns out to hold nothing.

## What the caller sees is what the caller could open

The brief is built under the caller's own scope, from the same gated reads the
contact page serves. It can only describe records that caller could open; there
is no path with more rights.

A lead linked to the meeting is in the room as a contact is, under the caller's
lead grant and row scope (`backend/internal/compose/meetingbrief/leadattendees.go`).
The brief names the lead with their title and company, and cites the lead record.
Conversations filed under the lead count as the room's history. A lead has no
contact page, so no claims are read for a lead.

Where a grant keeps something out, the brief **says so** in `omitted` and does
not stay quiet. It names two sources today:

| `source` | What is missing |
|---|---|
| `deal_room` | What the buyer has been doing in the Deal Room. Without it, a brief reads as if the buyer of the deal has not acted at all. |
| `activity_history` | Conversations with this company that the caller may not read. The company arc is built from the rest. A short arc that does not say it is short reads as a company with not much activity. |

## The plan

`plan` is the part a rep acts on. Its fields, and what each is for:

| Field | What it answers |
|---|---|
| `meeting_type` | What kind of meeting this is, with how sure the code is. A request the buyer wrote, in a meeting nothing else classifies, makes it a discovery meeting. `unknown` is a real answer and becomes the first question. |
| `intent` | What the other side wants, quoted from what their side wrote. See "The buyer's request" below. |
| `objective` | The result to work for, plus a one-line note not to push for it too hard. |
| `opening` | The first thing to say. |
| `top_risk` | The one thing that can change the conversation, with what to say, what to show and what not to do. |
| `likely_asks` | What they are likely to ask us, each bound to something they said. Copies of one promise filed for several contacts become one promise that names them all, when they have the same kind, state and words and no two of them name different due days. An ask the brief writes from it names them all. An ask the model writes is shown every name, but nothing checks that it keeps them. The plan shows at most five asks, so a promise can still be left out. |
| `questions` | What to ask them, best first, at most three. With a stated request, the first two ask what the first part of the work is and who owns it. A gap in the record (no stated reason for the meeting, no decision route, no deal in a meeting about terms) becomes a question here. |
| `account_arc` | The few parts of the relationship that still count today. |

### Opening fast

`without_model=true` answers with the brief the records alone write, at the
speed of the reads, and `generated_by` says `deterministic`. The screen asks
for both at once, shows this one first, and puts the default answer in its
place once it comes.

### `readiness`

`plan.readiness` is `outline` or `prepared`. `prepared` means the plan has an
`intent` or an `objective`. It also carries at least one question or likely
ask. `outline` is a plan with no `intent` and no `objective`, or with nothing
to ask.

A client leads with the plan at `prepared`. At `outline` it keeps the cited
summary in front, because a plan that is not complete should not hide the
cited summary.

The code works out `readiness` after it checks the sources. A plan whose
`objective` was dropped for a source that does not point to a record is an
`outline`, even if it was complete before.

### The buyer's request

`intent` is read only from what the buyer's side wrote, in
`backend/internal/compose/meetingbrief/intent.go`. The buyer's side is a
contact in the meeting. It also takes in each colleague who works now at the
deal's company (`backend/internal/compose/meetingbrief/buyerside.go`). With no
company on the deal, the company of the lead contact counts. A
colleague of a contact from another company, someone who has left and a sending
system are not.

The request is an open priority or success criterion one of them named. Failing
that, it is the newest message one of them wrote, cut to their own first two
sentences. The author is matched by contact id, never by name. Only the 90 days
before the meeting count. Our own messages, a note from one of our colleagues, a calendar
invite and a reply to one never count.

A model may write the request in its own words. Every record it cites must be
a message the buyer's side wrote, or the record the code read the request
from. Otherwise the code's own `intent` stays. The model is shown each
message without its quoted thread. With a stated request, the plan drops the
question about what the meeting is for.

### A note with no known author

Each captured claim was read from one conversation. Someone on the buyer's side
may have written it (`readRoomClaims` in
`backend/internal/compose/meetingbrief/buyerside.go`). Only then may a line say
a contact said, asked, promised or objected to the claim, and it names that
writer. A promise of theirs still names the contacts it was filed for as the
ones who owe it (`debtor` in `claimfold.go`). Its writer may report another's
promise.

Any other claim may come from a colleague, a sending system or nobody on
record. Its line says the record notes it, for example
"The record notes that Ana Roth once objected to the cure period".

`Credit` in `backend/internal/compose/contactbrief/claimvoice.go` picks the
words for every such line in the sections and the plan. Both prompts read the
same mark as `stated_by` on each claim, and name no author for a claim without
it.

The contact brief and the task explanation follow the same rule.
`contactbrief.ReadInput` marks a claim with the contact who wrote its source,
whichever company they work at. The contact brief's fallback text
(`caresAboutLine`) always names the page's contact as the one the claim is
about. It tells the claim as their own words only when the contact id of the
writer is theirs. Any other writer, even one with the same name, is named only as who
reported it.

### A list the model answered is kept as written

A field the model left out comes back from the code's own plan. A list the
model answered is kept as written, with none of the code's entries added.

### Who wrote a chat message

The `intent` rests on who wrote each message. The activities module decides
that once for every screen, in `backend/internal/modules/activities/chatsender.go`.
Some chat channels store the sender as a member id with no contact. Then an
inbound one-to-one message is written by the one contact it is filed under,
when the reader may see that contact. A group chat, a second filed contact or
any party that is not our seat leaves the sender without a name.

## The coaching part

`plan.manager_coaching` is there only for a lead who reads the meeting of a
member of their team. Two questions decide it, in the same order
`notices.RaiseCoachNotice` asks them:

1. **May this seat coach at all?** `auth.RequireCoach`: a human (not an agent,
   not a Deal Room buyer) who holds `team_lead.create`. The seed gives it to
   `admin`, `management` and `manager`. A `rep` holds nothing on it; else a rep
   on a team would coach the rest of the team.
2. **Is there someone here to coach?** A live team shared with a colleague
   in the meeting. This goes through the team member seam the Worklist reads.
   A lead who is in the meeting is still allowed to coach. A lead in the meeting
   who coaches their rep through it is the normal case.

A caller who passes the first question but carries no user id fails the read.
It does not get a brief with no coaching.

When either answer is no, the call returns the rep's brief with no error,
because the caller asked for a brief and may have one. When the team member
check breaks, the read fails. A check that failed and answered "no coaching"
would look the same as a correct no.

**Coaching adds no new read.** A lead gets the brief they would get with no
coaching, under their own grants, row scope and baseline, with one more
object attached. `TestCoachingAddsAnObjectAndChangesNothingElse` reads twice as one
user, once with the team member seam wired and once without. It then goes over the
plan `struct` field by field, through Go `reflect`, and compares every field but
the coaching.

A lead and their rep do not see the same brief. Every part of this surface is
scoped to the caller. `readLastSpoke` keys the `since you last spoke` line on
the id of the reader. The history runs through the activity scope of the reader.
A lead scoped to the team reaches rows that a rep scoped to their own records
does not.

Two readers of one meeting get two briefs. Coaching adds a reading of the own
brief of the reader, attached over the complete plan. So the coaching cannot
describe a meeting that the plan under it does not support.

## How the sources are read

The code reads in two passes, because one query cannot both be fast over a
year and carry message bodies.

1. **Rank** (`history.go`). Up to 200 conversations over 12 months, as
   data about the messages: dates, subjects, thread keys.

   It is gated the way the contact history is. The find clause decides whether
   a row is visible. The clause on who a message goes to decides whether its
   content comes back. A row the caller
   may not read still counts. It keeps its date, adds no subject, and counts
   in what `activity_history` reports as missing.
2. **Pull text** (`excerpts.go`). The bodies of the top threads, with a limit
   of six threads, four messages each and 1200 signs per message.
   Gated on the stricter content clause.

Between the two passes, threads are merged (`threads.go`: a line of replies is one
conversation). They are then grouped into moments, split by silences longer
than 21 days (`arc.go`). Moments are ranked by the kind of signal, not by how
many messages they hold. An agreement ranks above every other signal, and each
signal counts once per moment. Five normal threads never score above the one
conversation where someone made a promise.

## One brief, two surfaces

The `prep_for_meeting` MCP tool serves this brief and does not build its own.
So an agent and the user it acts for read the same brief. The binding is
`internal/compose/meetingbriefseam.go`. It takes the service the server runs,
because the model lane is bound to that one. A second service would serve
agents the base shape with no model, while the contact page has model text.

Every record the plan cites counts against the agent's read budget, for the
same reason. The arc reaches a year of history that the sections never
name. If only the sections counted, the read with the most data would cost the
least.

## With no model

With no model lane set up, the whole brief is built by code with no model, in
the same shape. `generated_by`, on the brief and again on the plan, says which
wrote it. The two can be different: the plan can drop back to the base shape while
a model wrote the sections, and the other way too.
