// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package provenance

import "github.com/margince/margince/backend/internal/shared/kernel/relstrength"

// ProjectRungKey names, in the evidence of capture's project-link audit row,
// the ladder rung that chose the project. Its values are the ProjectRung*
// constants.
const ProjectRungKey = "project_rung"

// The rungs of capture's project ladder.
const (
	ProjectRungThread  = "thread"
	ProjectRungDeal    = "deal"
	ProjectRungSubject = "subject"
)

// ExtensionHooksKey names, in the evidence of an automatic activity_relink
// row, the extension hooks that shaped it: a list of objects with "unit",
// "hook" and "reason".
const ExtensionHooksKey = "extension_hooks"

// LatestDealFilingSQL selects the actor type and the first extension hook of
// the latest relink row about activity and deal, or no row. A machine's mark
// on a link that already existed is skipped, because it only marks a filing.
// Only a mark's before-image carries the relevance. Both arguments are
// compile-time SQL expressions.
func LatestDealFilingSQL(activity, deal string) string {
	return `SELECT f.actor_type, f.evidence->'` + ExtensionHooksKey + `'->0 FROM audit_log f
	  WHERE f.entity_type = 'activity' AND f.entity_id = ` + activity + ` AND f.action = 'activity_relink'
	    AND coalesce(f.after->>'entity_type', f.before->>'entity_type') = 'deal' AND ` + relinkRecordSQL("f") + ` = (` + deal + `)::text
	    AND NOT (f.actor_type NOT IN ('human', 'agent') AND coalesce(f.before ? 'deal_relevance', false))
	  ORDER BY f.occurred_at DESC, f.id DESC LIMIT 1`
}

// DealDeclinedKey marks the `after` of the activity_relink audit row that
// records a colleague's "not about this deal". Its entity names the deal.
const DealDeclinedKey = "declined"

// ConversationDeclinedKey marks, beside DealDeclinedKey, a decline that
// answered for the whole conversation, so a later reply in it is declined too.
const ConversationDeclinedKey = "declined_conversation"

// ConversationDeclinedSQL is DealDeclinedSQL for a decline that answered for
// the whole conversation of the activity. Both arguments are compile-time SQL
// expressions.
func ConversationDeclinedSQL(activity, deal string) string {
	return humanFilingSQL(activity, `'deal'`, deal) + ` AND ` + DeclineRowSQL("h") +
		` AND coalesce((h.after->>'` + ConversationDeclinedKey + `')::boolean, false)` + latestDealDecisionSQL(activity) + `)`
}

// HumanDealFilingSQL is the test that a human or an agent filed activity on
// some deal, or took it off one. A later decline of that deal undoes it, but a
// colleague's mark on a deal link of the activity holds. Capture's repair and
// the activities writer ask it before taking an automatic deal link back.
// activity is a compile-time SQL expression.
func HumanDealFilingSQL(activity string) string {
	return `(` + humanFilingSQL(activity, `'deal'`, "") + ` AND NOT ` + DeclineRowSQL("h") + latestDealDecisionSQL(activity) + `)
	 OR EXISTS (SELECT 1 FROM activity_link marked WHERE marked.activity_id = ` + activity + `
	   AND marked.entity_type = 'deal' AND marked.relevance_source = '` + relstrength.RelevanceByHuman + `'))`
}

// HumanChoseDealSQL is the test that a human or an agent chose deal for
// activity. Their latest decision about that deal files the activity there, and
// no later move of theirs replaced it. A colleague's mark on the link also
// counts. Both arguments are compile-time SQL expressions.
func HumanChoseDealSQL(activity, deal string) string {
	return `(` + humanFilingSQL(activity, `'deal'`, deal) + ` AND h.after->>'entity_id' = (` + deal + `)::text
	   AND NOT ` + DeclineRowSQL("h") + latestDealDecisionSQL(activity) + notReplacedSQL(activity, deal) + `)
	 OR EXISTS (SELECT 1 FROM activity_link marked WHERE marked.activity_id = ` + activity + `
	   AND marked.entity_type = 'deal' AND marked.deal_id = ` + deal + ` AND marked.relevance_source = '` + relstrength.RelevanceByHuman + `'))`
}

// DealDeclinedSQL is the test that the latest human or agent decision about
// activity and deal is "not about this deal". No automatic pass files the
// activity on that deal while it holds; a colleague's relink lifts it. Both
// arguments are compile-time SQL expressions.
func DealDeclinedSQL(activity, deal string) string {
	return humanFilingSQL(activity, `'deal'`, deal) + ` AND ` + DeclineRowSQL("h") + latestDealDecisionSQL(activity) + `)`
}

