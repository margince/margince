// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/forecasting"
	"github.com/margince/margince/backend/internal/modules/initiatives"
	"github.com/margince/margince/backend/internal/modules/introductions"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

type (
	metricReader func(context.Context, pgx.Tx, commonapi.ReportingContext, commonapi.ReportingFramework, metricEvaluator) ([]reporting.Fact, commonapi.ReportingCoverage, error)
	metricSpec   struct {
		definition commonapi.ReportingMetricDefinition
		object     string
		read       metricReader
	}
)

const reportingCountUnit = "count"
const reportingPercentUnit = "percent"
const reportingDaysUnit = "days"

var reportingMetrics = []metricSpec{
	{commonapi.ReportingMetricDefinition{Id: reportingBookingsWon, Version: "2", Unit: reportingMoney, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{commonapi.ReportingBlockKindBookingsTrend, reportingOwnerAttainment, reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingBookingsWon].En}, string(recordTypeDeal), readReportingBookings},
	{commonapi.ReportingMetricDefinition{Id: reportingClosedWinRate, Version: "2", Unit: reportingPercentUnit, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingMetricReading}, Definition: reportingDefinitionWords[reportingClosedWinRate].En}, string(recordTypeDeal), readReportingOutcomes},
	{commonapi.ReportingMetricDefinition{Id: reportingOpenPipeline, Version: "1", Unit: reportingMoney, TemporalBasis: reportingStateAt, Blocks: []commonapi.ReportingBlockKind{commonapi.ReportingBlockKindStageDistribution, reportingPipelineMovement, reportingMetricReading}, Definition: reportingDefinitionWords[reportingOpenPipeline].En}, string(recordTypeDeal), readReportingOpen},
	{commonapi.ReportingMetricDefinition{Id: reportingStageAge, Version: "1", Unit: reportingDaysUnit, TemporalBasis: reportingStateAt, Blocks: []commonapi.ReportingBlockKind{reportingStageAge, reportingMetricReading}, Definition: reportingDefinitionWords[reportingStageAge].En}, string(recordTypeDeal), readReportingAge},
	{commonapi.ReportingMetricDefinition{Id: reportingQualifiedPipelineCreated, Version: "1", Unit: reportingMoney, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{reportingOwnerAttainment, reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingQualifiedPipelineCreated].En}, string(recordTypeDeal), readReportingQualified},
	{commonapi.ReportingMetricDefinition{Id: reportingMeetingsHeld, Version: "2", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{reportingSdrOutcomes, reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingMeetingsHeld].En}, string(recordTypeActivity), readReportingMeetings},
	{commonapi.ReportingMetricDefinition{Id: reportingAcceptedOpportunities, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{reportingSdrOutcomes, reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingAcceptedOpportunities].En}, reportingCreditObject, readReportingAccepted},
	{commonapi.ReportingMetricDefinition{Id: reportingForecastLanding, Version: "1", Unit: reportingMoney, TemporalBasis: reportingStateAt, Blocks: []commonapi.ReportingBlockKind{commonapi.ReportingBlockKindForecastSupport, reportingMetricReading}, Definition: reportingDefinitionWords[reportingForecastLanding].En}, objectForecast, readReportingForecast},
	{commonapi.ReportingMetricDefinition{Id: reportingLeadsCreated, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingBreakdown, reportingMetricReading}, Definition: reportingDefinitionWords[reportingLeadsCreated].En}, string(recordTypeLead), readReportingLeadsCreated},
	{commonapi.ReportingMetricDefinition{Id: reportingLeadStatusMoves, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingBreakdown, reportingMetricReading}, Definition: reportingDefinitionWords[reportingLeadStatusMoves].En}, string(recordTypeLead), readReportingLeadStatusMoves},
	{commonapi.ReportingMetricDefinition{Id: reportingLeadsPromoted, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{reportingSdrOutcomes, reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingLeadsPromoted].En}, string(recordTypeLead), readReportingLeadsPromoted},
	{commonapi.ReportingMetricDefinition{Id: reportingLeadsQualified, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{reportingSdrOutcomes, reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingLeadsQualified].En}, string(recordTypeLead), readReportingLeadsQualified},
	{commonapi.ReportingMetricDefinition{Id: reportingLeadFirstResponse, Version: "2", Unit: "hours", TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingMetricReading}, Definition: reportingDefinitionWords[reportingLeadFirstResponse].En}, string(recordTypeLead), readReportingLeadFirstResponse},
	{commonapi.ReportingMetricDefinition{Id: reportingLeadsAwaitingResponse, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingMetricReading}, Definition: reportingDefinitionWords[reportingLeadsAwaitingResponse].En}, string(recordTypeLead), readReportingLeadsAwaitingResponse},
	{commonapi.ReportingMetricDefinition{Id: reportingLeadsAwaitingResponseNow, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingStateAt, Blocks: []commonapi.ReportingBlockKind{reportingMetricReading}, Definition: reportingDefinitionWords[reportingLeadsAwaitingResponseNow].En}, string(recordTypeLead), readReportingCurrentUnanswered},
	{commonapi.ReportingMetricDefinition{Id: reportingPartnerPipeline, Version: "1", Unit: reportingMoney, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{reportingBreakdown, reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingPartnerPipeline].En}, string(recordTypeDeal), readReportingPartnerPipeline},
	{commonapi.ReportingMetricDefinition{Id: reportingPartnerWon, Version: "1", Unit: reportingMoney, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingBreakdown, reportingMetricReading}, Definition: reportingDefinitionWords[reportingPartnerWon].En}, string(recordTypeDeal), readReportingPartnerWon},
	{commonapi.ReportingMetricDefinition{Id: reportingPartnerCommission, Version: "1", Unit: reportingMoney, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingBreakdown, reportingMetricReading}, Definition: reportingDefinitionWords[reportingPartnerCommission].En}, objectCommission, readReportingPartnerCommission},
	{commonapi.ReportingMetricDefinition{Id: reportingPartnerActivity, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingStateAt, Blocks: []commonapi.ReportingBlockKind{reportingBreakdown, reportingMetricReading}, Definition: reportingDefinitionWords[reportingPartnerActivity].En}, objectPartner, readReportingPartnerActivity},
	{commonapi.ReportingMetricDefinition{Id: reportingStageConversion, Version: "1", Unit: reportingPercentUnit, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingStageCohort, reportingMetricReading}, Definition: reportingDefinitionWords[reportingStageConversion].En}, string(recordTypeDeal), readReportingStageConversion},
	{commonapi.ReportingMetricDefinition{Id: reportingLeadCohortOutcomes, Version: "1", Unit: reportingPercentUnit, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingLeadCohort, reportingMetricReading}, Definition: reportingDefinitionWords[reportingLeadCohortOutcomes].En}, string(recordTypeLead), readReportingLeadCohort},
	{commonapi.ReportingMetricDefinition{Id: reportingAccountProgression, Version: "1", Unit: reportingPercentUnit, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingAccountCohort, reportingMetricReading}, Definition: reportingDefinitionWords[reportingAccountProgression].En}, string(recordTypeLead), readReportingAccountProgression},
	{commonapi.ReportingMetricDefinition{Id: reportingSourceQuality, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingSourceQualityBlock, reportingMetricReading}, Definition: reportingDefinitionWords[reportingSourceQuality].En}, string(recordTypeLead), readReportingSourceQuality},
	{commonapi.ReportingMetricDefinition{Id: reportingBookingsMix, Version: "1", Unit: reportingMoney, TemporalBasis: reportingEventPeriod, Blocks: []commonapi.ReportingBlockKind{reportingBreakdown, reportingMetricReading}, Definition: reportingDefinitionWords[reportingBookingsMix].En}, string(recordTypeDeal), readReportingBookingsMix},
	{commonapi.ReportingMetricDefinition{Id: reportingQualifiedOpportunitiesCreated, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingQualifiedOpportunitiesCreated].En}, string(recordTypeDeal), readReportingQualifiedCount},
	{commonapi.ReportingMetricDefinition{Id: reportingInitiativePipeline, Version: "1", Unit: reportingMoney, TemporalBasis: reportingStateAt, Blocks: []commonapi.ReportingBlockKind{reportingBreakdown, reportingMetricReading}, Definition: reportingDefinitionWords[reportingInitiativePipeline].En}, string(recordTypeDeal), readReportingInitiativePipeline},
	{commonapi.ReportingMetricDefinition{Id: reportingIntroductionsMade, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingIntroductionsMade].En}, introductions.Object, readReportingIntroductionsMade},
	{commonapi.ReportingMetricDefinition{Id: reportingMeetingsBookedForColleagues, Version: "1", Unit: reportingCountUnit, TemporalBasis: reportingEventPeriod, SupportsTarget: true, Blocks: []commonapi.ReportingBlockKind{reportingTargetProgress, reportingMetricReading}, Definition: reportingDefinitionWords[reportingMeetingsBookedForColleagues].En}, string(recordTypeActivity), readReportingMeetingsBooked},
}

