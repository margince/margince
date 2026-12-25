// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// WebFormInquirySQL distinguishes an enquiry sent through a form from an internal note.
func WebFormInquirySQL(alias string) string {
	return "(" + alias + ".kind = 'note' AND " + alias + ".source_system = '" + provenance.WebFormSource + "')"
}

// UnattributedMailSQL preserves the first-response clock for hand-logged
// enquiries with no addresses. A missing sender never earns score points.
func UnattributedMailSQL(alias string) string {
	return "(" + alias + ".counterparty_email IS NULL AND NOT EXISTS (SELECT 1 FROM activity_participant contact_party WHERE contact_party.activity_id=" + alias + ".id AND contact_party.address IS NOT NULL))"
}

// LeadIsColleagueTestSQL holds for a lead a colleague's website form post made.
// Every list of work, every score and every response clock leaves such a lead out.
func LeadIsColleagueTestSQL(alias string) string {
	return alias + ".colleague_test_at IS NOT NULL"
}

// LiveLeadInquiryClause excludes imported history and requires an incoming
// message before automatic intake work can claim a first-response obligation.
// An inbound email and the note a website form writes are both the lead
// writing in. Only the website lander can spell that note's source system.
// A colleague's test post is never an inquiry.
func LiveLeadInquiryClause(alias string) string {
	return liveInquiry(alias, inquirySQL(alias))
}

// inquirySQL holds for a message, aliased request, in which the lead wrote in.
func inquirySQL(alias string) string {
	return "((request.kind = 'email' AND " + relstrength.InboundReplySQL("request") + " AND (" + correspondence.LeadPartySQL(alias, "request") + " OR " + UnattributedMailSQL("request") + "))" +
		" OR " + WebFormInquirySQL("request") + ")"
}

// LeadArrivedAtSQL is when a lead first wrote in, and never before its record
// was made. A lead that has not written in reads as its creation, and so does
// one we wrote to before it did.
func LeadArrivedAtSQL(alias string) string {
	return "GREATEST(" + alias + ".created_at, (SELECT min(request.occurred_at)" + liveMessages(alias, inquirySQL(alias)+" AND "+ActivityAvailableClause("request")) +
		" AND (" + alias + ".first_response_at IS NULL OR " + occurredday.BegunSQL("request", alias+".first_response_at") + ")))"
}

// UnplannedWebsiteInquiryClause keeps a completed submission closed while
// allowing a later submission with a different receipt.
func UnplannedWebsiteInquiryClause(alias string) string {
	return liveInquiry(alias, WebFormInquirySQL("request")+` AND NOT EXISTS (
 SELECT 1 FROM activity planned WHERE planned.kind='task'
 AND planned.source_system='`+provenance.WebsiteInquirySource+`' AND planned.source_id=request.source_id)`)
}

// OfferedWebsiteLeadSQL holds for a lead nobody owns that its website form leaves
// to reader to keep or hand on. Only the form of the lead's newest post counts, as
// its notices do. A form's handling plan comes first. reader is a SQL expression.
func OfferedWebsiteLeadSQL(alias, reader string) string {
	return "(" + alias + ".owner_id IS NULL AND EXISTS (SELECT 1" + handedOutBySQL(alias) + " AND member.user_id = " + reader + "))"
}

// WaitingForBackupSQL holds for a lead that whoever hands it out has left without
// an owner past its reply deadline. The backup colleague is then offered it too.
func WaitingForBackupSQL(alias string) string {
	return "(" + alias + ".owner_id IS NULL AND " + alias + ".sla_breached_at IS NOT NULL AND EXISTS (SELECT 1" + handedOutBySQL(alias) + "))"
}

// LeadHandlersSQL is the array of colleagues whose working hours a lead's reply
// deadline counts: whoever hands it out, else its owner.
func LeadHandlersSQL(alias string) string {
	return "COALESCE(NULLIF(ARRAY(SELECT member.user_id" + handedOutBySQL(alias) + "), '{}'), array_remove(ARRAY[" + alias + ".owner_id], NULL))"
}

