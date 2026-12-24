// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/weekly"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// countedLeadSQL admits a lead that came in and stands for itself. A merged
// duplicate is its survivor's lead. An archive other than qualification or
// disqualification took the lead back.
// A colleague's test of the website form never came in.
const countedLeadSQL = "l.merged_into_id IS NULL AND l.colleague_test_at IS NULL AND (l.archived_at IS NULL OR l.status IN ('promoted','disqualified'))"

const leadOwnerColumn = "l.owner_id"

// leadLabelSQL labels a lead's row by its name or else its company. The company
// is used only where the seat may read it; otherwise the bound fallback is.
// A reader's field scope already withholds a lead whose name is masked.
func leadLabelSQL(ctx context.Context, tx pgx.Tx, b *reportingBindings, fallback string) (string, error) {
	company := "NULLIF(l.company_name,'')"
	visible, masked, err := auth.MaskExcludedClause(ctx, tx, string(recordTypeLead), companyNameField, "l", b.arg)
	if err != nil {
		return "", err
	}
	if masked {
		company = "NULL"
		if visible != "" {
			company = "CASE WHEN " + visible + " THEN NULLIF(l.company_name,'') END"
		}
	}
	return "COALESCE(NULLIF(l.full_name,'')," + company + "," + fallback + ")", nil
}

func reportingLeadFields(metric crmcontracts.ReportingMetricID) []string {
	fields := []string{fieldOwnerID, reportingStatusField, fieldFullName, fieldCreatedAt}
	switch metric {
	case reportingLeadsCreated:
		fields = append(fields, "origin")
	case reportingLeadsPromoted, reportingLeadsQualified:
		fields = append(fields, "qualified_deal_id", "promoted_at")
	case reportingLeadFirstResponse, reportingLeadsAwaitingResponse, reportingLeadsAwaitingResponseNow:
		fields = append(fields, "first_response_at")
	case reportingLeadCohortOutcomes:
		fields = append(fields, "routed_at")
	case reportingAccountProgression:
		fields = append(fields, "routed_at", "company_id")
	case reportingSourceQuality:
		fields = append(fields, "routed_at", "origin", "qualified_deal_id", "promoted_at")
	}
	return fields
}

// leadMetricScope is what every lead reader narrows by: the picked scope, the
// leads this reader may see, and none whose read columns are withheld. The lead
// cohort narrows the scope by the owner a lead arrived with.
func leadMetricScope(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, metric crmcontracts.ReportingMetricID, b *reportingBindings) (string, bool, error) {
	owner := leadOwnerColumn
	if metric == reportingLeadsQualified {
		owner = "qualified.owner_id"
	}
	if slices.Contains(leadEntryCohortMetrics, metric) {
		owner = leadArrivalOwnerColumn
	}
	_, population, err := analyticsPopulationExpression(ctx, tx, reportingRequested(frame.Scope), owner, b.arg, unownedIsExcluded)
	if err != nil {
		return "", false, err
	}
	if metric == reportingLeadsQualified && population != "" {
		population = "(" + population + " OR NOT qualified.ownership_recorded)"
	}
	rowScope, err := auth.ScopeClauseFor(ctx, string(recordTypeLead), "l", b.arg)
	if err != nil {
		return "", false, err
	}
	fieldScope, withheld, err := reportingFieldScope(ctx, tx, string(recordTypeLead), "l", reportingLeadFields(metric), b)
	if err != nil {
		return "", false, err
	}
	dimensions, err := leadDimensionSQL(ctx, frame, b, "l")
	if err != nil {
		return "", false, err
	}
	return orUnnarrowed(population) + " AND " + orUnnarrowed(rowScope) + " AND NOT " + auth.LeadIsColleagueTestSQL("l") + " AND " + fieldScope + dimensions + initiativeMemberSQL(ctx, b, "l", string(recordTypeLead)), withheld, nil
}

func orUnnarrowed(clause string) string {
	if clause == "" {
		return sqlUnnarrowed
	}
	return clause
}

func noPipelineGap(frame crmcontracts.ReportingContext) crmcontracts.ReportingCoverage {
	return reportingGap("unsupported", reporting.ExplanationCopy(frame).Say(reportingCoverageWords.NoPipeline))
}