// reportingPresets are the selections the Analytics screen opens on. A preset
// names metrics and charts only: each metric's meaning and read grant stay in
// reportingMetrics.
var reportingPresets = []commonapi.ReportingPreset{
	{Id: commonapi.ReportingPresetIdSales, Metrics: []commonapi.ReportingMetricID{reportingBookingsWon, reportingClosedWinRate, reportingOpenPipeline, reportingStageAge, reportingQualifiedPipelineCreated, reportingBookingsMix}, Blocks: []commonapi.ReportingBlockKind{commonapi.ReportingBlockKindBookingsTrend, commonapi.ReportingBlockKindStageDistribution, reportingOwnerAttainment, reportingStageAge, reportingBreakdown}},
	{Id: commonapi.ReportingPresetIdSdr, Metrics: []commonapi.ReportingMetricID{reportingMeetingsHeld, reportingAcceptedOpportunities, reportingLeadsPromoted, reportingLeadsQualified, reportingLeadFirstResponse, reportingLeadsAwaitingResponse, reportingLeadsAwaitingResponseNow}, Blocks: []commonapi.ReportingBlockKind{reportingSdrOutcomes, reportingTargetProgress}},
	// A team's prospecting, counted once for the team: the handoff feedback
	// beside it comes from GET /analytics/sdr-team.
	{Id: commonapi.ReportingPresetIdTeam, Metrics: []commonapi.ReportingMetricID{reportingMeetingsHeld, reportingAcceptedOpportunities, reportingLeadsPromoted, reportingLeadsQualified, reportingLeadsAwaitingResponse, reportingLeadsAwaitingResponseNow}, Blocks: []commonapi.ReportingBlockKind{reportingSdrOutcomes, reportingTargetProgress}},
}

