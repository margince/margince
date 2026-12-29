// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The lead read spine: the one column list every lead read shares, the
// single-row read, and the scanner. Split out of lead.go so each file
// stays one concept under the 500-LOC cap.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// liveOnlyClause narrows a read to unarchived rows, spelled once.
const liveOnlyClause = ` AND archived_at IS NULL`

// The trailing subqueries derive the working-surface facts (ADR-0118/A169)
// from activity_link rather than storing them on the lead: the last touch,
// how many tasks are still open against it, and the strongest engagement
// signal. Every lead read is FROM the unaliased table, which is what lets
// them name lead.id. A restricted activity (A165: held under a statutory
// retention obligation) is in none of them, the same as in every other read.

// leadWebFormNameSQL is the current name of the website form a lead came
// through. A deleted form leaves it NULL, and the lead still reads as a web form.
var leadWebFormNameSQL = `(SELECT f.name FROM web_form f WHERE f.id::text = ` + provenance.WebFormIDSQL("lead") + `)`

// leadTaskWorkSQL narrows a lead's open tasks to the work that is still current.
func leadTaskWorkSQL(ctx context.Context, arg func(any) int) (string, error) {
	identities, err := leadTaskIdentitiesSQL(ctx, arg)
	if err != nil {
		return "", err
	}
	return " AND " + auth.LiveIntakeTaskClause("a") + " AND " + storekit.CurrentTaskClause("a", slaNow(ctx), identities, arg), nil
}

// leadOpenTasksSQL is one record's open current tasks, one row each. linked is
// the predicate tying activity_link l to the record. owner is the columns that
// name the record in the rows, each ending in ", ". work is the largest clause
// of a lead read, and Postgres plans each copy of it. So the count, the next
// task and its deadline all read this one table.
//
// readable is the audience. A limited task is not the "next task" of a card
// every seat reads; the card names the next one its reader may open.
func leadOpenTasksSQL(linked, owner, work, readable string) string {
	return `(SELECT ` + owner + `a.id, a.created_at, ` + storekit.TaskDueOrderSQL("a") + ` AS due_order, ` + storekit.TaskDueSQL("a") + ` AS due,
	        jsonb_build_object('id', a.id, 'subject', a.subject, 'system_text', a.system_text,
	          'due_has_time', a.due_has_time, 'due_intent', ` + storekit.IntentWireSQL("a", "due") + `) AS descriptor,
	        (` + readable + `) AS readable
	   FROM activity_link l JOIN activity a ON a.id = l.activity_id
	   WHERE ` + linked + ` AND a.archived_at IS NULL AND a.restricted_at IS NULL AND a.kind = 'task' AND NOT a.is_done ` + work + `) task`
}

// leadTasksSQL is the lead's open tasks. The count is an aggregate marker over
// all of them and owes the audience nothing.
func leadTasksSQL(work string) string {
	return leadOpenTasksSQL("l.lead_id = lead.id", "", work, "true "+auth.AudienceWorkspaceOnly("a"))
}

// nextLeadTaskSQL is one column of the next readable row of leadOpenTasksSQL.
// The title and the deadline describe one task, so both take it by this order.
// Two orders could put one task's title beside another task's deadline.
func nextLeadTaskSQL(column string) string {
	return `(array_agg(task.` + column + ` ORDER BY task.due_order NULLS LAST, task.created_at, task.id) FILTER (WHERE task.readable))[1]`
}

// leadNextTaskDueSQL is when the next open task a reader may open falls due:
// the deadline the Next task column prints and sorts by.
func leadNextTaskDueSQL(work string) string {
	return nextTaskDueSQL(leadTasksSQL(work))
}

// nextTaskDueSQL is the deadline of the next readable task of an open-tasks table.
func nextTaskDueSQL(tasks string) string {
	return `(SELECT ` + nextLeadTaskSQL("due") + ` FROM ` + tasks + `)`
}

// leadTaskSummarySQL is one record: the open task count, the next task's
// descriptor and its deadline. The descriptor names the task in the reader's
// language, as History names it.
func leadTaskSummarySQL(work string) string {
	return taskSummarySQL(leadTasksSQL(work), "count(*)")
}

// taskSummarySQL is leadTaskSummarySQL over any open-tasks table, counting by
// the given aggregate.
func taskSummarySQL(tasks, count string) string {
	return `(SELECT ROW(` + count + `, ` + nextLeadTaskSQL("descriptor") + `, ` + nextLeadTaskSQL("due") + `) FROM ` + tasks + `)`
}