func readReportingLeadsCreated(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, _ crmcontracts.ReportingFramework, _ metricEvaluator) ([]reporting.Fact, crmcontracts.ReportingCoverage, error) {
	if frame.PipelineId != nil {
		return nil, noPipelineGap(frame), nil
	}
	var b reportingBindings
	scope, withheld, err := leadMetricScope(ctx, tx, frame, reportingLeadsCreated, &b)
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	said := reporting.ExplanationCopy(frame)
	label, err := leadLabelSQL(ctx, tx, &b, b.add(said.Say(reportingBreakdownLabels.Lead)))
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	query := `SELECT l.id::text,l.id,` + label + `,l.owner_id,COALESCE(u.display_name,''),l.created_at,1::float8,'lead_created',
 'origin:'||COALESCE(l.origin,''),COALESCE(lo.label,` + b.add(said.Say(reportingBreakdownLabels.NoOrigin)) + `)
 FROM lead l LEFT JOIN lead_origin lo ON lo.key=l.origin LEFT JOIN app_user u ON u.id=l.owner_id
 WHERE ` + countedLeadSQL + ` AND l.created_at>=` + b.add(reportingEarliest(frame)) + ` AND l.created_at<` + b.add(frame.EvaluatedAt) + ` AND ` + scope + `
 ORDER BY l.id LIMIT ` + b.add(reportingFactLimit+1)
	return readGroupedFacts(ctx, tx, frame, reportingLeadsCreated, string(recordTypeLead), query, b, withheld)
}

// readReportingLeadStatusMoves counts through weekly.LeadMovesSQL, the rule the
// weekly scorecard counts by, and keeps only the moves it names.
func readReportingLeadStatusMoves(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, _ crmcontracts.ReportingFramework, _ metricEvaluator) ([]reporting.Fact, crmcontracts.ReportingCoverage, error) {
	if frame.PipelineId != nil {
		return nil, noPipelineGap(frame), nil
	}
	var b reportingBindings
	scope, withheld, err := leadMetricScope(ctx, tx, frame, reportingLeadStatusMoves, &b)
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	said := reporting.ExplanationCopy(frame)
	var label strings.Builder
	label.WriteString("CASE m.to_status")
	for _, status := range []crmcontracts.LeadStatus{crmcontracts.LeadStatusContacted, crmcontracts.LeadStatusEngaged, crmcontracts.LeadStatusPromoted, crmcontracts.LeadStatusDisqualified} {
		label.WriteString(" WHEN '" + string(status) + "' THEN " + b.add(said.Say(reportingLeadStatusLabels[status])))
	}
	label.WriteString(" END")
	leads := "(SELECT l.id FROM lead l WHERE " + scope + ") scoped"
	moves := weekly.LeadMovesSQL(leads, b.add(reportingEarliest(frame)), b.add(frame.EvaluatedAt))
	name, err := leadLabelSQL(ctx, tx, &b, b.add(said.Say(reportingBreakdownLabels.Lead)))
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	query := `SELECT m.audit_id::text,l.id,` + name + `,l.owner_id,COALESCE(u.display_name,''),m.occurred_at,1::float8,'lead_status_move',
 'status:'||m.to_status,` + label.String() + `
 FROM (` + moves + `) m JOIN lead l ON l.id=m.lead_id LEFT JOIN app_user u ON u.id=l.owner_id
 WHERE m.move IS NOT NULL ORDER BY m.audit_id LIMIT ` + b.add(reportingFactLimit+1)
	return readGroupedFacts(ctx, tx, frame, reportingLeadStatusMoves, string(recordTypeLead), query, b, withheld)
}

// readReportingLeadsPromoted reads every lead that came in, valued 1 when it
// was qualified into a deal and 0 when not. The cohort is the share's
// denominator and the sum its numerator.
func readReportingLeadsPromoted(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, _ crmcontracts.ReportingFramework, _ metricEvaluator) ([]reporting.Fact, crmcontracts.ReportingCoverage, error) {
	if frame.PipelineId != nil {
		return nil, noPipelineGap(frame), nil
	}
	var b reportingBindings
	scope, withheld, err := leadMetricScope(ctx, tx, frame, reportingLeadsPromoted, &b)
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	said := reporting.ExplanationCopy(frame)
	at := b.add(frame.EvaluatedAt)
	label, err := leadLabelSQL(ctx, tx, &b, b.add(said.Say(reportingBreakdownLabels.Lead)))
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	query := `SELECT l.id::text,l.id,` + label + `,l.owner_id,COALESCE(u.display_name,''),l.created_at,
 CASE WHEN ` + leadQualifiedBySQL(at) + ` THEN 1 ELSE 0 END::float8,'lead_created','',''
 FROM lead l LEFT JOIN app_user u ON u.id=l.owner_id
 WHERE ` + countedLeadSQL + ` AND l.created_at>=` + b.add(reportingEarliest(frame)) + ` AND l.created_at<` + at + ` AND ` + scope + `
 ORDER BY l.id LIMIT ` + b.add(reportingFactLimit+1)
	return readGroupedFacts(ctx, tx, frame, reportingLeadsPromoted, string(recordTypeLead), query, b, withheld)
}

