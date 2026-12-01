// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const (
	targetRetiredSQL = "COALESCE((r.definition->>'retired')::boolean,false)"
	activeTarget     = targetRetiredSQL + "=false"
	targetColumns    = "t.id,r.definition,t.period_start,t.period_end,t.unit,t.revision,t.version,t.created_at"
	targetFrom       = " FROM sales_target t JOIN sales_target_revision r ON r.target_id=t.id AND r.revision=t.revision"
)

func scanTarget(row pgx.Row) (crmcontracts.ReportingTarget, error) {
	var out crmcontracts.ReportingTarget
	err := row.Scan(&out.Id, &out.Definition, &out.Interval.StartAt, &out.Interval.EndAt, &out.Unit, &out.Revision, &out.Version, &out.CreatedAt)
	return out, storedError(err)
}

func (s *Service) target(ctx context.Context, tx pgx.Tx, id ids.UUID, lock bool) (crmcontracts.ReportingTarget, error) {
	var b bindings
	// One target by id answers to the same visibility as the list.
	visible, err := s.targetClause(ctx, tx, &b)
	if err != nil {
		return crmcontracts.ReportingTarget{}, err
	}
	query := "SELECT " + targetColumns + targetFrom + " WHERE " + visible + " AND t.id=" + b.add(id)
	if lock {
		query += " FOR UPDATE OF t"
	}
	out, err := scanTarget(tx.QueryRow(ctx, query, b.values...))
	if err != nil {
		return out, err
	}
	_, err = s.authority.Scope(ctx, tx, out.Definition.Scope, false)
	return out, err
}

// GetTarget checks allocation scope before returning target history.
func (s *Service) GetTarget(ctx context.Context, id ids.UUID) (crmcontracts.ReportingTarget, error) {
	if err := auth.Require(ctx, "sales_target", principal.ActionRead); err != nil {
		return crmcontracts.ReportingTarget{}, err
	}
	var out crmcontracts.ReportingTarget
	err := s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = s.target(ctx, tx, id, false)
		if err != nil {
			return err
		}
		if err := s.targetHistory(ctx, tx, &out); err != nil {
			return err
		}
		owners, err := s.authority.MeasurableOwnerSet(ctx, tx)
		if err != nil {
			return err
		}
		return s.targetAllocation(ctx, tx, owners, &out)
	})
	return out, err
}

func (s *Service) targetClause(ctx context.Context, tx pgx.Tx, b *bindings) (string, error) {
	reach, err := s.targetReach(ctx, tx)
	return reach.clause(b), err
}

// targetReach is which targets a seat reads, resolved once so a read that
// matches many targets asks for the seat's members once. every covers the
// team and company targets; whose owner targets the seat reads is owners.
type targetReach struct {
	every  bool
	owners MeasurableOwners
	teams  []ids.UUID
	floor  TargetFloor
}

func (s *Service) targetReach(ctx context.Context, tx pgx.Tx) (targetReach, error) {
	actor, ok := principal.Actor(ctx)
	if !ok {
		return targetReach{}, apperrors.ErrPermissionDenied
	}
	owners, err := s.authority.MeasurableOwnerSet(ctx, tx)
	if err != nil {
		return targetReach{}, err
	}
	floor, err := s.authority.TargetFloor(ctx, tx)
	if err != nil {
		return targetReach{}, err
	}
	if auth.Unbounded(actor) || actor.Permissions.RowScope == principal.RowScopeAll {
		return targetReach{every: true, owners: owners, floor: floor}, nil
	}
	// Only a seat that reaches every team and owner may set the company's
	// target, so it reads every target it may set.
	every, err := s.writeReaches(ctx, tx, crmcontracts.ReportingScope{Kind: reportingWorkspace})
	if every && !owners.IndividualOff {
		owners.Every = true
	}
	return targetReach{every: every, owners: owners, teams: actor.TeamIDs, floor: floor}, err
}

