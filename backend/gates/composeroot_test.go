// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H3

//go:build !integration

package gates

// A change in any module rebuilds compose and its tests. Keep feature code in subpackages.

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const composeRootDir = "internal/compose"

const (
	// Raised by 1 for the history-narrowing fleet worker, which binds each
	// workspace through this package's unexported job helpers. Raised by 1 for
	// main's managed corpus port, which wraps the unexported call runtime.
	// Raised by 1 production file for agentfor.go, the one seam that binds the
	// product acting for a named colleague, split out of the deal-owner seam.
	// Raised by 1 for the Zalo ingest and token renewal job args, which the
	// generated job kinds require in this package.
	// Raised by 1 for reportexactrange.go, which withholds a report number past the
	// exact range at every scan that puts report numbers on the wire.
	// Raised by 1 for the seat-bound deal reads a unit asks as its own user.
	// Raised by the files develop's import, analytics and release fixes added,
	// met with main's in the back-sync.
	// Raised by 1 for WhatsApp signup to bind the private state signer and nonce cookie.
	// Provider callbacks bind private Server state; shared engines live in subpackages.
	// Raised by 4 when the files that hold each composition's own state met
	// main's in the merge.
	// Reader greeting selection binds the scoped activity store to the installation database.
	// Raised by 1 for the seam that gives "Try again now" and "Cancel sending" the
	// delivery job insert path the staging seam already binds.
	// Mailbox suggestions and monthly revenue bind module readers and privacy in compose.
	// Raised for the readiness extractor: the readiness event kind, its check and its signal write.
	// Raised by 1 for the deal standing jobs, whose args types the job contract places here.
	// Raised by 1 for the Telegram poll waiting out a short outage without spending a try.
	// Raised by 3 for the Home deals read: its seam, rows, facts and consent batch bind private composition readers.
	// Raised by 2 for the morning email's Home deals: the deal lines and the send basis that holds them, which bind the unexported morning selection.
	// Raised by 1 for the wiring of the call outcome write, which binds private composition readers.
	// Raised by 1 for the Home leads seam, which binds the contacts store and the deal contact read.
	// Raised by 1 for the replay check of a lead an outcome archived, which binds the unexported replay probe.
	// Raised by 3 for Home's work-next list, its not-right gauge and their seam, which bind private composition readers.
	// Raised by 1 for the chat thread door, which binds the unit's own transaction and read allowance.
	// Raised by 2 for the Home sentence's rewrite job and the Home version read, which bind the unexported Home deals source.
	// Raised by 1 for the Home sentence catch-up schedule.
	// Raised by 1 for the hourly fold of the Home counter rows.
	// Raised by 1 for the colleagues a Home row names, split from the row builder.
	// Raised by 1 for the Check Meta app seam, which binds the stored app's sealed secret to the Graph check.
	// Raised by 1 for the replay target types, kept apart from the replay scope table so each file stays under the 500-line cap.
	// Raised by 1 for the leads a morning mail names, which its send basis holds.
	// Raised by 1 for the seam that binds the overruled-note read to the timeline.
	// Raised by 1 for the seam that reads the sender's booking link for the drafters' envelope.
	// Raised by 1 for the notice a mailbox owner gets when a thread check ran out of tries.
	// Raised by 2 for the personal Home runner and its certification case.
	// Raised by 1 for the seam that runs a holder's approved share inside the approval's transaction.
	// Raised by 1 for the file that names the records a handover left behind. Raised by 1 for the data task that merges a booked meeting's calendar copies.
	// Raised by 3 for the reader worker, model route and its recorded replay.
	// Raised by 1 each for the promise audience adapter, shared dispatch, and the data task that merges colleagues added in Google to a booked meeting. Raised by 1 for the file that corrects a company name in a task read from meeting notes.
	// Raised by 4 for the reader pass, its prompts, vote checks and certification adapter.
	// Raised by 1 for the shared Home and Worklist read of current tasks and deals.
	// Raised by 1 for the reviewed reply verdict repair. Raised by 1 for the mail certification route case.
	// Raised by 1 for the boot check of a unit's Home declaration. Raised by 1 for the read of the at-risk deals' stakeholder touches. Raised by 1 for the standing hide rule handlers. Raised by 1 for the reader's mail preference questions. Raised by 1 for the replay that tells how a certified Home run ended its correction. Raised by 1 for the writer notes of reply drafting, which bind the unexported model-path provider. Raised by 1 for the data task that empties title-only first names. Raised by 1 for the filing of the labels a chat hook chose.
	composeRootProductionFiles = 1_459
	// Raised by 2 files for the extension mail-file read cases and the purge
	// receipt cases, which drive this package's unexported seams. Raised by 1
	// production and 1 test file for the series-split fold and its cases.
	// Raised by 1 for the removed-unit list cases, which drive the unexported
	// Live List check and list export over a kind no unit declares. Raised by 1
	// test file for the data reset cases of an event the sweep orphaned. Raised by
	// 1 test file for the extension notice kind cases. Raised by 1 test file for
	// the unit tool coverage cases, which read the unexported tool coverage census.
	// Raised by 2 test files for the row scope cases of an owned extension kind.
	// They drive unexported readers of the kind.
	// Raised by 2 test files for the agent seam's id check and for the billing case.
	// That case drives the unexported finance billing adapter, so the finance
	// card and the company page withhold the same billing contacts. Raised by 1
	// test file for main's managed corpus port cases, met with develop's in the sync.
	// Raised by 2 test files for the seat-bound deal reads and the stored-object
	// count, whose cases drive the unexported seat and ledger wiring. Raised by 1
	// for the exact-range cases, which drive the unexported report scan.
	// Raised by 8 test files for the agent-for-a-colleague cases of the converted
	// jobs, which drive the unexported job and effect wiring.
	// Raised by 1 test file for the link suggestion tools an agent reads and
	// answers through, which read the unexported tool registry.
	// Raised by 2 production and 2 test files for the How it stands job and the
	// task explanation's certification case, which reuses the unexported contact
	// brief fixture.
	// Raised by 1 test file for the re-ingest vector reuse cases, which drive the
	// unexported knowledge ingest worker.
	// Raised by 1 test file for the shared snapshot cases, split from the
	// analytics share cases when t.Parallel took that file over its size.
	// Raised by 1 test file for the retention job's purge cases, which drive the
	// unexported job worker.
	// Raised by 1 for the deal owner hand-over cases.
	// Greeting and reader-language cases exercise private Server factories and wiring.
	// Raised by 1 for the job registry cases of the read-only period, which read
	// the unexported registry.
	// Raised by 1 for the meeting reminder pass's own test file.
	// Raised by 1 for the history file sweep cases, which drive the unexported reaper.
	// Mailbox, revenue, preview and calendar cases bind private composition readers.
	// Raised by 2 for the call request cases, which drive the unexported transcript reader.
	// Raised by 1 for the settlement pass case that drives the unexported settler on a call request.
	// Raised for the readiness extractor: the readiness event kind, its check and its signal write.
	// Raised by 2 for the Home deals row cases that drive the unexported rows builder.
	// Raised by 1 for the System health messaging cases, which call the
	// unexported capture summary.
	// Raised by 2 for the morning email Home deals cases, which drive the unexported selection and the mail worker.
	// Raised by 2 for the Home signal row cases and the advice identity cases, which drive the unexported row builder.
	// Raised by 1 for the Home System issues case of a messaging account, which
	// drives the unexported workspace health wiring.
	// Raised by 2 for the Home signal row cases and the advice identity cases, which drive the unexported row builder.
	// Raised by 1 for the cases of a transcript read under a project, which drive the unexported worker.
	// Raised by 2 for the chat thread door cases that drive the unexported unit core and its transaction.
	// Raised by 1 for the Home day-version HTTP tests.
	// Raised by 1 for the first-write readiness case, which drives the unexported recordReadinessSignal.
	// Raised by 1 for the morning mail case of a decision that expires later, which drives the unexported morningWork.
	// Raised by 1 for the boot check of the chat hook reasons (chathooks_preflight_test.go).
	// Raised by 1 for the reader-language cases of the sales assessment, which drive the unexported service.
	// Raised by 1 for the cases of the notification centre's copy and the chat hand-off's holder authority.
	// Raised by 1 for the cases of a lead that changes between the morning mail's words and its send.
	// Raised by 2 for the departed member's stand-in cases, which drive the unexported thread decision, and the stand-in scope, agent and retirement cases.
	// Raised by 1 for the overruled-note cases, which drive the verdict pass and the timeline lists.
	// Raised by 1 for the cases of the invented-link refusal on every drafting surface, which drive the unexported reply drafter.
	// Raised by 2 for the retry schedule and failure-cause cases of the thread check.
	// Raised by 1 for the personal Home replay.
	// Raised by 2 for the mail share cases: the ask, the answer, and the evidence an approval stands on.
	// Raised by 1 for the handover cases: the ended deal label, the named leftovers and the removal that follows.
	// Raised by 2 for the Home certification case and the Home review's cost budget.
	// Raised by 3 for the capture replay, route and revision integration cases.
	// Raised by 2 for the overnight writer and its direct and approved evidence checks.
	// Raised by 2 for the overnight query bound and the conversation across deal and mail stores.
	// Raised by 2 for the follow-up task that names its mail and the promise audience integration test.
	// Raised by 2 for dispatch and queue polling. Raised by 1 each for the deal name template cases and the held-thread batch's unreached keys. Raised by 1 for the integration cases of that correction. Raised by 1 for the closing-mail case, which needs the shared mailbox fixture of this package. Raised by 1 for the colleague test lead integration cases.
	// Raised by 2 for the reader history and live dispatch checks. Raised by 2 for delivery and refusal regression tests.
	// Raised by 1 for the demo Home writer and its reader, version and correction checks.
	// Raised by 1 for the narrowed classification review cases.
	// Raised by 1 for the upgrade that copies the Default decision model to Premium.
	// Raised by 2 for the reply re-classification of reviewed mail. Raised by 1 for the mail route case tests. Raised by 1 for the check that the deal topic answer schema stored for overrides matches the one sent.
	// Raised by 1 for the cases of the Home boot check. Raised by 1 for the stakeholder-mail cases of the stalled rule. Raised by 3 for mail worker, replay and certification tests. Raised by 1 for the cases of those notes, which drive the unexported provider. Raised by 2 for the title name task and hidden mail across thread merges. Raised by 1 for the route tests of the reviewed deal re-run. Raised by 1 for the chat label filing test. Raised by 1 for the check that each Home case rules only on facts the model is sent. Raised by 1 for the self-made sign-in client ceiling case. Raised by 1 for the client ceiling test file.
	composeRootTestFiles = 1_981
	// Earlier raises below give production and test lines for private compose code.
	// Shared figure floor (+107) and attention zone lookup import (+1).
	// Two capture certification paths (+249, +62), health footer (+58 tests).
	// Timed-out drain resets (+29 tests) and extension mail purge receipts (+72 tests).
	// Approvals adapter and call confirmation (+30, +21), team request mail worker (+191 tests).
	// Booking length card and fixtures (+2, +52), series split fold and repair (+140, +269).
	// Refold worker with an open transaction (+43 tests).
	// Team request and paused link title (+7), two-link mail worker (+64 tests).
	// Stage evidence prompt for a requested document (+2).
	// Route field errors and verb shapes (+7, +106), company webhook and preview keys (+9, +17).
	// Removed extension lists, export and failing report directory (+30, +363).
	// Raised by 12 production and 73 test lines for the reading refusal that
	// names its cause per question. Its cases drive the unexported document
	// extractor and transcript proposer.
	// Raised by 49 test lines for the gate that keeps an agent's offered text from
	// naming a tool it is not offered. It drives the unexported scheduled catalog.
	// Raised by 64 test lines for the offer draft cases that read the tax from the
	// sheet. They drive the unexported offer drafter and its staged line.
	// Raised by 244 test lines for the data reset cases of an event the sweep
	// orphaned, which drive the unexported reset handlers.
	// Raised by 21 test lines when main's root compose cases met develop's in the
	// back-sync; each side stayed under its own ceiling.
	// Raised by 10 production lines when develop's rate sheet removal and main's
	// call log met in the back-sync; develop's own ceiling already covers them.
	// Raised by 68 production and 96 test lines for path ids in extension routes
	// and the mail hooks in the extension inventory. They extend the unexported
	// route argument reader and inventory builder, and their cases drive them.
	// Raised by 9 test lines when the back-sync met develop's extension route cases.
	// Raised by 6 production lines for the signals and initiatives carriers
	// every contact merge door is wired with. Raised by 6 test lines for the
	// seat without an introduction grant that the preview refusal case needs.
	// Raised by 110 production and 297 test lines, and 3 test files, when main's
	// Anthropic setup met develop's cases in the back-sync.
	// Raised by 60 production and 65 test lines for the record kind index checks
	// and the History type check. They extend VerifyRecordKinds and the
	// unexported History query, and their cases drive the History query plan.
	// Raised by 14 production and 42 test lines, and 1 test file, for main's
	// signal evidence and correction cases, met in the back-sync.
	// Raised by 240 production and 260 test lines for the extension card's setup
	// state and the schedule book's time zone. Both drive the unexported
	// inventory handler, schedule book and catch-up schedule.
	// Raised by 79 production lines for the WhatsApp ingest args, its server option and
	// the raw subjects a polled Telegram update records.
	// Raised by 61 production and 2 test lines for the history-narrowing fleet
	// worker.
	// Raised by 76 production and 459 test lines for the row scope of an owned
	// extension kind and its cases. They drive the unexported report runner,
	// History query, boot owner check and filter preview handler.
	// Raised by 63 production and 31 test lines when main's managed corpus port
	// and its cases met develop in the sync. The port wraps the unexported call runtime.
	// Raised by 44 production and 99 test lines for the agent-for-a-colleague
	// seam, the finance card's hidden billing count and their cases.
	// Raised by 94 production lines for the Zalo ingest and token renewal job args.
	// Raised by 101 production and 118 test lines for the exact-range withholding
	// of report numbers and the call-flow certification, and their cases.
	// Raised by 23 production and 11 test lines for the date-only precision a
	// company route and a quiet reason carry, and their cases.
	// Raised by 259 production and 267 test lines for the seat-bound deal reads
	// and the stored-object ledger wiring, and the cases that drive them.
	// Raised by 14 production and 14 test lines for the date-only precision the
	// close silence and the customer-progress reads carry, and their case.
	// Raised by 1 production line for the retain policy of a link suggestion's
	// colleague in the member reference registry.
	// Raised by 153 production and 829 test lines for the jobs that run as an agent
	// for a named colleague, and their cases.
	// Raised by 1 production and 27 test lines for main's unread mail notice
	// and its cases, met with develop's in the sync.
	// Raised by 64 production lines and 1 test line when develop's chat
	// clarification ask met the sync; develop's own ceiling already covers them.
	// Raised by 2 production and 27 test lines for the unread mail period on the
	// owner's connection row, mapped and checked in the unexported connection wire.
	// Raised by 44 test lines for the contact page reads the plan reuse census
	// drives through its unexported statement recorder and partial index check.
	// Raised by 1 production line when main's forecast scope label met develop
	// in the sync.
	// Raised by 231 production and 190 test lines. They hold
	// the How it stands job and its page case, and the task explanation's
	// certification case and its test. The job needs the unexported job
	// context; the cases drive the contact page.
	// Raised by develop's import, analytics and release fixes met with main's.
	// Raised by 1 production line for the notices handlers' mail delivery, set on
	// the unexported server options.
	// Raised by 9 production lines for the task tail, which pairs each task
	// with its own row's position after a reply task is dropped.
	// Raised by 2 production lines for the directed-instruction check on a moved
	// message. Raised by 51 for the report restore stub, the stage charts'
	// live-pipeline check and the own-records group floor.
	// Raised by 8 production lines for the per-kind database connection limit
	// met with the retention job's two purge functions.
	// Raised by 6 production lines for the Outlook mail connector builder, which
	// the history folder case drives with a fake Graph API.
	// Raised by 151 for the WhatsApp Embedded Signup start and callback, which
	// bind the unexported state signer, nonce cookie and grantor check.
	// Raised by 4 for the meeting plan case naming who wrote each claim's source.
	// Raised by 10 for main's Telegram poll worker, whose batch transaction
	// records the business links compose/telegramlinks recovers before it opens.
	// Raised by 30 for develop's contact brief case naming who wrote each claim's
	// source, through the unexported fixture author.
	// Raised by 6 for that case carrying the writer's contact id beside the name.
	// Raised by 17 for the Zalo client the channel surface now wires. The rest is
	// the Meta and Zalo fakes the channel tests swap in, which need its handlers.
	// Raised by 3 for the logged activity's deal choice keeping only deals the
	// caller may file on.
	// Raised by 4 for the capture deal candidates subpackage: its imports and keyed literals.
	// Raised by 11 for the deal owner hand-over of a deal's open system tasks and
	// the nightly check's repair of one it missed.
	// Raised by 5 for the poll time the Telegram poll worker records.
	// Raised by 38 for the approval sight check over a page of decided plans.
	// It reads each record type once for the page, not once per plan.
	// Raised by 167 production lines when the state each composition owns met
	// main's in the merge.
	// Raised by 16 for the VAT enqueue a store built before WithVatChecking
	// resolves when a number lands.
	// Raised by 3 production lines measured when main's newest commits met this
	// tree in the merge.
	// Raised by 23 for the mail worker's branch that sends a guest booking's
	// notice alone; the notice writer itself lives in compose/bookingnotice.
	// Raised by 39 for the meeting delivery wake's job kind, worker and enqueue,
	// which jobkinds_gen can only declare in this package. Its consumer is
	// compose/meetingwake.
	// Raised by 27 where the disconnect retry's job and the chat reader
	// handover, which both add wiring here, first meet.
	// Raised by 13 for the frozen forecast deal's withheld money and the account
	// coverage population, which both read the deal field masks.
	// Raised by 27 for the take-over refusal's reasons, which read the source
	// mail beside the extractor rule.
	// Raised by 20 for the history file import's wiring: its handler seam and generated stubs.
	// Greeting selection and earlier-turn payloads bind the private drafting seams.
	// Raised by 1 for the server wrapping its routes in the Zalo domain file
	// it answers at the host root.
	// Raised by 1 for the shared mailbox file import's upload ceiling.
	// Raised by 5 for the deal status seam handing the committee's coverage
	// risks to the verdict driver beside its seats.
	// Raised by 65 for the seam behind "Try again now" and "Cancel sending".
	// The opening reader binds saved choices and validation names to the private draft seams.
	// Raised by 10 for "Try again now" queueing a fresh attempt when a delivery's job is gone.
	// Raised by 9 for the mail pre-flight the integration lane drives a reopened draft's mailbox through.
	// Raised by 7 for the business account reply's recheck before the wire, beside its resolve.
	// Raised by 15 for the capture pause a lapsed license's read-only period lets run.
	// Raised by 11 for the history requests binding their mailbox once before validation, estimate and start.
	// Raised by 11 for the finance seam carrying a unit's vendor outage onto the
	// connector outage, beside the unit adapter it wraps.
	// Raised by 13 for the meeting reminder pass settling a refused send without a
	// fault, beside the reminder loop it serves.
	// Raised by 2 for the history file upload declaring its keys in the ledger.
	// Raised by 16 for the WhatsApp edge marking a reply Meta reports it could not deliver.
	// Mailbox, revenue, preview and calendar cases bind private composition readers.
	// Raised by 14 for the deal status wiring Home's deal moves share with the Home read bench.
	// Raised by 33 for the deal advice test seams.
	// They bind the Home deal moves, the slipping list and the accept-time
	// check to the real wiring.
	// Raised by 16 for the proposer that files a buyer's ask from a call.
	// Raised by 19 for the settlement pass reading a call's ask as the lead of its evidence.
	// Raised for the readiness extractor: the readiness event kind, its check and its signal write.
	// Raised by 183 for the deal standing jobs, whose args types and workers the job contract places here.
	// Raised by 49 for the Telegram poll waiting out a short outage without spending a try.
	// Raised by 8 for the sealed settings queueing a replaced credential in the
	// write that stops naming it.
	// Raised by 696 for the Home deals read, whose seam and row builder bind private composition readers.
	// Raised by 34 for the System health messaging source, its concern kinds and
	// the Open Messaging accounts destination.
	// Raised by 387 production lines for the morning email's Home deals, which extend the unexported morning selection, view and send basis.
	// Raised by 142 for the call outcome write's wiring, the one-deal read of the Home row seam and the task that row cites.
	// Raised by 92 for the Home leads seam, which binds the contacts store and the deal contact read.
	// Raised by 22 for the board rows read, which builds Home rows for the deals a board shows.
	// Raised by 78 for the replay check of a lead an outcome archived, which binds the unexported replay probe.
	// Raised by 392 for Home's work-next list and the not-right gauge.
	// Raised by 24 for the transcript reading that leaves a project link to a human, inside the reader itself.
	// Raised by 41 for the softer-signal checks of readiness: buyer, machine sender and one deal.
	// Raised by 1 for the contract import that names the closed lead statuses in the replay check.
	// Raised by 95 production lines for the chat thread door, its runtime binding and its first-page read accounting.
	// Raised by 166 for the Home sentence's rewrite and catch-up jobs and the Home version read.
	// Raised by 107 for the Home sentence jobs, the shared model-call floor and the Home version read.
	// Raised by 90 for the hourly fold of the Home counter rows.
	// Raised by 76 for the Home day-version fence twins and the pool-exempt fold, met in the rebase.
	// Raised by 3 for the buyer's main number on the Home deal row.
	// Raised by 50 for whose deal a Home row is and the newest exchange its waiting sentence reads.
	// Raised by 21 for the day-version and zone reads of the Home deal rows (homedealsseam.go).
	// Raised by 34 for the reply context pin and the sight check of a subject-less activity.
	// Raised by 45 for the Check Meta app seam and its wiring.
	// Raised by 6 for the one seat the deal standing and Home sentence jobs share (DealStandingSeat).
	// Raised by 20 for the claim scope the two contact creates share, read where the key is claimed.
	// Raised by 5 for the chat hook seam: its wiring in capture.go and its boot check.
	// Raised by 81 for the centre copy's subject-first heads and the hand-off's holder authority.
	// Raised by 5 for the assessment taking the language its facts were built in.
	// Raised by 2 for handing the goal-year settings store to the reporting service and registering its entry.
	// Raised by 23 for the leads block of the morning mail, which reads Home's lead rows and counts those it leaves out.
	// Raised by 21 for the second list of the Home sentence catch-up, the readers who could open nothing.
	// Raised by 2 for a focused reading that keeps only focus messages it shows.
	// Raised by 3 for the compose lines both sides add together.
	// Raised by 57 for the leads a morning mail names, which its send basis holds.
	// Raised by 68 for a stand-in's decision for a departed member, its audit row and its retirement repoint.
	// Raised by 15 for the seam that binds the overruled-note read to the timeline.
	// Raised by 3 for the shown state handed to the Home sort and the colleague touch that skips a buyer's message.
	// Raised by 3 for the recap hooks handed to the chat pull and the channel filer.
	// Raised by 92 for the seam that reads the sender's booking link, and the reply drafter's supplied links.
	// Raised by 19 for the two helpers that keep a thread decision under the complexity limits.
	// Raised by 148 for the notice a mailbox owner gets when a thread check ran out of tries.
	// Raised by 6 for the draft calendar that reads the stored grant when none is configured.
	// Raised by 3 for the compose lines both sides of this sync add together.
	// Raised by 7 for the settlement refusal that names the verdicts still open to a retry.
	// Raised by 35 for the question and suggested company a company question's mail line names.
	// Raised by 172 for the personal Home runner and its certification case.
	// Raised by 29 for the seam that runs a holder's approved share inside the approval's transaction.
	// Raised by 4 for the retention kinds that wait on no pause.
	// Raised by 48 for the replay filter that names the handover's records again and the cap after it.
	// Raised by 13 for the header and imports of the handover's stayed-record file and its route.
	// Raised by 19 to check records opened by the Home reviewer and drop a superseded first choice.
	// Raised by 8 for the field masks on lead and deal names in Home milestones.
	// Raised by 3 for the shared lead review reader on HTTP and agent surfaces.
	// Raised by 1 so the Home day-version fold carries the access counter.
	// Raised by 6 for the held-conversation answers on the task seam and the question's close in the thread-audience decision.
	// Raised by 192 for the data task that merges a booked meeting's calendar copies and the fold seam that serves it.
	// Raised by 25 for independent daily mail retention and the outcome of a superseded Home review.
	// Reader scheduling and the two stages measured by the mail case.
	// Raised by 31 for the chat hook rows of the extension inventory.
	// Raised by 7 for the overnight writer and its direct and approved evidence checks.
	// Raised by 25 for projecting live task permissions onto Home and attention rows and by 1 for the approval sign-off.
	// Raised by 40 for the follow-up task that names its mail and the read that tells a promise owed outside the company from one between colleagues.
	// Raised by 153 for the data task that merges colleagues added in Google to a booked meeting. Raised by 117 for the held-thread batch decision, its handler and its partial answer. Raised by 21 for the booked-copy fold that rechecks the copy under the pair locks and the data task's paging by original.
	// Raised by 14 to connect the signed-in reader to the Home scheduler. Raised by 399 for the stored-names block and the company-name correction of a task read from meeting notes. Raised by 21 for the daily sweep step that closes colleague test leads and the data task's rule. Raised by 29 for review outcomes and the refresh limit response. Raised by 9 to carry sender authentication and detect truncated deal evidence.
	// Raised by 962 for the private mail worker, model adapters, date task and certification cases.
	// Raised by 7 so a promise the claim writer cannot ground is refused, not the whole pass failed.
	// Raised by 9 for Home delivery checks and task settlement. Raised by 40 for the shared Home and Worklist read of current tasks and deals.
	// Raised by 24 for the narrowed classification review request.
	// Raised by 47 so the mail certification case reads a fixture through the stored-mail projection and a signature phone link no longer withholds a message.
	// Raised by 29 to carry the Premium decision model and each task's decision tier on the routing wire.
	// Raised by 250 for the reply re-classification of reviewed mail. Raised by 107 for the mail chain run in certification. Raised by 15 for the deal topic site name, the boot call that registers a unit's site overrides and the override in the digest. Raised by 11 to skip a hidden thread. Raised by 9 for the repair queue and current reply checks. Raised by 23 so the mail fixture can state a recorded direction and an unknown role, and a failed decision call voids a route run. Raised by 36 for mail review questions and the check for a shared request.
	// Raised by 55 for the Home boot check, which validates each unit's Home before serving. Raised by 52 to recheck saved Home priorities against current work and the reader. Raised by 6 to mail the reminder of a waiting lead and count first replies from the arrival. Raised by 65 for the stakeholder touch that keeps a deal off the quiet and stalled lists. Raised by 24 to log Home checks and keep advice after a failed correction. Raised by 60 for the standing hide rule handlers and the rule owner reference. Raised by 143 for the reader's mail preference questions. Raised by 152 for the import lines of the per-tag contract packages. Raised by 189 for the strict-lint extractions in the functions those imports touched. Raised by 28 for saved mail rules that count on partial mail and count together or not at all. Raised by 63 for the Home correction replay and the production draft in certified Home runs. Raised by 4 for a retirement check on a column that names several members. Raised by 23 for the site override rows of the extension inventory. Raised by 71 for the writer notes of reply drafting. Raised by 9 to record the instruction layers a mail decision ran under. Raised by 61 for the data task that empties title-only first names. Raised by 33 for the filing of the labels a chat hook chose. Raised by 115 to stage and preview the owner's amount and stage cards from a reviewed deal re-run. Raised by 66 for the Home cases in the shape the fact reader sends and the probe lane's capture settings. Raised by 10 for Home refresh, promise and request checks. Raised by 1 to read the live win chance of a Home deal no review covers. Raised by 3 to bind Home spend to its reader and retain it on retirement. Raised by 25 so the waiting-handoff list asks the individual-performance floor and the export asks the audit-log grant. Raised by 11 to queue expired status lines and revisit overdue deals. Raised by 83 for the notes a rewrite takes, the mark on a decision made under earlier notes, and the price of a reply re-run.
	// Bind the comparison worker, endpoint tasks, settings, room delivery and PDF filing. Raised by 47 to reserve a send's allowance before it runs and to enforce declared list caps. Raised by 1 to settle a REST send with the tally its handler wrote. Raised by 10 to quote the source on a Home deal row.
	composeRootProductionLines = 242_908
	// Raised by 71 for the handover list of the records that stayed and the reason each one gives.
	// Raised by 18 test lines for the link suggestion tool cases.
	// Raised by 2 test lines for the actor census waivers of the two jobs that
	// bind their colleague inside a method.
	// Raised by 48 test lines for main's gate that keeps an agent's offered text
	// from naming a tool it is not offered.
	// Raised by 37 test lines for main's unread mail period and contact page
	// census cases, met with develop's in the sync.
	// Raised by 1 test line when main's forecast scope label case met develop
	// in the sync.
	// Raised by 11 test lines for develop's shared-calendar meeting party cases.
	// Raised by 5 test lines for the full seat a take test now binds.
	// Raised by 64 test lines for the offer draft cases that read the tax from the
	// sheet. They drive the unexported offer drafter and its staged line.
	// Raised by 197 test lines for the re-ingest vector reuse cases, which drive
	// the unexported knowledge ingest worker and its embedder fixture.
	// Raised by 3 test lines for the generated Prefer parameter the unwired
	// transcript read now takes.
	// Raised by 1 test line for the second staged approval in the site-read
	// finish case, which checks a repeated id keeps its first place.
	// Raised by 21 test lines for the case that reads a timeline entry's request
	// state into the deal status input, which is unexported.
	// Raised by 58 test lines for the crawl's unexported rank order under a
	// sitemap nudge and the debug probe's refusal of an http vendor host.
	// Raised by 24 test lines for the document copy's PDF text for open models,
	// which drives unexported compose code.
	// Raised by 14 for the Messenger linked-record cases, which drive the
	// unexported dispatch wiring.
	// Raised by 38 for seeds copied past the waiting and task caps, each with
	// its census, which replace writing every row through the writers.
	// Raised by 1 for the decisions test's check that its census stops at depth.
	// Raised by 1 for the line develop and main added together in the meeting
	// task sync.
	// Raised by 6 test lines for the company list's status_any entry in the MCP
	// path census, which reads the unexported route table.
	// Raised by 11 test lines for the task tail's position case, which drives
	// the unexported pairing.
	// Raised by 152 for the own-records floor, restore grant and archived-pipeline
	// stage chart case, which drive the unexported analytics run and evaluator.
	// Raised by 50 for the extension job pause case and the related deals gate
	// cases, which drive the unexported job worker and the contact handlers.
	// Raised by 26 for the WhatsApp signup's missing-vault case, which drives the unexported Server fields.
	// Raised by 55 for develop's contact brief case on a note no contact wrote,
	// which reuses the unexported relationship fixture.
	// Raised by 1 test line measured when that case met main in the sync.
	// Raised by 385 test lines for the deal owner hand-over cases, which drive
	// the unexported nightly check, the overnight sweep and the decision seam.
	// Raised by 69 test lines for the poll-time cases, which drive the
	// unexported Telegram poll worker.
	// Raised by 101 test lines for the decided-plan page cost and the win-chance
	// generic-plan cases. They drive the unexported sight check and evidence read.
	// Raised by 7 test lines for the site-read case with no AI model, which
	// drives the unexported crawl diagnosis.
	// Raised by 3 test lines for the shared snapshot reader masked on the
	// currency alone, which reuses the unexported forecast fixture.
	// Raised by the per-test state and t.Parallel lines that let every root
	// compose test run in parallel, met with main's in the merge.
	// Raised by 73 for the late VAT binding cases and the composed-kind posture
	// case, which drive the unexported store queues and job registry.
	// Raised by 2 for develop's two root tests that now run in parallel too.
	// Raised by 29 test lines for the original store's request binding case,
	// which drives the unexported middleware. Raised by 14 test lines for the
	// CanReadAs and CanWriteAs cases on a delivery, which mint the unexported
	// call runtime. Raised by 6 test lines for the seat-bound delivery's
	// CanRead refusal, which mints the unexported call runtime. Raised by 79
	// for the classify cases of a call that keeps failing, which drive the
	// unexported pass and its scripted brain. Raised by 1 for the folder entry
	// the import-at-connect test compares. Raised by 19 test lines for the
	// standing line check on an archived activity, which drives the unexported
	// job worker. Raised by 113 for a Telegram bot's first poll and a token
	// replaced mid-poll, which drive the unexported poll worker and its fake Bot API.
	// Raised by 42 for the guest booking notice's mail case, which drives the
	// unexported notification mail worker. Raised by 6 for the extension
	// registration cases that now pass when one process repeats them.
	// Raised by 10 test lines for the account coverage case under a masked
	// company reference, which drives the unexported coverage read.
	// Raised by 3 for two branches that each fit under the ceiling and meet
	// above it when merged. Raised by 25 for the may-be-done case of a promise
	// a colleague took over, which drives the unexported take-over handler.
	// Raised by 54 for the take-over refusal that names why the mail is not
	// read, which drives the unexported take-over handler and refusal.
	// Real reader-cache and greeting cases exercise the private composition.
	// Saved greeting choices are checked against the sender’s own private mail.
	// Raised by 9 for the business reply recheck's cases in the resolver's translation table.
	// Raised by 55 for the job registry cases of the read-only period.
	// Raised by 27 test lines for the vendor outage case, which opens the
	// unexported finance adapter on all four reads.
	// Raised by 52 test lines for the reminder fault cases, which drive the
	// unexported reminder pass helper.
	// Raised by 10 for the history file kind's owning-row case in the stored-object sweep test.
	// Raised by 69 for the history file sweep cases, which drive the unexported reaper.
	// Mailbox, revenue, preview and calendar cases bind private composition readers.
	// Raised by 204 test lines for the same call request cases.
	// Raised by 91 for the same settlement pass case.
	// Raised by 88 for the call request cases: no counterparty_email on the call, another contact's mail, a reviewed call.
	// Raised for the readiness extractor: the readiness event kind, its check and its signal write.
	// Raised by 2 for the deal standing sweep kinds in the attempt-cap check.
	// Raised by 50 for the Telegram poll waiting out a short outage without spending a try.
	// Raised by 67 for the Home deals row cases.
	// Raised by 51 for the System issues case: a seller keeps their own mailbox issue, only job health sees the rest.
	// Raised by 60 for the workspace cases: a colleague's and a shared mailbox, and a colleague's booking page.
	// Raised by 21 for the colleague AI run that reaches job health without its subject.
	// Raised by 64 for the System health messaging cases.
	// Raised by 345 test lines for the morning email Home deals cases, which drive that same private wiring.
	// Raised by 310 for the Home signal row cases and the advice identity cases.
	// Raised by 68 for the Home System issues case of a messaging account.
	// Raised by 283 for the same transcript reading under a project.
	// Raised by 340 for the softer-signal cases: the contract-terms and procurement kinds and the buyer, forward, machine and two-deal checks of readiness.
	// Raised by 36 for the WhatsApp case whose work is discarded before it reads as failed.
	// Raised by 144 for the German Home cases: the morning mail and work-next copy in German.
	// Raised by 179 test lines for the chat thread door cases, which drive the unexported unit core.
	// Raised by 23 for the case that holds the transcript copy to the Vietnamese word for a task.
	// Raised by 52 for the out-of-office reply cases: a forged and a read-only seat move nothing.
	// Raised by 94 for the out-of-office cases: a forged reply, a read-only seat and a version conflict.
	// Raised by 183 for the out-of-office cases: a forged reply, a stale one, a shared mailbox and a refused move.
	// Raised by 94 for the Home day-version tests: concurrent writers, a narrowed role and an expiring grant.
	// Raised by 4 for the reply case's send time, met in the rebase.
	// Raised by 66 for the first-write case of a readiness message already filed on two open deals.
	// Raised by 45 for the withheld deal owner and the waiting sentence's newest exchange.
	// Raised by 5 for the Home messaging issue that names its channel and opens the account row.
	// Raised by 141 for the REST door cases of the reply tier and the reply approval preview, which drive the unexported gate and preview reader.
	// Raised by 2 for the System health case of a WhatsApp token that ends soon.
	// Raised by 27 for the morning mail case of a decision that expires later, which drives the unexported morningWork.
	// Raised by 19 for the forecast-call case that keeps its two days inside the call's quarter.
	// Raised by 5 for the reporting cost reads that pay the installation proof on their own pool.
	// Raised by 154 for the shared contact create scope's cases, which drive the unexported claim.
	// Raised by 70 for the owner and colleague cases of a refused number's seat on Home, which drive the attention wiring.
	// Raised by 21 test lines for the boot check of the chat hook reasons.
	// Raised by 123 for the cases of the centre copy's heads and the hand-off's holder authority.
	// Raised by 35 for a replay with an invitation, a human reply and an imported reminder through legacyThread.
	// Raised by 131 for the reader-language cases of the sales assessment.
	// Raised by 40 for the morning mail cases of due leads, a failed leads section and seven leads.
	// Raised by 38 for a focused reading whose only focus is an empty notice, and a reminder rendered as sent.
	// Raised by 174 for the cases of a lead that changes between the morning mail's words and its send.
	// Raised by 22 for a buyer's mail or message a colleague logged, which is no colleague touch on Home.
	// Raised by 468 for the stand-in cases of a departed member's held mail and the cases that trip each arm of the stand-in rule alone.
	// Raised by 226 for the stand-in scope, agent and retirement cases.
	// Raised by 152 for the overruled-note cases, which drive the verdict pass and the timeline lists.
	// Raised by 135 for the invented-link cases of the reply drafter and the per-surface refusal census.
	// Raised by 308 for the retry schedule and failure-cause cases of the thread check.
	// Raised by 9 for the task counts read through the windows the Worklist reads.
	// Raised by 30 for the case of a settlement quote taken from a later message.
	// Raised by 24 for the mail case of a company question with and without a visible sender.
	// Raised by 103 for the personal Home runner and its certification case.
	// Raised by 22 to cover the same-language card and permission checks.
	// Raised by 13 for the case of a draft calendar read without a configured calendar.
	// Raised by 607 for the mail share cases: the ask, the answer, and the evidence an approval stands on.
	// Raised by 53 for the mail share cases on an archived email and an archived named record.
	// Raised by 31 for the retention kinds that run under a full lock.
	// Raised by 166 for the handover cases: the ended deal label, the named leftovers and the removal that follows.
	// Raised by 74 for the replay, cap and unreadable-record cases of the handover list.
	// Raised by 10 for reuse and rejection of saved Home reads.
	// Raised by 260 for the Home certification case, its answer keys and the Home review's cost budget.
	// Raised by 6 for the census line that leaves a retired task source to its own repair test.
	// Raised by 24 to exercise sender checks and retention against the same mail.
	// Reader permissions, revision races and offline routing comparisons.
	// Raised by 28 for the chat hook case of the extension inventory.
	// Raised by 153 for the overnight writer and its direct and approved evidence checks.
	// Raised by 265 for review freshness, overnight read costs and send concurrency across stores.
	// Raised by 241 test lines for the follow-up task that names its mail, the promise audience cases and the source-line label.
	// Raised by 196 for queue, idle and recovery tests. Raised by 109 for the deal name template cases. Raised by 96 for the held-thread batch cases. Raised by 251 for the cases of that correction. Raised by 99 for the closing-mail case on the badge, the follow-up lane and Contact 360. Raised by 101 for the delivery, edit, reassignment and Undo cases of the follow-up. Raised by 241 for the colleague test lead integration cases and the report exclusion case. Raised by 70 for the refresh response and confirmed replies on a shared offer. Raised by 47 to test buyer evidence, receipts and expired dates through the verdict pass. Raised by 10 for the buyer-mail citation in the two receipt-source tests.
	// Raised by 985 for the reader, delivery and concurrent privacy checks.
	// Raised by 235 for delivery and refusal regression tests.
	// Raised by 225 for the demo Home writer and its reader, version and correction checks.
	// Raised by 123 for the narrowed classification review cases. Raised by 13 for the signature phone link test.
	// Raised by 105 for the decision tier fields of the routing round trip and mail's review tier in the watcher. It also carries the Default to Premium model upgrade.
	// Raised by 357 for the reply re-classification of reviewed mail. Raised by 94 for the mail route tests. Raised by 53 for the checks on the stored deal topic answer schema and on the digest following an override. Raised by 31 for repair visibility, queue and citation tests. Raised by 14 for the route test of a failed decision call. Raised by 13 to verify a review request survives a second question.
	// Raised by 50 for the cases of the Home boot check. Raised by 87 for the stakeholder-mail cases and the synced-source fixtures of calls and notes logged ahead. Raised by 106 to test Home corrections, allowances and publication. Raised by 591 for mail worker, replay and certification tests. Raised by 182 for the import lines of the per-tag contract packages. Raised by 128 test lines for those mail rule cases, which drive the unexported mail assessment. Raised by 45 for the Home correction outcome cases. Raised by 26 for the site override cases of the extension inventory. Raised by 101 for the cases of those notes. Raised by 14 for the test of the stored mail decision layers. Raised by 873 for the title name task, hidden and protected mail across thread merges, and the employment repair with the workspace list. Raised by 119 for the route tests of the reviewed deal re-run. Raised by 74 for the chat label filing test. Raised by 183 for the cases of those amount and stage cards. Raised by 139 for the check that each Home case rules only on facts the model is sent. Raised by 17 to refuse a privacy case with a work review. Raised by 13 to check that a Home row serves whether its sentence states an absence. Raised by 84 for Home evidence replay and promise attribution.
	// Raised by 73 for carried, mixed and over-budget proofs and the Home runner across midnight with unchanged, missing and changed lead records. Raised by 62 for helpers moved out of production files and the fake site the site-read tests crawl. Raised by 92 for the client ceiling, kept-mail verdict and handoff floor cases. Raised by 20 to check review of an unchanged overdue deal. Raised by 326 test lines for the cases of those notes, that mark and price, and the refresh while hidden mail waits.
	// Exercise channel replay, retained mail and draft permissions through the wired server. Raised by 40 for the test that a send without allowance never reaches its handler. Raised by 17 for the test that a send that changed nothing is not charged. Raised by 42 for the cases of that quote. Raised by 5 to count statements after a periodic recheck.
	composeRootTestLines = 380_055
)