// leadLastActivitySQL is the last-touch clock. Like last_activity_of_contact, it
// leaves out system remediation, called-off meetings and what has not happened
// yet: none of it is the lead engaging. It counts only workspace-audience rows,
// as that clock does, so a message a reader may not open never moves it.
//
// The row that PRINTS it and the expression that ORDERS BY it read this, so a
// reader sees the instant the list was arranged by rather than a second reading
// of the same question.
func leadLastActivitySQL() string {
	return `(SELECT max(a.occurred_at) ` + leadTouchesSQL() + `)`
}

// leadLastActivityPrecisionSQL is how to read leadLastActivitySQL's instant,
// from the activity it names.
func leadLastActivityPrecisionSQL() string {
	return `(SELECT ` + occurredday.LatestPrecisionSQL("a", "") + ` ` + leadTouchesSQL() + `)`
}

// leadTouchesSQL is the activities the last-touch clock reads.
func leadTouchesSQL() string {
	return `FROM activity_link l JOIN activity a ON a.id = l.activity_id
	   WHERE l.lead_id = lead.id AND a.archived_at IS NULL AND a.restricted_at IS NULL
	     AND ` + relstrength.ExternalActivityCountsSQL("a", "now()") + auth.OriginIsEngagement("a") + auth.AudienceWorkspaceOnly("a")
}

func leadColumns(ctx context.Context, policy leadSLAPolicy, arg func(any) int) (string, error) {
	work, err := leadTaskWorkSQL(ctx, arg)
	if err != nil {
		return "", err
	}
	return `id, full_name, salutation, email, phone, title, company_name, candidate_company_key,
	linkedin_url, status, score, score_override_reason, score_computed, owner_id, project_id, product_id, source_system, source_id,
	promoted_contact_id, promoted_at, merged_into_id, from_contact_id, source, captured_by,
	source_author_id, source_author_name,
	` + sourceAuthorSeatNameSQL("lead") + `,
	version, created_at, updated_at, archived_at,
	routed_at, ` + policy.clockSQL() + `, first_response_at, colleague_test_at, first_response_marked_by,
	` + leadWebFormNameSQL + `,
	origin, origin_detail, ` + leadOriginLabelSQL + `,
	disqualify_reason_id, disqualify_note,
	(SELECT r.label FROM lead_disqualify_reason r WHERE r.id = lead.disqualify_reason_id),
	status_set_by, qualified_deal_id,
	` + leadQualificationEvidenceSQL(slaNow(ctx), arg) + `,
	` + leadLastActivitySQL() + `, ` + leadLastActivityPrecisionSQL() + `,
	` + leadTaskSummarySQL(work) + `,
	(SELECT ` + leadScoreReasonSQL + leadScoreFactorsSQL + `),
	legal_hold, ` + leadFlowSQL(ctx) + `, ` + leadHasInboundSQL + `, ` + leadWroteAgainSQL(ctx, arg) + `, company_id, ` + leadIndustryField + `, ` + leadCompanyFactsSQL(ctx) + `,
	partner_company_id, partner_accepted_at, partner_accepted_by, ` + leadAssessmentSQL(ctx, false, arg), nil
}

// readLead resolves one lead row; active names the custom-field columns
// to carry alongside the core ones — nil for internal decision reads whose
// result never reaches the wire.
func readLead(ctx context.Context, tx pgx.Tx, id ids.LeadID, archived storekit.ArchivedFilter, active []fieldcatalog.Column) (commonapi.Lead, error) {
	var err error
	ctx, err = withLeadTaskIdentities(ctx, tx)
	if err != nil {
		return commonapi.Lead{}, err
	}
	args := []any{id}
	arg := func(value any) int { args = append(args, value); return len(args) }
	policy, err := loadLeadSLAPolicy(ctx, tx, config.Bound(ctx))
	if err != nil {
		return commonapi.Lead{}, err
	}
	columns, err := leadColumns(ctx, policy, arg)
	if err != nil {
		return commonapi.Lead{}, err
	}
	q := `SELECT ` + columns + storekit.SelectSuffix(active) + ` FROM lead WHERE id = $1`
	if archived == storekit.LiveOnly {
		q += liveOnlyClause
	}
	l, err := scanLead(tx.QueryRow(ctx, q, args...), active, policy, slaNow(ctx), systemtext.Locale(ctx))
	if errors.Is(err, pgx.ErrNoRows) {
		return commonapi.Lead{}, apperrors.ErrNotFound
	}
	if err != nil {
		return commonapi.Lead{}, err
	}
	if err := stampLeadWritable(ctx, tx, &l); err != nil {
		return commonapi.Lead{}, err
	}
	one := []commonapi.Lead{l}
	if err := withholdUnreadableLinks(ctx, tx, one); err != nil {
		return commonapi.Lead{}, err
	}
	return one[0], nil
}

