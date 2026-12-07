// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"
	"slices"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/goalgap"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// comparedMetric is the target a forecast landing stands against: sales won
// in the quarter the landing projects.
const comparedMetric crmcontracts.ReportingMetricID = "bookings_won"

const forecastLanding crmcontracts.ReportingMetricID = "forecast_landing"

// ForecastOperands are the figures of one forecast reading that a target
// comparison rests on, in base-currency minor units. Won, landing and open
// come from the same population, so no deal is in two of them.
type ForecastOperands struct {
	// Quarter is the fiscal quarter the landing projects, half-open.
	Quarter      crmcontracts.ReportingWindow
	Measure      crmcontracts.ReportingTargetComparisonBasis
	LandingMinor int64
	WonMinor     int64
	OpenMinor    int64
	// FxMissingWon marks a won total that a deal with no exchange rate left
	// short; no comparison can stand on it.
	FxMissingWon bool
	// FxMissingOpen marks an open pipeline short in the same way. The won
	// total and the target stay valid, so they are still given.
	FxMissingOpen bool
	// CallOverPipeline marks a manager-call installation read for one
	// pipeline: the call covers every pipeline, so it has no landing here.
	CallOverPipeline bool
	// CallBelowWon marks a manager call below the money already won. The
	// landing then says the quarter falls short while the won total already
	// passes it, and no gap can say both.
	CallBelowWon bool
	// Narrowed marks a population that lost deals to the reader's row scope.
	Narrowed bool
	// ColleagueWithheld marks figures that, with individual performance off,
	// one colleague besides the reader would make up.
	ColleagueWithheld bool
	Operands          crmcontracts.ReportingComparisonOperands
}

// compareForecast places the forecast landing against the target held for
// it. held carries the scope's target for this pipeline and, when a pipeline
// is selected, the scope's whole-pipeline target under whole.
func compareForecast(ctx context.Context, evaluation crmcontracts.ReportingEvaluation, ops *ForecastOperands, held heldTargets) *crmcontracts.ReportingTargetComparison {
	frame := evaluation.Context
	out := &crmcontracts.ReportingTargetComparison{TargetMetric: comparedMetric}
	if ops == nil {
		// The forecast reads no figure over several teams at once.
		if frame.Scope.Kind != crmcontracts.ReportingScopeKindManagedTeams {
			return nil
		}
		return incompatible(out, crmcontracts.ReportingTargetComparisonIncompatibilityScope, oneTeam(ctx, evaluation.Selection))
	}
	if ops.Measure != "" {
		out.Basis, out.Operands = &ops.Measure, &ops.Operands
	}
	if refused := refuseForecast(out, evaluation, *ops); refused != nil {
		return refused
	}
	target, refused := heldTarget(out, evaluation, held)
	if refused != nil {
		return refused
	}
	if ops.FxMissingOpen {
		return withWonAgainstTarget(out, *ops, target)
	}
	measure(out, *ops, target)
	return out
}

// refuseForecast answers the state of a forecast that cannot stand against
// any target, nil when it can. Only this fiscal quarter is compared.
func refuseForecast(out *crmcontracts.ReportingTargetComparison, evaluation crmcontracts.ReportingEvaluation, ops ForecastOperands) *crmcontracts.ReportingTargetComparison {
	switch {
	case !quarterToDate(evaluation, ops.Quarter):
		quarter := evaluation.Selection
		quarter.Period, quarter.TargetBasis, quarter.Interval = reportingThisQuarter, reportingFiscalQuarter, nil
		return incompatible(out, crmcontracts.ReportingTargetComparisonIncompatibilityPeriod, &quarter)
	case ops.CallOverPipeline:
		return incompatible(out, crmcontracts.ReportingTargetComparisonIncompatibilityManagerCallPipeline, withoutPipeline(evaluation.Selection))
	case ops.ColleagueWithheld:
		return withStatus(out, crmcontracts.ReportingTargetComparisonStatusColleagueWithheld)
	case ops.Narrowed:
		return withStatus(out, crmcontracts.ReportingTargetComparisonStatusPartialVisibility)
	case ops.FxMissingWon:
		return withStatus(out, crmcontracts.ReportingTargetComparisonStatusFxMissing)
	case ops.CallBelowWon:
		return withStatus(out, crmcontracts.ReportingTargetComparisonStatusCallBelowWon)
	}
	return nil
}

// withWonAgainstTarget answers fx_missing for an open pipeline short of a
// rate, and still gives the target and the won total, which it does not touch.
func withWonAgainstTarget(out *crmcontracts.ReportingTargetComparison, ops ForecastOperands, target crmcontracts.ReportingTarget) *crmcontracts.ReportingTargetComparison {
	if !fromGoals(target) {
		out.TargetId, out.TargetRevision = &target.Id, &target.Revision
	}
	out.Target, out.Won = money(target.Definition.Value), money(ops.WonMinor)
	return withStatus(out, crmcontracts.ReportingTargetComparisonStatusFxMissing)
}

// NamesOnlyLivePipeline answers whether the selection names the
// installation's one live pipeline, which makes it the same records as every
// pipeline.
func NamesOnlyLivePipeline(frame crmcontracts.ReportingContext) bool {
	return frame.PipelineId != nil && frame.OnlyLivePipeline != nil && *frame.PipelineId == *frame.OnlyLivePipeline
}