// A read under these floors stopped early or read the wrong place, and would
// pass every ceiling. They sit near 90% of the package; lower them with the
// ceilings when code moves out.
const (
	composeRootFloorFiles = 2960
	composeRootFloorLines = 530_000
)

// composeRootGenerated grows with the contract, not with hand-written code, so
// it is left out of the count. The gate fails when this list and the tree differ.
var composeRootGenerated = []string{
	"agentpolicy_gen.go",
	"jobkinds_gen.go",
	"queryenums_gen.go",
	"stubs_gen.go",
}

type composeRootSize struct {
	productionFiles, testFiles int
	productionLines, testLines int
	generated                  []string
}

// composeRootMeasures pairs each measure with its ceiling and the constant
// that declares it, which is how a merge base's ceiling is read.
var composeRootMeasures = []struct {
	what, constant string
	ceiling        int
	of             func(composeRootSize) int
}{
	{
		"production files", "composeRootProductionFiles", composeRootProductionFiles,
		func(size composeRootSize) int { return size.productionFiles },
	},
	{
		"test files", "composeRootTestFiles", composeRootTestFiles,
		func(size composeRootSize) int { return size.testFiles },
	},
	{
		"production lines", "composeRootProductionLines", composeRootProductionLines,
		func(size composeRootSize) int { return size.productionLines },
	},
	{
		"test lines", "composeRootTestLines", composeRootTestLines,
		func(size composeRootSize) int { return size.testLines },
	},
}

