// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/calendarmethod"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// requestUnsettledSQL uses the activity alias a. Classification records intent;
// a topic label, a deal outcome and elapsed time do not prove fulfillment.
// Every reader still composes its own content gate.
//
// A REPLY SETTLES NOTHING BY ITSELF, and the middle arm is not an exception to
// that. "Thanks, I will check" is a reply and discharges nothing, so the mere
// existence of a later outbound message is deliberately not tested here — it
// was not before this arm existed and it is not now. What the arm reads is a
// JUDGEMENT over the thread, recorded only where a model read our own words and
// concluded they answered what was asked.
//
// It yields to a task somebody reopened. A human picking the work back up
// outranks what the pass decided about it, and without that inner clause a
// reopened reminder would sit on a request this predicate reports as settled —
// the queue and the task list disagreeing about the same obligation.
var requestUnsettledSQL = requestOpenSQL + `
 AND ` + notDismissedSQL

// requestOpenSQL is requestUnsettledSQL without the not-sales judgement, which
// owedSQL applies itself so the hidden-backlog reading can relax it alone.
const requestOpenSQL = `a.kind IN ('email', 'message')
 AND a.direction = 'inbound'
` + requestOpenTailSQL

// requestOpenAnyChannelSQL is requestOpenSQL for a request from any channel:
// mail, or a request the buyer made aloud in a call or meeting. What makes a
// request open is the one tail below, so the channels share one meaning.
var requestOpenAnyChannelSQL = `((a.kind IN ('email', 'message') AND a.direction = 'inbound') OR ` + spokenRequestSQL + `)
` + requestOpenTailSQL

var spokenRequestSQL = storekit.SpokenRequestSQL("a")

const requestOpenTailSQL = ` AND a.archived_at IS NULL AND a.restricted_at IS NULL AND a.hidden_at IS NULL
 AND NOT EXISTS (SELECT 1 FROM activity settled
   WHERE settled.source_system = '` + EmailRequestTaskSource + `'
     AND settled.source_activity_id = a.id AND settled.is_done)
 AND NOT EXISTS (SELECT 1 FROM activity_request_settlement answered
   WHERE answered.request_activity_id = a.id
     AND answered.verdict = '` + RequestSettled + `'
     AND NOT EXISTS (SELECT 1 FROM activity reopened
       WHERE reopened.source_system = '` + EmailRequestTaskSource + `'
         AND reopened.source_activity_id = a.id
         AND reopened.is_done = false AND reopened.archived_at IS NULL))`

// requestSettleableSQL is a request of any channel that nobody has settled and
// that was confirmed. The settlement pass offers these.
var requestSettleableSQL = requestOpenAnyChannelSQL + `
 AND ` + notDismissedSQL + ` AND (` + confirmedRequestSQL + `)`

// A later conversation can reopen sales work without reviving old messages.
var notDismissedSQL = `NOT EXISTS (SELECT 1 FROM activity_sales_state dismissed
   WHERE dismissed.thread_key = a.thread_key AND dismissed.kind = a.kind
     AND dismissed.channel_provider = coalesce(a.channel_provider, '')
     AND ` + occurredday.BeforeSQL("a", "dismissed.set_at + interval '14 days'") + `)`

// Taking a request records intent in the audited source-linked task. It does
// not overwrite the classifier's verdict on somebody else's correspondence.
var acceptedRequestSQL = `EXISTS (SELECT 1 FROM activity accepted
 WHERE accepted.restricted_at IS NULL AND accepted.hidden_at IS NULL AND ` + acceptedTaskSQL + ` AND accepted.source_activity_id = a.id)`

// acceptedRequestSetSQL is acceptedRequestSQL read once per statement into a
// hashed set. Per message, the EXISTS is priced by the audit_log it walks, and on
// a large log Postgres runs it after the scan's dearer terms. The set keeps every
// request ever taken, so each message probes a hash and never scans an array.
var acceptedRequestSetSQL = acceptedRequestFor("a")

func acceptedRequestFor(alias string) string {
	return alias + `.id IN (SELECT accepted.source_activity_id FROM activity accepted
 WHERE accepted.restricted_at IS NULL AND accepted.hidden_at IS NULL AND ` + acceptedTaskSQL + ` AND accepted.source_activity_id IS NOT NULL)`
}

var acceptedTaskSQL = `accepted.source_system = '` + EmailRequestTaskSource + `'
 AND ` + storekit.HumanWroteActivityClause("accepted")

// heldRequestSQL is a request a human kept: an open reminder a human wrote,
// whether they took the request or edited the reminder the system filed. Only
// this outlives the waiting horizon; a classifier verdict does not.
// An id list, not an EXISTS, so the scan reads it from an index. An EXISTS is
// tested on every inbound message ever captured. The list holds 16 bytes per
// open reminder a human wrote, far under any value size limit.
func heldRequestSQL() string {
	return "a.id = ANY (" + heldRequestIDsSQL() + ")"
}