// openingSelection answers a request that names no metrics: the sales preset,
// which the Analytics screen opens on and the daily benchmark measures.
//
// The doors kept a copy of this, and it had drifted. The preset gained
// closed_win_rate and qualified_pipeline_created; the copy did not.
//
// TestTheOpeningSelectionIsTheSalesPreset holds that the preset is there.
func openingSelection() reporting.OpeningSelection {
	for _, preset := range reportingPresets {
		if preset.Id == commonapi.ReportingPresetIdSales {
			return reporting.OpeningSelection{Metrics: preset.Metrics, Blocks: preset.Blocks}
		}
	}
	return reporting.OpeningSelection{}
}

// readablePresets narrows each preset to the offered metrics and the charts
// they draw, so the screen's opening request is one the reader may ask.
func readablePresets(offered []commonapi.ReportingMetricDefinition) []commonapi.ReportingPreset {
	out := []commonapi.ReportingPreset{}
	for _, preset := range reportingPresets {
		readable := commonapi.ReportingPreset{Id: preset.Id, Metrics: []commonapi.ReportingMetricID{}, Blocks: []commonapi.ReportingBlockKind{}}
		var drawn []commonapi.ReportingBlockKind
		for _, metric := range offered {
			if slices.Contains(preset.Metrics, metric.Id) {
				readable.Metrics = append(readable.Metrics, metric.Id)
				drawn = append(drawn, metric.Blocks...)
			}
		}
		for _, block := range preset.Blocks {
			if slices.Contains(drawn, block) {
				readable.Blocks = append(readable.Blocks, block)
			}
		}
		if len(readable.Metrics) > 0 {
			out = append(out, readable)
		}
	}
	return out
}