func TestTheRootComposePackageDoesNotGrow(t *testing.T) {
	t.Parallel()
	size := measureComposeRoot(t, composeRootDir)
	if size.short() {
		t.Fatalf("read %d files and %d lines in %s, under the floors of %d and %d: "+
			"the census has gone short and would pass vacuously",
			size.productionFiles+size.testFiles, size.productionLines+size.testLines, composeRootDir,
			composeRootFloorFiles, composeRootFloorLines)
	}
	if !slices.Equal(size.generated, composeRootGenerated) {
		t.Errorf("%s holds the generated files %v, and this gate leaves out %v. Update composeRootGenerated",
			composeRootDir, size.generated, composeRootGenerated)
	}
	for _, measure := range composeRootMeasures {
		if got := measure.of(size); got > measure.ceiling {
			t.Errorf("the root compose package has %d %s, over its ceiling of %d. Put new compose code in a "+
				"subpackage under internal/compose (docs/explanation/architecture.md), or move code out to make room",
				got, measure.what, measure.ceiling)
		}
	}
}

// Each branch pays for its own growth. A branch that spent the slack under a
// ceiling would pass alone and fail on main beside another that spent it too.
func TestTheRootComposePackageGrowsOnlyByItsOwnRaise(t *testing.T) {
	t.Parallel()
	base := mergeBaseOrSkip(t)
	before := measureComposeRootAt(t, base)
	if before.short() {
		t.Fatalf("read %d files and %d lines in %s at %s, under the floors: the census has gone short",
			before.productionFiles+before.testFiles, before.productionLines+before.testLines, composeRootDir, base)
	}
	source, err := exec.Command("git", "-C", "..", "show", base+":backend/gates/composeroot_test.go").Output()
	if err != nil {
		t.Fatalf("read this gate at %s: %v", base, err)
	}
	was, err := declaredConstantsIn(source)
	if err != nil {
		t.Fatalf("read the ceilings at %s: %v", base, err)
	}
	is := readDeclaredConstants(t, "gates/composeroot_test.go")
	for _, finding := range unraisedGrowth(before, measureComposeRoot(t, composeRootDir), was, is) {
		t.Error(finding)
	}
}