// latestDealDecisionSQL keeps row h only when no later human or agent row
// names the same deal, so a decision supersedes every older one about it.
func latestDealDecisionSQL(activity string) string {
	return ` AND NOT EXISTS (SELECT 1 FROM audit_log n WHERE ` + humanRowSQL("n", activity, `'deal'`) + `
	   AND ` + relinkRecordSQL("n") + ` = ` + relinkRecordSQL("h") + ` AND n.id > h.id)`
}

// notReplacedSQL keeps row h only when no later human or agent relink took
// deal off the activity. Such a row names it in before.entity_ids.
func notReplacedSQL(activity, deal string) string {
	return ` AND NOT EXISTS (SELECT 1 FROM audit_log moved WHERE ` + humanRowSQL("moved", activity, `'deal'`) + `
	   AND moved.before->'entity_ids' ? (` + deal + `)::text AND moved.id > h.id)`
}

// HumanLeadFilingSQL is HumanDealFilingSQL for one lead: whether a human or an
// agent ever filed the activity under it or took it off. lead is a
// compile-time SQL expression.
func HumanLeadFilingSQL(activity, lead string) string {
	return humanFilingSQL(activity, `'lead'`, lead) + `)`
}

// HumanProjectFilingSQL is HumanLeadFilingSQL for one project. A project link
// that came with a deal (InheritedProjectRowSQL) is not a human filing, even
// when a member's write carried it. project is a compile-time SQL expression.
func HumanProjectFilingSQL(activity, project string) string {
	return humanFilingSQL(activity, `'project'`, project) + ` AND NOT ` + InheritedProjectRowSQL("h") + `)`
}

// InheritedProjectRowSQL is true for the audit row alias of a project link
// that came with a deal: its evidence names the deal rung.
func InheritedProjectRowSQL(alias string) string {
	return `coalesce(` + alias + `.evidence->>'` + ProjectRungKey + `', '') = '` + ProjectRungDeal + `'`
}

// InheritedProjectLinkSQL holds when the latest relink row that filed activity
// under project is an inherited one. Both arguments are compile-time SQL
// expressions.
func InheritedProjectLinkSQL(activity, project string) string {
	return `coalesce((SELECT ` + InheritedProjectRowSQL("m") + ` FROM audit_log m
	   WHERE m.entity_type = 'activity' AND m.entity_id = ` + activity + ` AND m.action = 'activity_relink'
	     AND m.after->>'entity_type' = 'project' AND m.after->>'entity_id' = (` + project + `)::text
	   ORDER BY m.id DESC LIMIT 1), false)`
}

// DeclineRowSQL is true for the audit row alias of a decline, so a reader of
// relink rows can tell a decline from a filing.
func DeclineRowSQL(alias string) string {
	return `coalesce((` + alias + `.after->>'` + DealDeclinedKey + `')::boolean, false)`
}

// humanFilingSQL opens the EXISTS over row h; each caller adds its own last
// clause and closes it.
func humanFilingSQL(activity, entityType, entityID string) string {
	sameRecord := ""
	if entityID != "" {
		sameRecord = ` AND ` + relinkRecordSQL("h") + ` = (` + entityID + `)::text`
	}
	return `EXISTS (SELECT 1 FROM audit_log h WHERE ` + humanRowSQL("h", activity, entityType) + sameRecord
}

// humanRowSQL is a human or agent relink row of activity that names a record
// of entityType.
func humanRowSQL(alias, activity, entityType string) string {
	return alias + `.entity_type = 'activity' AND ` + alias + `.entity_id = ` + activity + ` AND ` + alias + `.action = 'activity_relink'
	   AND (` + alias + `.after->>'entity_type' = ` + entityType + ` OR ` + alias + `.before->>'entity_type' = ` + entityType + `)
	   AND ` + alias + `.actor_type IN ('human', 'agent')`
}

// HumanFiledSQL is the test that a human or an agent filed activity on some
// record of any kind, a contact, company, deal, lead or project. activity is a
// compile-time SQL expression.
func HumanFiledSQL(activity string) string {
	return `EXISTS (SELECT 1 FROM audit_log h WHERE h.entity_type = 'activity' AND h.entity_id = ` + activity + `
	   AND h.action = 'activity_relink' AND h.actor_type IN ('human', 'agent'))`
}

// relinkRecordSQL is the record a relink row is about.
func relinkRecordSQL(alias string) string {
	return `coalesce(` + alias + `.after->>'entity_id', ` + alias + `.before->>'entity_id')`
}