// OneOfSeveralPipelines answers whether the selection reads fewer deals than
// every pipeline holds. A figure that covers every pipeline, such as the
// manager's call, is refused for it.
func OneOfSeveralPipelines(frame crmcontracts.ReportingContext) bool {
	return frame.PipelineId != nil && !NamesOnlyLivePipeline(frame)
}

// heldTarget is the target the landing stands against: the one for this
// pipeline. The scope's target over every pipeline is refused when several
// pipelines are live, because it is not split. A target in another currency is refused first,
// whichever of the two it is.
func heldTarget(out *crmcontracts.ReportingTargetComparison, evaluation crmcontracts.ReportingEvaluation, held heldTargets) (crmcontracts.ReportingTarget, *crmcontracts.ReportingTargetComparison) {
	frame := evaluation.Context
	target, ok := held[keyFor(frame.Scope, comparedMetric)]
	whole, wholeHeld := held[wholePipelineKey(frame.Scope)]
	switch {
	case !ok && !wholeHeld:
		return target, withStatus(out, crmcontracts.ReportingTargetComparisonStatusNoTarget)
	case (ok && target.Unit != frame.Currency) || (!ok && whole.Unit != frame.Currency):
		// No selection changes a target's currency; it is set again.
		return target, incompatible(out, crmcontracts.ReportingTargetComparisonIncompatibilityCurrency, nil)
	case !ok && NamesOnlyLivePipeline(frame):
		// With one live pipeline the whole-installation target is this pipeline's.
		return whole, nil
	case !ok:
		return target, incompatible(out, crmcontracts.ReportingTargetComparisonIncompatibilityPipeline, withoutPipeline(evaluation.Selection))
	}
	return target, nil
}

// quarterToDate answers whether the selection reads this fiscal quarter. That
// is this quarter itself, or the custom interval a sent edition pins it to,
// which starts where the quarter does. A month that opens the quarter does not.
func quarterToDate(evaluation crmcontracts.ReportingEvaluation, quarter crmcontracts.ReportingWindow) bool {
	frame := evaluation.Context
	period := evaluation.Selection.Period
	return (period == reportingThisQuarter || period == reportingCustom) && frame.Interval.StartAt.Equal(quarter.StartAt) &&
		frame.TargetInterval != nil && sameWindow(*frame.TargetInterval, quarter)
}

func withStatus(out *crmcontracts.ReportingTargetComparison, status crmcontracts.ReportingTargetComparisonStatus) *crmcontracts.ReportingTargetComparison {
	out.Status = status
	return out
}

// measure fills the figures: the gap to the target, what is left to win and
// how far the open pipeline covers it. Nothing left to win is the target
// reached, never an unbounded coverage.
func measure(out *crmcontracts.ReportingTargetComparison, ops ForecastOperands, target crmcontracts.ReportingTarget) {
	value := target.Definition.Value
	remaining := max(value-ops.WonMinor, 0)
	if !fromGoals(target) {
		out.TargetId, out.TargetRevision = &target.Id, &target.Revision
	}
	out.Target, out.Landing, out.Won = money(value), money(ops.LandingMinor), money(ops.WonMinor)
	out.Gap, out.Remaining, out.OpenPipeline = money(goalgap.Of(value, ops.LandingMinor)), money(remaining), money(ops.OpenMinor)
	out.Status = crmcontracts.ReportingTargetComparisonStatusTargetReached
	if remaining > 0 {
		out.Status = crmcontracts.ReportingTargetComparisonStatusCompared
		out.Coverage = ratio(ops.OpenMinor, remaining)
	}
}

func incompatible(out *crmcontracts.ReportingTargetComparison, why crmcontracts.ReportingTargetComparisonIncompatibility, supported *crmcontracts.ReportingSelection) *crmcontracts.ReportingTargetComparison {
	out.Status, out.Incompatibility, out.SupportedSelection = crmcontracts.ReportingTargetComparisonStatusIncompatible, &why, supported
	return out
}

func withoutPipeline(selection crmcontracts.ReportingSelection) *crmcontracts.ReportingSelection {
	selection.PipelineId = nil
	return &selection
}

// oneTeam is the selection over the first team the reader manages, which the
// forecast reads as one population.
func oneTeam(ctx context.Context, selection crmcontracts.ReportingSelection) *crmcontracts.ReportingSelection {
	actor, ok := principal.Actor(ctx)
	if !ok || len(actor.TeamIDs) == 0 {
		return nil
	}
	team := openapi_types.UUID(slices.MinFunc(actor.TeamIDs, func(a, b ids.UUID) int { return strings.Compare(a.String(), b.String()) }))
	selection.Scope = crmcontracts.ReportingScope{Kind: reportingTeam, Id: &team}
	return &selection
}

func sameWindow(a, b crmcontracts.ReportingWindow) bool {
	return a.StartAt.Equal(b.StartAt) && a.EndAt.Equal(b.EndAt)
}

func money(minor int64) *float64 {
	value := float64(minor)
	return &value
}

func ratio(open, remaining int64) *float64 {
	value := float64(open) / float64(remaining)
	return &value
}