// composeRootCeilings answers the ceilings this build holds, by constant.
func composeRootCeilings() map[string]int {
	ceilings := map[string]int{}
	for _, measure := range composeRootMeasures {
		ceilings[measure.constant] = measure.ceiling
	}
	return ceilings
}

// unraisedGrowth names each measure that grew by more than its ceiling rose,
// both counted from the merge base.
func unraisedGrowth(before, now composeRootSize, was, is map[string]declaredConstant) []string {
	var findings []string
	for _, measure := range composeRootMeasures {
		growth := measure.of(now) - measure.of(before)
		if growth <= 0 {
			continue
		}
		old, known := was[measure.constant]
		if !known {
			findings = append(findings, fmt.Sprintf("the merge base declares no %s, so the raise this branch "+
				"pays for %d more %s with cannot be read", measure.constant, growth, measure.what))
			continue
		}
		raise := is[measure.constant].value - old.value
		switch {
		case raise < growth:
			findings = append(findings, fmt.Sprintf("this branch adds %d %s to the root compose package and "+
				"raises %s by %d. Raise it by at least %d with the reason, so a branch that also grows the "+
				"package meets this one in a merge conflict, not on main", growth, measure.what, measure.constant,
				raise, growth))
		case is[measure.constant].reason == old.reason:
			findings = append(findings, fmt.Sprintf("this branch raises %s by %d and leaves the comment line "+
				"directly above it as it was. End the reason there: two branches that raise it by the same "+
				"amount make the same edit, and git merges that edit with no conflict", measure.constant, raise))
		}
	}
	return findings
}

