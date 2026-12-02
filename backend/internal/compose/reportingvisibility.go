// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/introductions"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type reportingVisibilityKey struct {
	table  string
	metric crmcontracts.ReportingMetricID
	money  bool
}

func factVisibilityKey(fact reporting.Fact) reportingVisibilityKey {
	return reportingVisibilityKey{table: fact.SourceType, metric: fact.Metric, money: fact.SourceType == string(recordTypeDeal) && fact.Metric != reportingClosedWinRate && fact.Metric != reportingStageAge}
}

func (a reportingAuthority) Visible(ctx context.Context, tx pgx.Tx, owners reporting.MeasurableOwners, frame crmcontracts.ReportingContext, facts []reporting.Fact) ([]reporting.Fact, bool, error) {
	if _, ok := principal.Actor(ctx); !ok {
		return nil, false, apperrors.ErrPermissionDenied
	}
	thin, err := frozenPopulationBelowFloor(ctx, tx, frame, owners)
	if err != nil || thin {
		return []reporting.Fact{}, thin, err
	}
	return a.visibleFacts(ctx, tx, owners, facts)
}

// visibleFacts narrows facts to the records and owners this reader may see.
func (a reportingAuthority) visibleFacts(ctx context.Context, tx pgx.Tx, owners reporting.MeasurableOwners, facts []reporting.Fact) ([]reporting.Fact, bool, error) {
	markOwnerWithheld(owners, facts)
	facts, lone, err := withoutLoneColleagueMetrics(ctx, tx, facts)
	if err != nil {
		return nil, false, err
	}
	groups := map[reportingVisibilityKey][]ids.UUID{}
	for _, fact := range facts {
		if fact.SourceType != reportingForecastProjection {
			key := factVisibilityKey(fact)
			groups[key] = append(groups[key], fact.SourceID)
		}
	}
	visible := map[reportingVisibilityKey]map[ids.UUID]bool{}
	for key, sourceIDs := range groups {
		allowed, err := reportingVisibleSources(ctx, tx, key, sourceIDs)
		if err != nil {
			return nil, false, err
		}
		visible[key] = allowed
	}
	leads, err := a.visibleSourceLeads(ctx, tx, facts)
	if err != nil {
		return nil, false, err
	}
	out := make([]reporting.Fact, 0, len(facts))
	projections := []reporting.Fact{}
	withheld := false
	for _, fact := range facts {
		if fact.SourceType == reportingForecastProjection {
			projections = append(projections, fact)
			continue
		}
		if !visible[factVisibilityKey(fact)][fact.SourceID] || !leadAdmits(fact, leads) {
			withheld = true
			continue
		}
		out = append(out, fact)
	}
	return a.visibleForecastProjections(ctx, tx, out, projections, withheld || lone)
}

// visibleSourceLeads answers, per metric, which of the leads that facts were
// derived from this reader may see. A company fact is as visible as the lead
// behind it, as it is on a live evaluation.
func (reportingAuthority) visibleSourceLeads(ctx context.Context, tx pgx.Tx, facts []reporting.Fact) (map[crmcontracts.ReportingMetricID]map[ids.UUID]bool, error) {
	via := map[crmcontracts.ReportingMetricID][]ids.UUID{}
	for _, fact := range facts {
		if fact.ViaID != nil {
			via[fact.Metric] = append(via[fact.Metric], *fact.ViaID)
		}
	}
	out := map[crmcontracts.ReportingMetricID]map[ids.UUID]bool{}
	for metric, leads := range via {
		allowed, err := reportingVisibleSources(ctx, tx, reportingVisibilityKey{table: string(recordTypeLead), metric: metric}, leads)
		if err != nil {
			return nil, err
		}
		out[metric] = allowed
	}
	return out, nil
}