// leadQualifiedBySQL holds for a lead joined to an existing or new deal before at: the
// Leads qualified reading's value, which the team review's members share.
func leadQualifiedBySQL(at string) string {
	return "l.status='promoted' AND l.qualified_deal_id IS NOT NULL AND l.promoted_at<" + at
}

// leadAwaitingBySQL holds for a lead that wrote in, is still open and had no
// first reply before at. It is the rule of Leads still waiting for a reply.
func leadAwaitingBySQL(at string) string {
	return "l.archived_at IS NULL AND (l.first_response_at IS NULL OR l.first_response_at>=" + at + ") AND " + auth.LiveLeadInquiryClause("l")
}

// leadArrivedSQL is the arrival cohort both response readings count from: a
// counted lead no import wrote, which arrived in the window ending at `at`.
func leadArrivedSQL(frame crmcontracts.ReportingContext, b *reportingBindings, at string) string {
	return leadWroteInBetweenSQL(b.add(reportingEarliest(frame)), at)
}

// leadWroteInBetweenSQL is that cohort for the half-open window [start, end).
func leadWroteInBetweenSQL(start, end string) string {
	return countedLeadSQL + " AND " + weekly.NonImportedLeadSQL + " AND " + leadWroteInSQL + ">=" + start + " AND " + leadWroteInSQL + "<" + end
}

// leadArrivedBetweenSQL is the cohort of counted leads, none of them imported,
// that reached their first owner in the half-open window [start, end).
func leadArrivedBetweenSQL(start, end string) string {
	return countedLeadSQL + " AND " + weekly.NonImportedLeadSQL + " AND " + leadArrivalSQL + ">=" + start + " AND " + leadArrivalSQL + "<" + end
}

// leadArrivalSQL is when a lead reached its first owner, else its creation.
const leadArrivalSQL = "COALESCE(l.routed_at,l.created_at)"

// leadWroteInSQL is when a lead first wrote in: the instant the response target
// runs from, whoever has the lead.
var leadWroteInSQL = auth.LeadArrivedAtSQL("l")

// readReportingLeadFirstResponse times each answered lead from when it wrote in
// to its first response, in hours. Nights and weekends count.
func readReportingLeadFirstResponse(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, _ crmcontracts.ReportingFramework, _ metricEvaluator) ([]reporting.Fact, crmcontracts.ReportingCoverage, error) {
	if frame.PipelineId != nil {
		return nil, noPipelineGap(frame), nil
	}
	var b reportingBindings
	scope, withheld, err := leadMetricScope(ctx, tx, frame, reportingLeadFirstResponse, &b)
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	said := reporting.ExplanationCopy(frame)
	at := b.add(frame.EvaluatedAt)
	label, err := leadLabelSQL(ctx, tx, &b, b.add(said.Say(reportingBreakdownLabels.Lead)))
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	query := `SELECT l.id::text,l.id,` + label + `,l.owner_id,COALESCE(u.display_name,''),` + leadWroteInSQL + `,
 GREATEST(EXTRACT(EPOCH FROM (l.first_response_at-` + leadWroteInSQL + `))/3600,0)::float8,'lead_first_response','',''
 FROM lead l LEFT JOIN app_user u ON u.id=l.owner_id
 WHERE ` + leadArrivedSQL(frame, &b, at) + ` AND l.first_response_at<` + at + ` AND ` + scope + `
 ORDER BY l.id LIMIT ` + b.add(reportingFactLimit+1)
	return readGroupedFacts(ctx, tx, frame, reportingLeadFirstResponse, string(recordTypeLead), query, b, withheld)
}

// readReportingLeadsAwaitingResponse counts the leads of the same arrival
// cohort that still owe a first reply when the reading is taken. Each wrote
// in by email, nobody has answered it, and the lead is still open.
func readReportingLeadsAwaitingResponse(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, _ crmcontracts.ReportingFramework, _ metricEvaluator) ([]reporting.Fact, crmcontracts.ReportingCoverage, error) {
	return readUnansweredLeads(ctx, tx, frame, reportingLeadsAwaitingResponse)
}