// declaredConstant is an integer constant as its source writes it. reason is
// the comment line directly above it: a reason written anywhere else in the
// block lets two same-sized raises merge with no conflict.
type declaredConstant struct {
	value  int
	reason string
}

// lineAbove answers the comment line directly above a constant, or "" when
// the line above holds none.
func lineAbove(spec *ast.ValueSpec) string {
	if spec.Doc == nil {
		return ""
	}
	return spec.Doc.List[len(spec.Doc.List)-1].Text
}

// readDeclaredConstants reads the integer constants of a file in this module.
func readDeclaredConstants(t *testing.T, path string) map[string]declaredConstant {
	t.Helper()
	source, err := gatekit.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	constants, err := declaredConstantsIn(source)
	if err != nil {
		t.Fatalf("read the constants of %s: %v", path, err)
	}
	return constants
}

// declaredConstantsIn reads every integer constant a Go source file declares.
func declaredConstantsIn(source []byte) (map[string]declaredConstant, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "", source, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	constants := map[string]declaredConstant{}
	for _, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST {
			continue
		}
		for _, spec := range group.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Values) != len(value.Names) {
				continue
			}
			for i, name := range value.Names {
				literal, ok := value.Values[i].(*ast.BasicLit)
				if !ok || literal.Kind != token.INT {
					continue
				}
				number, err := strconv.ParseInt(literal.Value, 0, 64)
				if err != nil {
					return nil, fmt.Errorf("read %s: %w", name.Name, err)
				}
				constants[name.Name] = declaredConstant{value: int(number), reason: lineAbove(value)}
			}
		}
	}
	return constants, nil
}