type metricEvaluator struct {
	forecast *forecasting.Store
	// initiatives answers the membership of a selected initiative; nil where
	// no initiative can be selected, as in the weekly figures.
	initiatives *initiatives.Store
	// compared receives what the forecast reader measured for a target
	// comparison. Evaluate gives each evaluation its own.
	compared *forecastCapture
}

// forecastCapture holds the forecast reading of one evaluation.
type forecastCapture struct {
	operands *reporting.ForecastOperands
	basis    *commonapi.ReportingForecastBasis
}

func (metricEvaluator) MetricVersions(metrics []commonapi.ReportingMetricID) reporting.MetricVersions {
	out := reporting.MetricVersions{}
	for _, spec := range reportingMetrics {
		if slices.Contains(metrics, spec.definition.Id) {
			out[spec.definition.Id] = spec.definition.Version
		}
	}
	return out
}

func (metricEvaluator) Catalog(ctx context.Context, language textlang.Lang) (commonapi.ReportingCatalog, error) {
	out := commonapi.ReportingCatalog{Metrics: []commonapi.ReportingMetricDefinition{}}
	for _, spec := range reportingMetrics {
		if (metricEvaluator{}).FeaturesAvailable(ctx, commonapi.ReportingSelection{Metrics: []commonapi.ReportingMetricID{spec.definition.Id}}) && auth.Allows(ctx, spec.object, principal.ActionRead) {
			out.Metrics = append(out.Metrics, reportingMetricMetadata(spec, language))
		}
	}
	out.Presets = readablePresets(out.Metrics)
	views := []commonapi.SalesAssessmentView{commonapi.SalesAssessmentViewSales, commonapi.SalesAssessmentViewProspecting, commonapi.SalesAssessmentViewTeam}
	out.AssessmentViews = &views
	// Team prospecting reads handoffs beside its figures, so a seat that may
	// not read them is not offered the view.
	if !auth.Allows(ctx, contacts.HandoffObject, principal.ActionRead) {
		out.Presets = slices.DeleteFunc(out.Presets, func(preset commonapi.ReportingPreset) bool { return preset.Id == commonapi.ReportingPresetIdTeam })
	}
	return out, nil
}