func heldRequestIDsSQL() string {
	return `ARRAY(SELECT held.source_activity_id FROM activity held
 WHERE held.source_activity_id IS NOT NULL AND held.restricted_at IS NULL AND held.hidden_at IS NULL
 AND held.source_system = '` + EmailRequestTaskSource + `'
 AND ` + storekit.HeldTaskClause("held") + `)`
}

const openRequestReminderSQL = `EXISTS (SELECT 1 FROM activity reminder
 WHERE reminder.source_system = '` + EmailRequestTaskSource + `'
 AND reminder.source_activity_id = a.id AND NOT reminder.is_done
 AND reminder.archived_at IS NULL)`

// confirmedRequestSQL is a request a human took, or one whose asks_us verdict
// stands (storekit.AsksUsClause).
var confirmedRequestSQL = confirmedRequestOf(acceptedRequestSQL)

// confirmedRequestOf is confirmedRequestSQL over accepted, a boolean that says
// a human took the request.
func confirmedRequestOf(accepted string) string {
	return storekit.AsksUsClause("a") + ` OR ` + accepted
}

var outstandingRequestSQL = requestUnsettledSQL + ` AND (` + confirmedRequestSQL + `)`

// calendarResponseSQL is an attendee answering an invitation (REPLY, COUNTER,
// DECLINECOUNTER); calendarInvitationSQL is the organizer's invitation, update
// or cancellation. A guest can add a request when they answer.
var (
	calendarResponseSQL   = calendarMethodInSQL(calendarmethod.Responses())
	calendarInvitationSQL = calendarmethod.InvitationSQL("a")
	calendarNoticeSQL     = calendarmethod.NoticeSQL("a")
	calendarCopySQL       = "(" + calendarResponseSQL + " OR " + calendarInvitationSQL + " OR " + calendarUncheckedSQL + ")"
)

func calendarMethodInSQL(methods []string) string {
	return "coalesce(a.calendar_method, '') IN ('" + strings.Join(methods, "', '") + "')"
}

// A scheduling/commitment label is enough to keep an unjudged candidate for
// review, never enough to assign it.
var requestIntentSQL = requestIntentOf(acceptedRequestSQL)

func requestIntentOf(accepted string) string {
	return confirmedRequestOf(accepted) + `
 OR (a.owed_verdict IS NULL AND a.capture_label IN ('commitment', 'meeting')
     AND NOT ` + calendarCopySQL + `)`
}

var requestCandidateSQL = requestUnsettledSQL + ` AND (` + requestIntentSQL + `)`

// reviewableRequestSQL asks a threadless unjudged message for request
// evidence first. The deal card offers these as work, and it applies no
// sender rule, so a hand-logged note or a threadless noreply mail would
// otherwise become a standing obligation on the deal.
// The machine arms read the mail's text, so they hold only where that text
// may be judged. A request a human already took stays reviewable for them.
func reviewableRequestSQL(asOf string) string {
	return `(` + acceptedRequestSQL + ` OR NOT ` + calendarNoticeSQL + `) AND ` + requestForAcceptanceSQL(asOf)
}

// A rep can take responsibility for a classified request even when its
// source is an invitation that would never be assigned automatically.
func requestForAcceptanceSQL(asOf string) string {
	return requestUnsettledSQL + ` AND (` + confirmedRequestSQL + `
 OR (` + storekit.OwedVerdictStandsClause("a") + ` AND a.owed_verdict IS NULL AND (` + requestCandidateSQL + `
   OR (a.thread_key IS NOT NULL AND NOT ` + calendarCopySQL + `
       AND NOT ` + answeredSQL("a", asOf) + `))))`
}

// reviewWorkSQL is the review a list offers as work: reviewableRequestSQL for
// mail inside the waiting horizon. Taking a request from its record has no
// age limit, so that path reads reviewableRequestSQL alone.
func reviewWorkSQL(asOf, days string) string {
	return "(" + reviewableRequestSQL(asOf) + ") AND " + withinWaitingHorizonSQL(asOf, days)
}

// Current work needs confirmed intent and a responsible seat. Review remains broader.
// ownerIdentities, when set, is identities with an inactive deal owner added.
// A mail either map gives a seat is owed.
func currentRequestSQL(asOf, days, identities, ownerIdentities string, arg func(any) int) string {
	responsible := personalMailResponsibilitySQL(nil, identities, arg, asOf, days)
	if ownerIdentities != "" {
		responsible = "(" + responsible + " OR " + personalMailResponsibilitySQL(nil, ownerIdentities, arg, asOf, days) + ")"
	}
	admitted := "(" + owedSQL(asOf, neverRelaxed, neverRelaxed, neverRelaxed) + ") AND (" + confirmedRequestSQL + ") AND " +
		withinWaitingHorizonSQL(asOf, days) + " AND " + responsible
	return "((" + admitted + ") OR (" + requestUnsettledSQL + " AND " + heldRequestSQL() + "))"
}