// short reports a read too small to be the whole package.
func (size composeRootSize) short() bool {
	return size.productionFiles+size.testFiles < composeRootFloorFiles ||
		size.productionLines+size.testLines < composeRootFloorLines
}

// measureComposeRoot counts the Go files directly in dir that the Go tool
// builds. It leaves out subpackages, names starting with "." or "_", anything
// that is not a regular file, and the generated files it names apart.
func measureComposeRoot(t *testing.T, dir string) composeRootSize {
	t.Helper()
	entries, err := gatekit.ReadDir(dir)
	if err != nil {
		t.Fatalf("list %s: %v", dir, err)
	}
	var size composeRootSize
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !builtInComposeRoot(name) {
			continue
		}
		if strings.HasSuffix(name, "_gen.go") {
			size.generated = append(size.generated, name)
			continue
		}
		body, err := gatekit.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		size.add(name, body)
	}
	slices.Sort(size.generated)
	return size
}

// measureComposeRootAt counts the root package as it stood at rev, by the
// rules measureComposeRoot reads the disk with.
func measureComposeRootAt(t *testing.T, rev string) composeRootSize {
	t.Helper()
	listing, err := exec.Command("git", "-C", "..", "ls-tree", "-z", rev, "--", "backend/"+composeRootDir+"/").Output()
	if err != nil {
		t.Fatalf("list %s at %s: %v", composeRootDir, rev, err)
	}
	var size composeRootSize
	var names, objects []string
	for _, entry := range strings.Split(strings.TrimSuffix(string(listing), "\x00"), "\x00") {
		meta, file, cut := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !cut || len(fields) != 3 {
			t.Fatalf("read the tree entry %q", entry)
		}
		name := path.Base(file)
		if (fields[0] != "100644" && fields[0] != "100755") || !builtInComposeRoot(name) {
			continue
		}
		if strings.HasSuffix(name, "_gen.go") {
			size.generated = append(size.generated, name)
			continue
		}
		names, objects = append(names, name), append(objects, fields[2])
	}
	bodies := readObjects(t, objects)
	for i, name := range names {
		size.add(name, bodies[i])
	}
	slices.Sort(size.generated)
	return size
}

