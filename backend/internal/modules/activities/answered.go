// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Whether an inbound message was answered, and whether a reply is still owed
// on it. Every surface that shows "needs reply" or a waiting row reads these.
//
// Held by: TestOnlyTheAnswerPredicateWalksAThreadForOurReply
// (backend/gates/answerwalk_test.go)

import (
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/capturekind"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func answeredSQL(inbound, until string) string  { return storekit.AnsweredSQL(inbound, until) }
func answerIDsSQL(inbound, until string) string { return storekit.AnswerIDsSQL(inbound, until) }
func offThreadAnswersSQL(inbound, until string) string {
	return storekit.OffThreadAnswersSQL(inbound, until)
}

func firstAnswerAtSQL(inbound, until string) string { return storekit.FirstAnswerAtSQL(inbound, until) }
func normalisedSubject(column string) string        { return storekit.NormalisedSubjectSQL(column) }

// The Worklist can show uncertainty without a needs-reply badge or automatic task.
const reviewDeclines = "(a.owed_verdict IS NULL AND a.owed_verdict_declined_at IS NOT NULL)"

// owedSQL is whether a reply is still owed on the message under alias a, as
// of asOf. The "needs reply" badge is exactly this; the waiting lane is this
// plus its queue rules.
//
// Captured mail requires confirmed intent; a topic label does not prove work.
// Confirmed requests survive replies until fulfilled, settled or dismissed.
// Unclassified manually logged mail retains the newest-unanswered rule.
// Machine senders and calendar responses require confirmed requests too.
// Bulk mail waits only once a human accepted it; a verdict alone does not.
//
// Two judgements end the obligation and are each counted in
// /worklist/hidden: a human's not-sales call on the thread, and the
// classifier's informs_us verdict, which yields to a human accepting the
// mail as a request. dismissedStillOwed and informsStillOwed are predicates
// OR-ed in front of them; the hidden-backlog reading passes TRUE to count
// what one hides, every other caller passes neverRelaxed.
//
// unjudgedResponseStillOwed admits unjudged captured mail and calendar responses
// to classification. Only the owed-verdict backlog passes TRUE; pending intent
// must remain judgeable without appearing as an obligation.
//
// The newer-inbound walk names its kinds for the index, as answerArms does.
//
// Whether a human took the request is read once per message, as req.accepted.
// Each rule asks it, and every copy of that EXISTS was its own subplan. The
// rules sit inside `OR` groups, which Postgres runs as subplans in any case.
// `OFFSET 0` keeps the select from being folded back into each reference.
func owedSQL(asOf, dismissedStillOwed, informsStillOwed, unjudgedResponseStillOwed string) string {
	return `(NOT ` + ImportedHistorySQL + ` AND ` + requestOpenSQL + `
	 AND (` + dismissedStillOwed + ` OR ` + notDismissedSQL + `)
	 AND EXISTS (SELECT 1 FROM (SELECT ` + acceptedRequestSQL + ` AS accepted OFFSET 0) req
	 WHERE ` + owedRulesSQL(asOf, informsStillOwed, unjudgedResponseStillOwed, "req.accepted") + `))`
}

// settledOrIntendedSQL is what owedSQL's last rule needs before it asks about
// the thread: a request someone intends, or no kept settled stamp. Most mail is
// already answered and fails it on columns and one hashed set. A scan that states
// it as its own term runs it ahead of the visibility and seat subqueries.
// Those then judge only the mail still open.
func settledOrIntendedSQL(asOf string) string {
	return `(` + notSettledBySQL(asOf) + ` OR ` + requestIntentOf(acceptedRequestSetSQL) + `)`
}

// owedRulesSQL is the part of owedSQL that reads the verdict and the thread.
// accepted is a boolean saying a human took the request.
func owedRulesSQL(asOf, informsStillOwed, unjudgedResponseStillOwed, accepted string) string {
	return `(` + capturedReplyAdmissionSQL(unjudgedResponseStillOwed, informsStillOwed, accepted) + `)
	 AND (` + informsStillOwed + ` OR a.owed_verdict IS DISTINCT FROM '` + OwedVerdictInformsUs + `'
	   OR ` + accepted + `)
	 AND ((` + confirmedRequestOf(accepted) + `) OR NOT ` + machineSenderSQL + `)
	 AND (` + accepted + ` OR NOT a.bulk_mail_attested)
	 AND (` + accepted + ` OR NOT ` + calendarNoticeSQL + `)
	 AND ((` + confirmedRequestOf(accepted) + `) OR NOT ` + calendarCopySQL + `
	   OR (` + unjudgedResponseStillOwed + ` AND a.owed_verdict IS NULL))
	 AND ((` + requestIntentOf(accepted) + `)
	   OR (` + notSettledBySQL(asOf) + `
	       AND NOT EXISTS (SELECT 1 FROM activity newer WHERE ` + newerInboundSQL(asOf) + `)
	       AND NOT ` + answeredSQL("a", asOf) + `))`
}

// newerInboundSQL is a message under alias newer that came in after the inbound
// row under alias a, on its thread, and has begun by asOf.
func newerInboundSQL(asOf string) string {
	return inboundOnThreadSQL(asOf) + `
	           AND (newer.occurred_at, newer.id) > (a.occurred_at, a.id)`
}

// inboundOnThreadSQL is a message under alias newer that came in on the thread
// of the inbound row under alias a and has begun by asOf.
func inboundOnThreadSQL(asOf string) string {
	return `newer.thread_key = a.thread_key
	           AND newer.kind = a.kind
	           AND newer.kind IN ('email', 'message')
	           AND newer.channel_provider IS NOT DISTINCT FROM a.channel_provider
	           AND newer.direction = 'inbound'
 AND NOT ` + colleagueInboundSQL("newer") + `
	           AND newer.archived_at IS NULL
	           AND ` + occurredday.BegunSQL("newer", asOf)
}

func colleagueInboundSQL(alias string) string {
	return ownDomainSenderAtSQL(alias, "ARRAY("+auth.TrustedOwnDomainsFoldedSQL+")")
}

// notSettledBySQL keeps the inbound row under alias a unless its kept stamp
// says a same-thread fact settled it by asOf. Only the stamping job writes the
// stamp, from the two thread arms below, so the cheap test answers what the
// full clause would. A restricted row may not be written, so its stamp is not
// read.
func notSettledBySQL(asOf string) string {
	return `(a.reply_settled_at IS NULL OR a.reply_settled_at > ` + asOf + ` OR a.restricted_at IS NOT NULL
 OR a.reply_settled_basis IS DISTINCT FROM ` + replyBasisSQL + `)`
}

// machineSenderSQL is true when the message came from an address no human
// reads. Deliberately coarse: it removes what nothing could mistake for a
// contact, and the waiting seam's fuller address rule still runs over what
// the lane returns.
const machineSenderSQL = `EXISTS (
	 SELECT 1 FROM activity_participant machine
	  WHERE machine.activity_id = a.id
	    AND machine.role = 'from'
	    AND machine.address ~* '(noreply|no-reply|do-not-reply|donotreply|notification|mailer-daemon)')`

// Captured mail needs an intent judgment before it becomes somebody's work.
// The classifier still reads pending mail; a human can explicitly keep noise.
// An asks_us verdict admits by the same rule as automatic personal work.
func capturedReplyAdmissionSQL(classifying, reviewingInformational, accepted string) string {
	return `(` + classifying + ` OR (` + reviewingInformational + ` AND a.owed_verdict = 'informs_us') OR ` + heldRequestSQL() + `
 OR (` + storekit.AutomaticRequestIntentClause("a") + `) OR (
   ` + capturekind.SQL("a.capture_label") + ` IS DISTINCT FROM 'other'
   AND (NOT starts_with(a.captured_by, '` + string(principal.PrincipalConnector) + `:') OR ` + accepted + `)))`
}