func (r targetReach) clause(b *bindings) string {
	reach := r.reachClause(b)
	if !r.floor.Applies {
		return reach
	}
	// An allow-list, so a scope kind or team the floor never checked is withheld.
	shown := "t.scope_kind='owner' OR (t.scope_kind='team' AND t.scope_id=ANY(" + b.add(r.floor.Teams) + "))"
	if r.floor.Workspace {
		shown += " OR t.scope_kind='workspace'"
	}
	return "(" + reach + " AND (" + shown + "))"
}

func (r targetReach) reachClause(b *bindings) string {
	if r.every && r.owners.Every {
		return "TRUE"
	}
	owner := "(t.scope_kind='owner' AND t.scope_id=ANY(" + b.add(r.owners.Members) + "))"
	if r.every {
		return "(t.scope_kind<>'owner' OR " + owner + ")"
	}
	return "(t.scope_kind='workspace' OR " + owner + " OR (t.scope_kind='team' AND t.scope_id=ANY(" + b.add(r.teams) + ")))"
}

// writeReaches reports whether the seat may set a target on scope, under the
// reach CreateTarget checks.
func (s *Service) writeReaches(ctx context.Context, tx pgx.Tx, scope crmcontracts.ReportingScope) (bool, error) {
	if !auth.Allows(ctx, "sales_target", principal.ActionCreate) && !auth.Allows(ctx, "sales_target", principal.ActionUpdate) {
		return false, nil
	}
	_, err := s.authority.Scope(ctx, tx, scope, true)
	if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
		return false, nil
	}
	return err == nil, err
}

// TargetFilter selects current target definitions before pagination.
type TargetFilter struct {
	Retired     *bool
	PeriodStart *openapi_types.Date
	// PlanOwned keeps or drops the months a published sales goal plan owns.
	PlanOwned *bool
}

// ListTargets exposes only targets within the reader’s live scope.
func (s *Service) ListTargets(ctx context.Context, after *ids.UUID, limit int, filter TargetFilter) (crmcontracts.ReportingTargetList, error) {
	if err := auth.Require(ctx, "sales_target", principal.ActionRead); err != nil {
		return crmcontracts.ReportingTargetList{}, err
	}
	limit = max(1, min(limit, 100))
	out := crmcontracts.ReportingTargetList{Data: []crmcontracts.ReportingTarget{}}
	err := s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		reach, err := s.targetReach(ctx, tx)
		if err != nil {
			return err
		}
		var b bindings
		where := reach.clause(&b)
		if after != nil {
			where += " AND t.id>" + b.add(*after)
		}
		if filter.Retired != nil {
			where += " AND " + targetRetiredSQL + "=" + b.add(*filter.Retired)
		}
		if filter.PeriodStart != nil {
			// The filter is a local calendar date; t.period_start is its zoned instant.
			where += " AND r.definition->>'period_start'=" + b.add(filter.PeriodStart.Format("2006-01-02"))
		}
		if filter.PlanOwned != nil {
			where += " AND " + planOwnedSQL + "=" + b.add(*filter.PlanOwned)
		}
		query := "SELECT " + targetColumns + targetFrom + " WHERE " + where + " ORDER BY t.id LIMIT " + b.add(limit+1)
		rows, err := tx.Query(ctx, query, b.values...)
		if err != nil {
			return err
		}
		out.Data, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (crmcontracts.ReportingTarget, error) { return scanTarget(row) })
		if err != nil {
			return err
		}
		for i := range out.Data {
			if err := s.targetAllocation(ctx, tx, reach.owners, &out.Data[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if len(out.Data) > limit {
		cursor := out.Data[limit-1].Id.String()
		out.NextCursor = &cursor
		out.Data = out.Data[:limit]
	}
	return out, err
}

// checkedTarget is what validateTarget derived from a valid target input.
type checkedTarget struct {
	interval crmcontracts.ReportingWindow
	unit     string
	metric   crmcontracts.ReportingMetricDefinition
}

func (s *Service) validateTarget(ctx context.Context, tx pgx.Tx, in *crmcontracts.ReportingTargetInput) (checkedTarget, error) {
	if in.Value < 0 || in.Value > values.MaxExactInteger {
		return checkedTarget{}, refuse("value", "out_of_range", "enter a non-negative target")
	}
	if !values.HasVisibleText(in.Reason) {
		return checkedTarget{}, refuse("reason", "required", "enter a revision reason")
	}
	if err := refuseLongReason(in.Reason); err != nil {
		return checkedTarget{}, err
	}
	catalog, err := s.evaluator.Catalog(ctx, textlang.English)
	if err != nil {
		return checkedTarget{}, err
	}
	index := slices.IndexFunc(catalog.Metrics, func(m crmcontracts.ReportingMetricDefinition) bool { return m.Id == in.Metric && m.SupportsTarget })
	if index < 0 {
		return checkedTarget{}, refuse("metric", "unsupported", "this metric does not support targets")
	}
	scope, err := s.authority.Scope(ctx, tx, in.Scope, true)
	if err != nil {
		return checkedTarget{}, refusedField("scope", err)
	}
	in.Scope = scope
	if err := s.authority.Pipeline(ctx, tx, (*ids.UUID)(in.PipelineId)); err != nil {
		return checkedTarget{}, err
	}
	calendar, err := s.calendar(ctx, tx)
	if err != nil {
		return checkedTarget{}, err
	}
	zone, err := location(calendar)
	if err != nil {
		return checkedTarget{}, err
	}
	day := in.PeriodStart.Time
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone)
	interval, err := TargetWindow(crmcontracts.ReportingWindow{StartAt: start, EndAt: start.AddDate(0, 0, 1)}, string(in.PeriodKind), calendar)
	if err != nil {
		return checkedTarget{}, refusedField("period_kind", err)
	}
	if !interval.StartAt.Equal(start) {
		return checkedTarget{}, refuse("period_start", "not_period_start", "the target must start on the first day of its month or fiscal quarter")
	}
	unit := catalog.Metrics[index].Unit
	if unit == "money" {
		unit = calendar.Currency
	}
	return checkedTarget{interval: interval, unit: unit, metric: catalog.Metrics[index]}, nil
}

// CreateTarget records an explicit allocation without inferring child targets.
func (s *Service) CreateTarget(ctx context.Context, in crmcontracts.ReportingTargetInput) (crmcontracts.ReportingTarget, error) {
	if err := requireReadWrite(ctx, "sales_target", principal.ActionCreate); err != nil {
		return crmcontracts.ReportingTarget{}, err
	}
	var out crmcontracts.ReportingTarget
	err := s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := s.refusePlanOwned(ctx, tx, in); err != nil {
			return err
		}
		var err error
		out, err = s.createTargetTx(ctx, tx, in)
		return err
	})
	return out, storedError(err)
}