func reportingVisibleSources(ctx context.Context, tx pgx.Tx, key reportingVisibilityKey, sourceIDs []ids.UUID) (map[ids.UUID]bool, error) {
	out := map[ids.UUID]bool{}
	object := key.table
	switch key.table {
	case string(recordTypeDeal), string(recordTypeActivity), string(recordTypeLead), string(recordTypeCompany):
	case "sdr_handoff":
		object = reportingCreditObject
	case introductions.Table:
		object = introductions.Object
	default:
		return nil, apperrors.ErrInvalidArgument
	}
	if !auth.Allows(ctx, object, principal.ActionRead) {
		return out, nil
	}
	var b reportingBindings
	clause, err := reportingSourceScope(ctx, tx, key, &b)
	if err != nil {
		return nil, err
	}
	// Credit grants reveal the frozen fact alone; source links and names were
	// omitted at capture, so ownership transfer cannot erase the SDR's credit.
	query := "SELECT source.id FROM " + pgx.Identifier{key.table}.Sanitize() + " source WHERE source.id=ANY(" + b.add(sourceIDs) + ") AND " + clause
	rows, err := tx.Query(ctx, query, b.values...)
	if err != nil {
		return nil, err
	}
	allowed, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, err
	}
	for _, id := range allowed {
		out[id] = true
	}
	return out, nil
}

func (a reportingAuthority) visibleForecastProjections(ctx context.Context, tx pgx.Tx, out, projections []reporting.Fact, withheld bool) ([]reporting.Fact, bool, error) {
	for _, fact := range projections {
		if withheld || fact.Scope == nil || !auth.Allows(ctx, objectForecast, principal.ActionRead) {
			withheld = true
			continue
		}
		if _, err := a.Scope(ctx, tx, *fact.Scope, false); err != nil {
			if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
				withheld = true
				continue
			}
			return nil, false, err
		}
		out = append(out, fact)
	}
	return out, withheld, nil
}

func reportingSourceScope(ctx context.Context, tx pgx.Tx, key reportingVisibilityKey, b *reportingBindings) (string, error) {
	clause := sqlUnnarrowed
	var err error
	switch key.table {
	case string(recordTypeActivity):
		clause, err = auth.ActivityContentClause(ctx, "source", b.arg)
	case string(recordTypeDeal), string(recordTypeLead), string(recordTypeCompany):
		clause, err = auth.ScopeClauseFor(ctx, key.table, "source", b.arg)
	case introductions.Table:
		clause, err = introductions.ReadableSQL(ctx, "source", b.arg)
	}
	if err != nil {
		return "", err
	}
	if clause == "" {
		clause = sqlUnnarrowed
	}
	if key.table == string(recordTypeDeal) {
		fields, _, err := reportingFieldScope(ctx, tx, string(recordTypeDeal), "source", reportingDealFields(key.metric), b)
		if err != nil {
			return "", err
		}
		clause += " AND " + fields
	}
	if key.table == string(recordTypeLead) || key.table == string(recordTypeCompany) {
		fields := reportingLeadFields(key.metric)
		if key.table == string(recordTypeCompany) {
			fields = []string{companyDisplayName}
		}
		scoped, _, err := reportingFieldScope(ctx, tx, key.table, "source", fields, b)
		if err != nil {
			return "", err
		}
		clause += " AND " + scoped
	}
	if key.table == string(recordTypeActivity) {
		fields, _, err := reportingFieldScope(ctx, tx, string(recordTypeActivity), "source", reportingMeetingFields(), b)
		if err != nil {
			return "", err
		}
		clause += " AND " + fields
	}
	if key.money {
		mask, masked, err := auth.MaskExcludedClause(ctx, tx, string(recordTypeDeal), "amount_minor", "source", b.arg)
		if err != nil {
			return "", err
		}
		if masked && mask != "" {
			clause += " AND " + mask
		}
	}
	return clause, nil
}

// markOwnerWithheld sets OwnerWithheld on every fact whose owner falls
// outside the owners the reader may measure. Live readings and frozen editions
// share this rule. A total counts the fact and an owner breakdown skips it. A
// fact with no owner names no owner, so nothing is withheld on it.
func markOwnerWithheld(owners reporting.MeasurableOwners, facts []reporting.Fact) {
	if owners.Every {
		return
	}
	for i := range facts {
		facts[i].OwnerWithheld = !facts[i].OwnerID.IsZero() && !owners.Includes(facts[i].OwnerID)
	}
}

// leadAdmits holds a lead-derived fact to the lead it came from. A company
// fact of account progression with no lead recorded fails closed.
func leadAdmits(fact reporting.Fact, leads map[crmcontracts.ReportingMetricID]map[ids.UUID]bool) bool {
	if fact.ViaID == nil {
		return fact.Metric != reportingAccountProgression || fact.SourceType != string(recordTypeCompany)
	}
	return leads[fact.Metric][*fact.ViaID]
}