// builtInComposeRoot answers whether the Go tool builds a file of this name.
func builtInComposeRoot(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
}

// add counts one hand-written file of the package.
func (size *composeRootSize) add(name string, body []byte) {
	lines := bytes.Count(body, []byte("\n"))
	if strings.HasSuffix(name, "_test.go") {
		size.testFiles++
		size.testLines += lines
		return
	}
	size.productionFiles++
	size.productionLines += lines
}

// readObjects reads every object in one git process, since the package has
// thousands of files.
func readObjects(t *testing.T, objects []string) [][]byte {
	t.Helper()
	batch := exec.Command("git", "-C", "..", "cat-file", "--batch")
	batch.Stdin = strings.NewReader(strings.Join(objects, "\n") + "\n")
	out, err := batch.Output()
	if err != nil {
		t.Fatalf("read %d objects: %v", len(objects), err)
	}
	bodies, err := splitBatch(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != len(objects) {
		t.Fatalf("asked git for %d objects and read %d", len(objects), len(bodies))
	}
	return bodies
}

// splitBatch reads cat-file --batch output: for each object an
// "<oid> <type> <size>" line, then the body and a newline.
func splitBatch(out []byte) ([][]byte, error) {
	var bodies [][]byte
	for len(out) > 0 {
		header, rest, cut := bytes.Cut(out, []byte("\n"))
		fields := strings.Fields(string(header))
		if !cut || len(fields) != 3 {
			return nil, fmt.Errorf("read the object header %q", header)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || len(rest) < size+1 {
			return nil, fmt.Errorf("read the body of %s", fields[0])
		}
		bodies, out = append(bodies, rest[:size]), rest[size+1:]
	}
	return bodies, nil
}

// The count is what the ceilings mean: root files only, tests apart, and the
// generated files named rather than counted.
func TestTheComposeRootCountReadsOnlyTheRootPackage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("wiring.go", "package compose\n\nfunc a() {}\n")
	write("wiring_test.go", "package compose\n")
	write("lane_integration_test.go", "//go:build integration\n\npackage compose\n")
	write("stubs_gen.go", "package compose\n\nvar x = 1\n")
	write("notes.txt", "not go\n")
	write("feature/inner.go", "package feature\n\nfunc b() {}\n")
	write(".hidden.go", "package compose\n")
	write("_ignored.go", "package compose\n")
	if err := os.Symlink(filepath.Join(dir, "wiring.go"), filepath.Join(dir, "linked.go")); err != nil {
		t.Fatal(err)
	}
	got := measureComposeRoot(t, dir)
	want := composeRootSize{productionFiles: 1, testFiles: 2, productionLines: 3, testLines: 4, generated: []string{"stubs_gen.go"}}
	if got.productionFiles != want.productionFiles || got.testFiles != want.testFiles ||
		got.productionLines != want.productionLines || got.testLines != want.testLines ||
		!slices.Equal(got.generated, want.generated) {
		t.Fatalf("measured %+v, want %+v", got, want)
	}
}

// A read that stopped partway is caught by the floors, not passed as a small
// package. A read the size of the package is not.
func TestAComposeRootReadThatStopsEarlyIsShort(t *testing.T) {
	t.Parallel()
	stopped := composeRootSize{productionFiles: 500, testFiles: 500, productionLines: 90_000, testLines: 90_000}
	if !stopped.short() {
		t.Error("a read of the first 1,000 files passed the floors")
	}
	fewLines := composeRootSize{productionFiles: 1356, testFiles: 1875, productionLines: 100_000, testLines: 100_000}
	if !fewLines.short() {
		t.Error("a read of every file but a fraction of its lines passed the floors")
	}
	whole := composeRootSize{productionFiles: 1356, testFiles: 1875, productionLines: 227_127, testLines: 353_700}
	if whole.short() {
		t.Error("a read of the whole package was called short")
	}
}

// A branch pays for what it adds, and only for that: shrinking needs no raise.
func TestRootComposeGrowthNeedsARaiseOfItsOwnSize(t *testing.T) {
	t.Parallel()
	declared := func(lines int, reason string) map[string]declaredConstant {
		ceilings := map[string]declaredConstant{}
		for constant, ceiling := range composeRootCeilings() {
			ceilings[constant] = declaredConstant{value: ceiling, reason: "the base's reasons"}
		}
		ceilings["composeRootTestLines"] = declaredConstant{ceilings["composeRootTestLines"].value + lines, reason}
		return ceilings
	}
	base := declared(0, "the base's reasons")
	before := composeRootSize{productionLines: 50, testLines: 100}
	grown := composeRootSize{productionLines: 50, testLines: 106}
	for _, tc := range []struct {
		name     string
		now      composeRootSize
		was      map[string]declaredConstant
		is       map[string]declaredConstant
		findings int
	}{
		{"growth that spends the slack", grown, base, declared(0, "the base's reasons"), 1},
		{"a raise short of the growth", grown, base, declared(5, "six lines"), 1},
		{"a raise of the growth with its reason", grown, base, declared(6, "six lines"), 0},
		{"a raise of the growth with no reason", grown, base, declared(6, "the base's reasons"), 1},
		{"a shrink with no raise", composeRootSize{productionLines: 50, testLines: 90}, base, declared(0, "the base's reasons"), 0},
		{"a base that declares no ceiling", grown, map[string]declaredConstant{}, declared(6, "six lines"), 1},
	} {
		if got := unraisedGrowth(before, tc.now, tc.was, tc.is); len(got) != tc.findings {
			t.Errorf("%s: got findings %q, want %d", tc.name, got, tc.findings)
		}
	}
}

// A merge base's ceilings are read from its source. So the reader must find
// every ceiling this build holds, at the value it holds.
func TestTheCeilingReaderFindsEveryRootComposeCeiling(t *testing.T) {
	t.Parallel()
	read := readDeclaredConstants(t, "gates/composeroot_test.go")
	for constant, ceiling := range composeRootCeilings() {
		if got, ok := read[constant]; !ok || got.value != ceiling || got.reason == "" {
			t.Errorf("read %s as %d with reason %q (found %v), want %d with its reason", constant, got.value, got.reason, ok, ceiling)
		}
	}
}

// A body is as long as its header says, newlines and all, and a missing
// object is refused rather than counted as empty.
func TestTheObjectBatchSplitsOnSizesNotNewlines(t *testing.T) {
	t.Parallel()
	bodies, err := splitBatch([]byte("a1 blob 4\nx\ny\n\nb2 blob 0\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || string(bodies[0]) != "x\ny\n" || len(bodies[1]) != 0 {
		t.Fatalf("split into %q, want the bodies \"x\\ny\\n\" and \"\"", bodies)
	}
	if _, err := splitBatch([]byte("c3 missing\n")); err == nil {
		t.Error("a missing object was read as a body")
	}
}