// createTargetTx writes a new target, for this route and for a sales goal
// plan's publication alike.
func (s *Service) createTargetTx(ctx context.Context, tx pgx.Tx, in crmcontracts.ReportingTargetInput) (crmcontracts.ReportingTarget, error) {
	out := crmcontracts.ReportingTarget{Id: openapi_types.UUID(ids.NewV7()), Definition: in, Revision: 1, Version: 1, CreatedAt: s.now()}
	checked, err := s.validateTarget(ctx, tx, &in)
	if err != nil {
		return out, err
	}
	if err := refuseUnfilteredPipeline(checked.metric, in); err != nil {
		return out, err
	}
	out.Definition = in
	out.Interval = checked.interval
	out.Unit = checked.unit
	var b bindings
	values := []string{b.add(out.Id), b.add(in.Metric), b.add(in.Scope.Kind), b.add(in.Scope.Id), b.add(in.PipelineId), b.add(in.PeriodKind), b.add(out.Interval.StartAt), b.add(out.Interval.EndAt), b.add(out.Unit), b.add(1), b.add(1), b.add(out.CreatedAt)}
	_, err = tx.Exec(ctx, "INSERT INTO sales_target(id,metric,scope_kind,scope_id,pipeline_id,period_kind,period_start,period_end,unit,revision,version,created_at) VALUES ("+strings.Join(values, ",")+")", b.values...)
	if err != nil {
		return out, err
	}
	if err := s.saveTargetRevision(ctx, tx, out); err != nil {
		return out, err
	}
	return out, recordChange(ctx, tx, "sales_target", ids.UUID(out.Id), "create", nil, out)
}