// withholdUnreadableLinks blanks each record id on a lead its reader cannot
// open. Those are the contact it was worked from, its linked company and the
// partner that referred it.
func withholdUnreadableLinks(ctx context.Context, tx pgx.Tx, leads []commonapi.Lead) error {
	if err := withholdUnreadableSourceContacts(ctx, tx, leads); err != nil {
		return err
	}
	if err := withholdUnreadablePartners(ctx, tx, leads); err != nil {
		return err
	}
	return withholdUnreadableCompanies(ctx, tx, leads)
}

// withholdUnreadableSourceContacts blanks from_contact_id on every lead whose
// contact the caller cannot open, so reading a lead never hands over the id of
// a contact outside the reader's sight. One probe for the whole page.
func withholdUnreadableSourceContacts(ctx context.Context, tx pgx.Tx, leads []commonapi.Lead) error {
	var contactIDs []ids.UUID
	for _, l := range leads {
		if l.FromContactId != nil {
			contactIDs = append(contactIDs, ids.UUID(*l.FromContactId))
		}
	}
	if len(contactIDs) == 0 {
		return nil
	}
	visible, err := auth.VisibleSubset(ctx, tx, "contact", contactIDs)
	if err != nil {
		return err
	}
	for i := range leads {
		if leads[i].FromContactId != nil && !visible[ids.UUID(*leads[i].FromContactId)] {
			leads[i].FromContactId = nil
		}
	}
	return nil
}

// leadRefs is the ids of the records a lead row points at, as scanned.
type leadRefs struct {
	owner, project, product, promoted, mergedInto, fromContact *ids.UUID
	disqualifyReason, qualifiedDeal, company, partner          *ids.UUID
}

func (r leadRefs) applyTo(l *commonapi.Lead) {
	l.OwnerId = (*openapi_types.UUID)(r.owner)
	l.ProjectId = (*openapi_types.UUID)(r.project)
	l.ProductId = (*openapi_types.UUID)(r.product)
	l.PromotedContactId = (*openapi_types.UUID)(r.promoted)
	// MergedIntoId tells a merged-away lead from a disqualified one: both are
	// archived with no promoted contact. Without it the page says
	// "Disqualified", which claims a human judged the lead not worth pursuing.
	l.MergedIntoId = (*openapi_types.UUID)(r.mergedInto)
	l.FromContactId = (*openapi_types.UUID)(r.fromContact)
	l.CompanyId = (*openapi_types.UUID)(r.company)
	l.PartnerCompanyId = (*openapi_types.UUID)(r.partner)
	l.DisqualifyReasonId = (*openapi_types.UUID)(r.disqualifyReason)
	l.QualifiedDealId = (*openapi_types.UUID)(r.qualifiedDeal)
}