// handedOutBySQL joins a lead to the colleagues who hand it out: those its form
// names, or the members of its team. After a form went to a single owner, the
// leads from before that nobody took wait for that owner.
func handedOutBySQL(alias string) string {
	return " FROM activity_link arrived" +
		" JOIN activity post ON post.id = arrived.activity_id AND post.archived_at IS NULL AND " + WebFormInquirySQL("post") +
		" JOIN web_form form ON form.id::text = split_part(post.source_id, ':', 1) AND form.archived_at IS NULL AND form.handling_automation_id IS NULL" +
		" JOIN LATERAL (SELECT joined.user_id FROM team handing JOIN team_membership joined ON joined.team_id = handing.id" +
		" WHERE handing.id = form.claim_team_id AND handing.archived_at IS NULL" +
		" UNION ALL SELECT unnest(form.claimant_ids)" +
		" UNION ALL SELECT form.owner_id WHERE post.created_at < form.handed_out_until AND form.owner_id IS NOT NULL AND " + alias + ".owner_id IS NULL) member ON true" +
		" WHERE arrived.lead_id = " + alias + ".id AND NOT EXISTS (SELECT 1 FROM activity_link other" +
		" JOIN activity newer ON newer.id = other.activity_id AND newer.archived_at IS NULL AND " + WebFormInquirySQL("newer") +
		" WHERE other.lead_id = " + alias + ".id AND (newer.occurred_at, newer.id) > (post.occurred_at, post.id))"
}

func liveInquiry(alias, condition string) string {
	return "NOT " + LeadIsColleagueTestSQL(alias) + " AND NOT starts_with(COALESCE(" + alias + ".source_system, ''), '" + provenance.ReservedSourceSystemPrefix + "') AND EXISTS (SELECT 1" + liveMessages(alias, condition+" AND "+ActivityAvailableClause("request")) + ")"
}

// messageColumns are what the inquiry predicates read of a lead's message. A
// missing one fails TestALeadsInquiryClausesReadOnlyItsOwnMessagesWhenActivityLooksEmpty.
const messageColumns = "id, kind, direction, subject, occurred_at, occurred_precision, origin, source_system, source_id, " +
	"counterparty_email, bulk_mail_attested, calendar_method, forwarded_to_self, sender_is_machine, archived_at, restricted_at"

// liveMessages is the lead's live messages, aliased request, that meet condition.
// The fence keeps the links outer: on a table without statistics yet the planner
// otherwise reads every activity once per lead.
func liveMessages(alias, condition string) string {
	return " FROM activity_link incoming CROSS JOIN LATERAL (SELECT " + messageColumns +
		" FROM activity message WHERE message.id = incoming.activity_id OFFSET 0) request WHERE incoming.lead_id = " + alias + ".id" +
		" AND " + condition +
		" AND request.archived_at IS NULL" +
		" AND NOT starts_with(COALESCE(request.source_system, ''), '" + provenance.ReservedSourceSystemPrefix + "')"
}

// importedRouteRuns are the route_lead runs for imported leads, aliased automatic.
const importedRouteRuns = ` FROM workflow_run automatic
 JOIN lead imported ON imported.id::text = automatic.planned #>> '{0,Target,ID}'`

// importedFollowupCause is true when the event_outbox row aliased emitted is
// the task capture one of importedRouteRuns caused.
func importedFollowupCause(emitted string) string {
	return emitted + `.envelope->'trace'->>'causation_id' = automatic.trigger_event::text
   AND automatic.handler = 'route_lead'
   AND starts_with(COALESCE(imported.source_system, ''), '` + provenance.ReservedSourceSystemPrefix + `')
   AND ` + emitted + `.envelope->>'type' = 'activity.captured'
   AND ` + emitted + `.envelope->'entity'->>'id' IS NOT NULL`
}

var importedFollowupTaskIDsSQL = `SELECT emitted.envelope->'entity'->>'id'` + importedRouteRuns +
	` JOIN event_outbox emitted ON ` + importedFollowupCause("emitted")

// ImportedFollowupEvidenceSQL is true when the event_outbox row aliased alias
// is the evidence LiveIntakeTaskClause tells an imported follow-up by, so a
// retention sweep keeps it.
func ImportedFollowupEvidenceSQL(alias string) string {
	return `EXISTS (SELECT 1` + importedRouteRuns + ` WHERE ` + importedFollowupCause(alias) + `)`
}

// LiveIntakeTaskClause removes untouched automatic intake work, including
// legacy import follow-ups identified by their causal trace. Edited tasks stay.
func LiveIntakeTaskClause(alias string) string {
	return "(" + alias + ".version > 1 OR ((COALESCE(" + alias + ".source_system, '') <> 'lead_sla'" +
		" OR EXISTS (SELECT 1 FROM activity_link intake JOIN lead ld ON ld.id = intake.lead_id" +
		" WHERE intake.activity_id = " + alias + ".id AND " + LiveLeadInquiryClause("ld") + ")) AND " +
		alias + ".id::text NOT IN (" + importedFollowupTaskIDsSQL + ")))"
}