func readReportingCurrentUnanswered(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, _ crmcontracts.ReportingFramework, _ metricEvaluator) ([]reporting.Fact, crmcontracts.ReportingCoverage, error) {
	return readUnansweredLeads(ctx, tx, frame, reportingLeadsAwaitingResponseNow)
}

func readUnansweredLeads(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, metric crmcontracts.ReportingMetricID) ([]reporting.Fact, crmcontracts.ReportingCoverage, error) {
	if frame.PipelineId != nil {
		return nil, noPipelineGap(frame), nil
	}
	var b reportingBindings
	scope, withheld, err := leadMetricScope(ctx, tx, frame, metric, &b)
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	said := reporting.ExplanationCopy(frame)
	at := b.add(frame.EvaluatedAt)
	label, err := leadLabelSQL(ctx, tx, &b, b.add(said.Say(reportingBreakdownLabels.Lead)))
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	arrived := countedLeadSQL + " AND " + leadWroteInSQL + "<" + at
	if metric != reportingLeadsAwaitingResponseNow {
		arrived = leadArrivedSQL(frame, &b, at)
	}
	query := `SELECT l.id::text,l.id,` + label + `,l.owner_id,COALESCE(u.display_name,''),` + leadWroteInSQL + `,1::float8,'lead_awaiting_response','',''
 FROM lead l LEFT JOIN app_user u ON u.id=l.owner_id
 WHERE ` + arrived + ` AND ` + leadAwaitingBySQL(at) + ` AND ` + scope + `
 ORDER BY l.id LIMIT ` + b.add(reportingFactLimit+1)
	return readGroupedFacts(ctx, tx, frame, metric, string(recordTypeLead), query, b, withheld)
}

// readGroupedFacts scans a reader's rows of key, source, label, owner, owner
// label, instant, value, provenance, group key and group label into facts.
func readGroupedFacts(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, metric crmcontracts.ReportingMetricID, source, query string, b reportingBindings, withheld bool) ([]reporting.Fact, crmcontracts.ReportingCoverage, error) {
	return readGroupedFactsVia(ctx, tx, frame, metric, source, query, b, withheld, noLeadVia)
}

// leadVia says whether a grouped query carries a last column naming the lead a
// fact was derived from.
type leadVia bool

const (
	noLeadVia   leadVia = false
	withLeadVia leadVia = true
)

// readGroupedFactsVia is readGroupedFacts for a query with one more column: the
// lead each fact was derived from, kept on the fact as ViaID.
func readGroupedFactsVia(ctx context.Context, tx pgx.Tx, frame crmcontracts.ReportingContext, metric crmcontracts.ReportingMetricID, source, query string, b reportingBindings, withheld bool, via leadVia) ([]reporting.Fact, crmcontracts.ReportingCoverage, error) {
	rows, err := tx.Query(ctx, query, b.values...)
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	facts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (reporting.Fact, error) {
		fact := reporting.Fact{Metric: metric, SourceType: source}
		var owner *ids.UUID
		targets := []any{&fact.Row.Key, &fact.SourceID, &fact.Row.Label, &owner, &fact.OwnerLabel, &fact.Row.OccurredAt, &fact.Row.Value, &fact.Provenance, &fact.GroupKey, &fact.GroupLabel}
		if via {
			targets = append(targets, &fact.ViaID)
		}
		err := row.Scan(targets...)
		if owner != nil {
			fact.OwnerID = *owner
			fact.Row.OwnerId = ptrUUID(*owner)
		}
		fact.Row.SourceId = ptrUUID(fact.SourceID)
		fact.Row.SourceType = &fact.SourceType
		return fact, err
	})
	if err != nil {
		return nil, crmcontracts.ReportingCoverage{}, err
	}
	if len(facts) > reportingFactLimit {
		return nil, crmcontracts.ReportingCoverage{}, fmt.Errorf("narrow the reporting population before evaluating: %w", apperrors.ErrInvalidArgument)
	}
	if metric == reportingLeadsAwaitingResponseNow {
		for i := range facts {
			facts[i].ContextID = reportingState
			facts[i].SetEvidenceDate(facts[i].Row.OccurredAt)
		}
		return facts, crmcontracts.ReportingCoverage{Status: "ok", Withheld: withheld}, nil
	}
	return reportingCohorts(frame, facts), crmcontracts.ReportingCoverage{Status: "ok", Withheld: withheld}, nil
}