// scanLead scans core + active custom columns, plus whatever trailing
// expressions the caller selected — the list page appends the sort's
// __cursor_key there, exactly as scanContact does.
func scanLead(row pgx.Row, active []fieldcatalog.Column, policy leadSLAPolicy, now time.Time, reader textlang.Lang, extra ...any) (commonapi.Lead, error) {
	var l commonapi.Lead
	var id ids.UUID
	var refs leadRefs
	var assessment leadAssessment
	var statusSetBy *string
	var evidence []byte
	var email *string
	var status string
	var version int64
	var openTasks int
	var lastActivityPrecision *string
	var hasInbound, wroteAgain bool
	var authorName, authorSeatName *string
	var authorID, markedBy *ids.UUID
	var companyFacts, nextTask []byte
	var clock leadClock

	dests := []any{
		&id, &l.FullName, &l.Salutation, &email, &l.Phone, &l.Title, &l.CompanyName, &l.CandidateCompanyKey,
		&l.LinkedinUrl, &status, &l.Score, &l.ScoreOverrideReason, &l.ScoreComputed, &refs.owner, &refs.project, &refs.product, &l.SourceSystem, &l.SourceId,
		&refs.promoted, &l.PromotedAt, &refs.mergedInto, &refs.fromContact, &l.Source, &l.CapturedBy,
		&authorID, &authorName, &authorSeatName,
		&version, &l.CreatedAt, &l.UpdatedAt, &l.ArchivedAt,
		&l.RoutedAt, &clock.arrived, &clock.handlers, &l.FirstResponseAt, &l.ColleagueTestAt, &markedBy, &l.WebFormName, &l.Origin, &l.OriginDetail, &l.OriginLabel, &refs.disqualifyReason, &l.DisqualifyNote, &l.DisqualifyReason,
		&statusSetBy, &refs.qualifiedDeal, &evidence,
		&l.LastActivityAt, &lastActivityPrecision,
		pgtype.CompositeFields{&openTasks, &nextTask, &l.NextTaskDueAt},
		&l.ScoreReason, &l.LegalHold, &l.LeadFlow, &hasInbound, &wroteAgain, &refs.company,
		&l.Industry, &companyFacts, &refs.partner, &l.PartnerAcceptedAt, &l.PartnerAcceptedBy, assessment.scan(),
	}
	cf := storekit.ScanDests(active)
	if err := row.Scan(append(append(dests, cf...), extra...)...); err != nil {
		return l, err
	}
	if values := storekit.ExtractValues(active, cf); len(values) > 0 {
		l.AdditionalProperties = values
	}

	l.Id = openapi_types.UUID(id)
	l.FirstResponseMarkedBy = (*openapi_types.UUID)(markedBy)
	refs.applyTo(&l)
	if err := scanLeadCompanyFacts(&l, companyFacts); err != nil {
		return l, err
	}
	if err := nameNextTask(&l, nextTask, reader); err != nil {
		return l, err
	}
	if err := applyQualification(&l, statusSetBy, evidence); err != nil {
		return l, err
	}
	if email != nil {
		e := openapi_types.Email(*email)
		l.Email = &e
	}
	l.Status = commonapi.LeadStatus(status)
	assessment.apply(&l, refs.mergedInto != nil, now)
	l.Version = &version
	l.OpenTaskCount = &openTasks
	if lastActivityPrecision != nil {
		l.LastActivityPrecision = new(commonapi.OccurredPrecision(*lastActivityPrecision))
	}
	l.ReplyDue = new(wroteAgain || hasInbound && l.ArchivedAt == nil && refs.mergedInto == nil && LeadStatus(status).Open() && l.FirstResponseAt == nil)
	if !hasInbound {
		policy.enabled = false
	}
	l.ArrivedAt = &clock.arrived
	l.SlaDeadlineAt, l.SlaState = leadSLAFields(now, policy, clock, l.FirstResponseAt, l.ArchivedAt)
	l.Author = sourceAuthorOf(authorID, authorSeatName, authorName, l.SourceSystem)
	l.ImportedFrom = provenance.ImportedFrom(l.SourceSystem)
	return l, nil
}

// applyQualification sets who decided the lead's status and the evidence the
// decision stored, when either is there.
func applyQualification(l *commonapi.Lead, statusSetBy *string, evidence []byte) error {
	if statusSetBy != nil {
		setBy := commonapi.LeadStatusSetBy(*statusSetBy)
		l.StatusSetBy = &setBy
	}
	if len(evidence) == 0 {
		return nil
	}
	var ev commonapi.LeadQualificationEvidence
	if err := json.Unmarshal(evidence, &ev); err != nil {
		return fmt.Errorf("decode qualification evidence for lead %s: %w", l.Id, err)
	}
	l.QualificationEvidence = &ev
	return nil
}

func (v leadAssessment) apply(l *commonapi.Lead, merged bool, now time.Time) {
	l.LastInboundAt, l.LastInboundPrecision = v.inbound, v.inboundPrecision
	if len(v.inboundIDs) > 0 {
		l.LastInboundId = new(openapi_types.UUID(v.inboundIDs[0]))
	}
	if state := v.status(l.CreatedAt, now); state != "" && l.ArchivedAt == nil && !merged && LeadStatus(l.Status).Open() {
		l.AssessmentStatus = &state
	}
}

const leadScoreReasonSQL = `(array_agg(factor.value->>'factor'
          ORDER BY (factor.value->>'factor' = 'readiness_limit'), abs((factor.value->>'points')::numeric) DESC, factor.position))[1]`

const leadScoreFactorsSQL = `
	   FROM LATERAL (
	     SELECT factors FROM lead_score_history
	      WHERE lead_id = lead.id
	      ORDER BY computed_at DESC, id DESC LIMIT 1
	   ) history
	   CROSS JOIN LATERAL jsonb_array_elements(
	     CASE WHEN jsonb_typeof(history.factors) = 'array' THEN history.factors ELSE '[]'::jsonb END
	   ) WITH ORDINALITY factor(value, position)
	  WHERE jsonb_typeof(factor.value->'factor') = 'string'
	    AND jsonb_typeof(factor.value->'points') = 'number'`
