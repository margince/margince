// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"fmt"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// CurrentLeadEngagementClause keeps qualification advice tied to its source event.
// source is a compile-time UUID expression, never request input.
func CurrentLeadEngagementClause(source string, asOf time.Time, arg func(any) int) string {
	instant := fmt.Sprintf("$%d::timestamptz", arg(asOf))
	return leadEngagementSQL(source, instant, asOf, arg, " AND NOT "+AnsweredSQL("lead_source", instant))
}

// leadEngagementSQL is CurrentLeadEngagementClause with unanswered, its test
// that an inbound reply is still unanswered, left to the caller.
func leadEngagementSQL(source, instant string, asOf time.Time, arg func(any) int, unanswered string) string {
	return `EXISTS (SELECT 1 FROM activity lead_source WHERE lead_source.id = ` + source + `
 AND lead_source.restricted_at IS NULL AND NOT ` + relstrength.GuestInvitationSQL("lead_source") + ` AND ` + SourceWithinHorizonSQL("lead_source", asOf, arg) + `
 AND ((` + relstrength.InboundReplySQL("lead_source") + `
 AND ` + occurredday.BegunSQL("lead_source", instant) + unanswered + `)
 OR (lead_source.kind = 'meeting' AND ` + relstrength.MeetingNotCalledOffSQL("lead_source") + `)))`
}

// TaskDueSQL removes a generated notification timestamp from deadline reads.
// Human changes keep their stored date; historical task records remain untouched.
func TaskDueSQL(alias string) string {
	sources := taskSourcesWith(func(p taskSourcePolicy) bool { return p.generatedDate })
	return `CASE WHEN ` + alias + `.kind = 'task' AND ` + alias + `.source_system IN ('` + strings.Join(sources, "','") + `')
 AND ` + alias + `.due_at = ` + alias + `.occurred_at AND NOT ` + humanSetDueSQL(alias) + ` THEN NULL ELSE ` + IntentInstantSQL(alias, "due") + ` END`
}

func humanSetDueSQL(alias string) string {
	return `EXISTS (SELECT 1 FROM audit_log dated WHERE dated.entity_type='activity'
 AND dated.entity_id=` + alias + `.id AND dated.actor_type='human' AND dated.after ? 'due_at'
 AND NOT ` + AutomaticTaskRepairAuditClause("dated") + `
 AND ` + AuditNotFromAnImport("dated") + `)`
}

// LeadNoticeTaskSQL holds for a task raised by an invitation, automatic reply or bounce.
// Such a task asks for no reply, so the lead task repair may retire it.
func LeadNoticeTaskSQL(alias string) string {
	return leadTaskSourceSQL(alias, " AND ")
}

// LeadTaskCanReplaceSQL requires readable evidence because a negated notice check admits held mail.
func LeadTaskCanReplaceSQL(alias string) string {
	// Legacy tasks with no source reference still supersede earlier copies.
	return alias + ".restricted_at IS NULL AND (" + provenance.TaskSourceActivitySQL(alias) + " IS NULL OR " + leadTaskSourceSQL(alias, " AND NOT ") + ")"
}

func leadTaskSourceSQL(alias, condition string) string {
	return "EXISTS (SELECT 1 FROM activity notice WHERE notice.restricted_at IS NULL AND notice.id=" + provenance.TaskSourceActivitySQL(alias) +
		condition + "(" + relstrength.GuestInvitationSQL("notice") + " OR " + relstrength.AutomaticReplySQL("notice") + " OR " + relstrength.DeliveryFailureSQL("notice") + "))"
}

// Later advice replaces an automatic cue even if its original source becomes current again.
// Human adoption is admitted separately by CurrentTaskClause.
func latestLeadAdviceSQL(alias string) string {
	return `NOT EXISTS (SELECT 1 FROM activity successor
 JOIN activity_link successor_link ON successor_link.activity_id = successor.id
 JOIN activity_link original_link ON original_link.lead_id = successor_link.lead_id
 WHERE original_link.activity_id = ` + alias + `.id AND successor.source_system = ` + alias + `.source_system
 AND ` + LeadTaskCanReplaceSQL("successor") + `
 AND (successor.created_at, successor.id) > (` + alias + `.created_at, ` + alias + `.id))`
}