// refuseUnfilteredPipeline refuses a new target on a pipeline its figure ignores.
// Only a create asks, since a stored target can never change its pipeline.
func refuseUnfilteredPipeline(metric crmcontracts.ReportingMetricDefinition, in crmcontracts.ReportingTargetInput) error {
	if in.PipelineId != nil && (metric.AllowedFilters == nil || !slices.Contains(*metric.AllowedFilters, "pipeline")) {
		return refuse("pipeline_id", "not_filterable", "this metric counts every pipeline; save the target without one")
	}
	return nil
}

func (s *Service) saveTargetRevision(ctx context.Context, tx pgx.Tx, target crmcontracts.ReportingTarget) error {
	author, err := actorID(ctx)
	if err != nil {
		return err
	}
	raw, err := encode(target.Definition)
	if err != nil {
		return err
	}
	var b bindings
	values := []string{b.add(target.Id), b.add(target.Revision), b.add(raw), b.add(author)}
	_, err = tx.Exec(ctx, "INSERT INTO sales_target_revision(target_id,revision,definition,created_by) VALUES ("+strings.Join(values, ",")+")", b.values...)
	return err
}

func sameID(left, right *openapi_types.UUID) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

// refuseIdentityChange names the field that differs. A revision keeps its
// target's metric, scope, pipeline and period, and a caller fixing one field
// must not be pointed at another.
func refuseIdentityChange(before crmcontracts.ReportingTarget, in crmcontracts.ReportingTargetInput, interval crmcontracts.ReportingWindow, unit string) error {
	const message = "create a separate target for a different metric, scope, pipeline or period"
	switch {
	case before.Definition.Metric != in.Metric || before.Unit != unit:
		return refuse("metric", "immutable", message)
	case before.Definition.Scope.Kind != in.Scope.Kind || !sameID(before.Definition.Scope.Id, in.Scope.Id):
		return refuse("scope", "immutable", message)
	case !sameID(before.Definition.PipelineId, in.PipelineId):
		return refuse("pipeline_id", "immutable", message)
	case before.Definition.PeriodKind != in.PeriodKind:
		return refuse("period_kind", "immutable", message)
	case !interval.StartAt.Equal(before.Interval.StartAt) || !interval.EndAt.Equal(before.Interval.EndAt):
		return refuse("period_start", "immutable", message)
	}
	return nil
}

// UpdateTarget appends a reasoned revision while preserving prior editions.
func (s *Service) UpdateTarget(ctx context.Context, id ids.UUID, version int64, in crmcontracts.ReportingTargetInput) (crmcontracts.ReportingTarget, error) {
	if err := requireReadWrite(ctx, "sales_target", principal.ActionUpdate); err != nil {
		return crmcontracts.ReportingTarget{}, err
	}
	var out crmcontracts.ReportingTarget
	err := s.store.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := s.refusePlanOwned(ctx, tx, in); err != nil {
			return err
		}
		before, err := s.target(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if before.Version != version {
			return apperrors.ErrVersionSkew
		}
		out, err = s.updateTargetTx(ctx, tx, before, in)
		return err
	})
	return out, err
}

// updateTargetTx writes a target revision. before is the locked
// current target.
func (s *Service) updateTargetTx(ctx context.Context, tx pgx.Tx, before crmcontracts.ReportingTarget, in crmcontracts.ReportingTargetInput) (crmcontracts.ReportingTarget, error) {
	checked, err := s.validateTarget(ctx, tx, &in)
	if err != nil {
		return before, err
	}
	if err := refuseIdentityChange(before, in, checked.interval, checked.unit); err != nil {
		return before, err
	}
	out := before
	out.Definition = in
	out.Revision++
	out.Version++
	var b bindings
	query := "UPDATE sales_target SET revision=" + b.add(out.Revision) + ",version=" + b.add(out.Version) + " WHERE id=" + b.add(out.Id)
	if _, err := tx.Exec(ctx, query, b.values...); err != nil {
		return before, err
	}
	if err := s.saveTargetRevision(ctx, tx, out); err != nil {
		return before, err
	}
	return out, recordChange(ctx, tx, "sales_target", ids.UUID(out.Id), "update", &before, out)
}