func (e metricEvaluator) Evaluate(ctx context.Context, tx pgx.Tx, selection commonapi.ReportingSelection, framework commonapi.ReportingFramework, at time.Time) (reporting.Evaluation, error) {
	owners, err := readerMeasurableOwners(ctx, tx)
	if err != nil {
		return reporting.Evaluation{}, err
	}
	frame, err := reportingContext(ctx, tx, selection, framework, owners, at)
	if err != nil {
		return reporting.Evaluation{}, err
	}

	selection.Scope = frame.Scope
	thinTeam, err := populationBelowFloor(ctx, tx, frame.Scope, owners)
	if err != nil {
		return reporting.Evaluation{}, err
	}
	ctx, err = withInitiativeMembers(ctx, tx, e.initiatives, frame)
	if err != nil {
		return reporting.Evaluation{}, err
	}
	e.compared = &forecastCapture{}
	out := reporting.Evaluation{Result: commonapi.ReportingEvaluation{Context: frame, Selection: selection, Metrics: []commonapi.ReportingMetric{}, Charts: []commonapi.ReportingChart{}}, Facts: []reporting.Fact{}}
	for _, spec := range reportingMetrics {
		if !slices.Contains(selection.Metrics, spec.definition.Id) {
			continue
		}
		if err := auth.Require(ctx, spec.object, principal.ActionRead); err != nil {
			return out, err
		}
		// A team too small to hide one colleague's work shows none of its totals.
		if gap, unread := unreadMetric(frame, spec.definition.Id, thinTeam); unread {
			out.Result.Metrics = append(out.Result.Metrics, projectReportingMetric(spec.definition, frame, []reporting.Fact{}, gap))
			continue
		}
		facts, coverage, err := e.readIsolated(ctx, tx, spec, frame, framework)
		if err != nil {
			return out, err
		}
		read := len(facts)
		facts, coverage, err = withholdColleagues(ctx, tx, frame, owners, facts, coverage)
		if err != nil {
			return out, err
		}
		out.Facts = append(out.Facts, facts...)
		out.Result.Metrics = append(out.Result.Metrics, projectReportingMetric(spec.definition, frame, facts, coverage))
		// A failed reading's savepoint rolled its figures back.
		if spec.definition.Id == reportingForecastLanding && coverage.Status != reportingFailed {
			e.attachForecastLanding(&out, read > len(facts))
		}
	}
	projectReportingCharts(&out)
	if err := explainWithheldOwners(ctx, tx, &out); err != nil {
		return out, err
	}
	actions := reportingOverviewActions(out.Result, out.Facts)
	out.Result.OverviewActions = &actions
	return out, e.projectMovementCharts(ctx, tx, frame, &out)
}

// attachForecastLanding puts the forecast comparison behind the landing metric
// just projected, marking it when a colleague's figures were withheld from it.
func (e metricEvaluator) attachForecastLanding(out *reporting.Evaluation, colleagueWithheld bool) {
	out.Forecast = e.compared.operands
	if out.Forecast != nil && colleagueWithheld {
		out.Forecast.ColleagueWithheld = true
	}
	landing := &out.Result.Metrics[len(out.Result.Metrics)-1]
	// The split into won and still to come is one colleague's figure
	// whenever the comparison is withheld for that reason.
	if landing.Value != nil && out.Forecast != nil && !out.Forecast.ColleagueWithheld {
		landing.ForecastBasis = e.compared.basis
	}
}

// projectMovementCharts reads the pipeline movement behind each chart that
// asks for it, each under its own savepoint.
func (e metricEvaluator) projectMovementCharts(ctx context.Context, tx pgx.Tx, frame commonapi.ReportingContext, out *reporting.Evaluation) error {
	for index, chart := range out.Result.Charts {
		// A chart whose metric is withheld whole keeps that coverage, and its
		// movement and the facts behind it are never read.
		if chart.Kind != reportingPipelineMovement || chart.Coverage.Status == reportingFailed || chart.Coverage.Withheld {
			continue
		}
		var projected commonapi.ReportingChart
		var facts []reporting.Fact
		failed, err := underSavepoint(ctx, tx, string(chart.Kind), func(savepoint pgx.Tx) error {
			var err error
			projected, facts, err = e.movementChart(ctx, savepoint, frame, chart)
			return err
		})
		if err != nil {
			return err
		}
		if failed {
			chart.Coverage = calculationFailed(frame)
			chart.Points = []commonapi.ReportingPoint{}
			out.Result.Charts[index] = chart
			continue
		}
		out.Result.Charts[index] = projected
		out.Facts = append(out.Facts, facts...)
	}
	return nil
}

// unreadMetric is the coverage of a metric the evaluation does not read: a
// thin team's, or one that cannot follow the selection's dimensions.
func unreadMetric(frame commonapi.ReportingContext, metric commonapi.ReportingMetricID, thinTeam bool) (commonapi.ReportingCoverage, bool) {
	if thinTeam {
		return belowFloorCoverage(frame), true
	}
	return reportingDimensionGap(frame, metric)
}
