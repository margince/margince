// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"math"
	"math/big"
	"slices"

	"github.com/margince/margince/backend/internal/compose/analyticsquery"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func metricFacts(facts []reporting.Fact, metric commonapi.ReportingMetricID, contextID string) []reporting.Fact {
	out := []reporting.Fact{}
	for _, fact := range facts {
		if fact.Metric == metric && fact.ContextID == contextID {
			out = append(out, fact)
		}
	}
	return out
}

func metricSum(facts []reporting.Fact) (*float64, int64, bool) {
	exact := new(big.Int)
	sum := 0.0
	priced := int64(0)
	for _, fact := range facts {
		if fact.Row.Value == nil {
			continue
		}
		priced++
		if fact.Money != nil {
			exact.Add(exact, big.NewInt(*fact.Money))
		} else {
			sum += *fact.Row.Value
		}
	}
	if !exact.IsInt64() || exact.Cmp(big.NewInt(reportingExactInteger)) > 0 || exact.Cmp(big.NewInt(-reportingExactInteger)) < 0 {
		return nil, priced, false
	}
	sum += float64(exact.Int64())
	if math.Abs(sum) > float64(reportingExactInteger) || math.IsNaN(sum) || math.IsInf(sum, 0) {
		return nil, priced, false
	}
	return &sum, priced, true
}

func projectReportingMetric(def commonapi.ReportingMetricDefinition, frame commonapi.ReportingContext, facts []reporting.Fact, coverage commonapi.ReportingCoverage) commonapi.ReportingMetric {
	contextID := reportingInterval
	if def.TemporalBasis == reportingStateAt {
		contextID = reportingState
	}
	out := commonapi.ReportingMetric{Id: def.Id, Version: def.Version, Unit: def.Unit, Coverage: coverage, Evidence: commonapi.ReportingEvidenceRef{Metric: def.Id, ContextId: contextID}}
	if out.Unit == reportingMoney {
		out.Unit = frame.Currency
	}
	if coverage.Status != "ok" && coverage.Status != reportingPartial {
		return out
	}
	cohort := metricFacts(facts, def.Id, contextID)
	count := int64(len(cohort))
	out.Coverage.EligibleCount = &count
	sum, priced, exact := metricSum(cohort)
	out.Coverage.PricedCount = &priced
	if !exact {
		out.Coverage.Status = reportingUnavailable
		reason := reporting.ExplanationCopy(frame).Say(reportingWords.Range)
		out.Coverage.Reason = &reason
		return out
	}
	out.Value = sum
	if priced < count {
		out.Coverage.Status = reportingPartial
		reason := reporting.ExplanationCopy(frame).Say(reportingWords.Unpriced)
		out.Coverage.Reason = &reason
	}
	if count == 0 && coverage.Status == "ok" {
		out.Coverage.Status = "no_data"
	}
	projectMetricValue(&out, def.Id, facts, cohort, coverage)
	if def.SupportsTarget {
		out.TargetActual, _, _ = metricSum(metricFacts(facts, def.Id, reportingTarget))
	}
	return out
}

// projectMetricValue replaces the summed value with the one a metric reads
// differently: a landing, a rate, a median or a share.
func projectMetricValue(out *commonapi.ReportingMetric, metric commonapi.ReportingMetricID, facts, cohort []reporting.Fact, coverage commonapi.ReportingCoverage) {
	switch metric {
	case reportingForecastLanding:
		landing := metricFacts(facts, metric, reportingForecastLanding)
		if len(landing) == 1 {
			out.Value = landing[0].Row.Value
		}
		low, high := metricFacts(facts, metric, forecastRangeLowContext), metricFacts(facts, metric, forecastRangeHighContext)
		if len(low) == 1 && len(high) == 1 {
			out.RangeLowMinor, out.RangeHighMinor = low[0].Money, high[0].Money
		}
		out.Coverage.Status = coverage.Status
	case reportingClosedWinRate:
		projectClosedRate(out, cohort)
	case reportingStageAge, reportingLeadFirstResponse:
		out.Value = metricPercentile(cohort, .5)
		if out.Value == nil {
			out.Coverage.Status = reportingInsufficientSample
		}
	case reportingLeadsPromoted:
		projectShare(out, cohort, func(fact reporting.Fact) bool { return fact.Row.Value != nil && *fact.Row.Value == 1 })
	case reportingPartnerActivity:
		projectShare(out, cohort, func(fact reporting.Fact) bool { return fact.GroupKey == partnerActiveGroup })
	case reportingStageConversion, reportingLeadCohortOutcomes, reportingAccountProgression:
		projectCohortRate(out, cohort)
	case reportingSourceQuality:
		projectShare(out, cohort, func(fact reporting.Fact) bool { return fact.Row.Value != nil && *fact.Row.Value == 1 })
	}
}

func projectClosedRate(out *commonapi.ReportingMetric, facts []reporting.Fact) {
	if len(facts) < analyticsquery.PercentileSampleFloor || out.Coverage.Withheld {
		out.Value = nil
		out.Coverage.Status = reportingInsufficientSample
		return
	}
	won := 0.0
	for _, fact := range facts {
		if fact.Outcome == "won" {
			won++
		}
	}
	count := float64(len(facts))
	out.Numerator = &won
	out.Denominator = &count
	ratio := won / count * 100
	out.Value = &ratio
}

// projectShare reports a count with the population it was counted from. The
// value is how many facts qualify, and the denominator is every fact read.
func projectShare(out *commonapi.ReportingMetric, facts []reporting.Fact, qualifies func(reporting.Fact) bool) {
	qualifying := 0.0
	for _, fact := range facts {
		if qualifies(fact) {
			qualifying++
		}
	}
	count := float64(len(facts))
	out.Value, out.Numerator, out.Denominator = &qualifying, &qualifying, &count
}

func metricPercentile(facts []reporting.Fact, fraction float64) *float64 {
	values := []float64{}
	for _, fact := range facts {
		if fact.Row.Value != nil {
			values = append(values, *fact.Row.Value)
		}
	}
	if len(values) < analyticsquery.PercentileSampleFloor {
		return nil
	}
	slices.Sort(values)
	index := float64(len(values)-1) * fraction
	low := int(math.Floor(index))
	high := int(math.Ceil(index))
	value := values[low] + (values[high]-values[low])*(index-float64(low))
	return &value
}

func projectReportingCharts(out *reporting.Evaluation) {
	for _, block := range out.Result.Selection.Blocks {
		for _, metric := range out.Result.Metrics {
			if block == reportingOwnerAttainment && metric.Id != reportingBookingsWon && slices.Contains(out.Result.Selection.Metrics, commonapi.ReportingMetricID(reportingBookingsWon)) {
				continue
			}
			spec := slices.IndexFunc(reportingMetrics, func(spec metricSpec) bool {
				return spec.definition.Id == metric.Id && slices.Contains(spec.definition.Blocks, block)
			})
			if spec < 0 || block == reportingMetricReading {
				continue
			}
			chart := commonapi.ReportingChart{Kind: block, Metric: metric.Id, Unit: metric.Unit, Coverage: metric.Coverage, ContextId: metric.Evidence.ContextId, Points: []commonapi.ReportingPoint{}}
			if metric.Coverage.Status == reportingUnavailable || metric.Coverage.Status == reportingFailed || metric.Coverage.Status == commonapi.ReportingStatusUnsupported || metric.Coverage.Status == commonapi.ReportingStatusNotConfigured || metric.Coverage.Status == commonapi.ReportingStatusChoosePipeline {
				out.Result.Charts = append(out.Result.Charts, chart)
				continue
			}
			out.Result.Charts = append(out.Result.Charts, withholdChartBeyondExactRange(out, populateReportingChart(out, chart, metric)))
		}
	}
}

// withholdChartBeyondExactRange withholds a chart with a point past the exact
// display range, as a metric past it is withheld. The rest of the evaluation
// still answers. A point drawn at another value than its own is a wrong figure.
func withholdChartBeyondExactRange(out *reporting.Evaluation, chart commonapi.ReportingChart) commonapi.ReportingChart {
	for _, point := range chart.Points {
		if point.Value != nil && math.Abs(*point.Value) > float64(reportingExactInteger) {
			chart.Points = []commonapi.ReportingPoint{}
			chart.Coverage = reportingGap(reportingUnavailable, reporting.ExplanationCopy(out.Result.Context).Say(reportingWords.Range))
			return chart
		}
	}
	return chart
}

func populateReportingChart(out *reporting.Evaluation, chart commonapi.ReportingChart, metric commonapi.ReportingMetric) commonapi.ReportingChart {
	switch chart.Kind {
	case "bookings_trend":
		chart = reportingTrend(out, chart)
	case reportingOwnerAttainment:
		chart = reportingGroups(out, chart, true)
		if metric.Id == reportingBookingsWon && metric.Version == "2" {
			labelUnassignedOwner(out, &chart)
		}
	case "stage_distribution", reportingStageAge:
		chart = reportingGroups(out, chart, false)
	case reportingTargetProgress:
		chart.ContextId = reportingTarget
		chart.Interval = out.Result.Context.TargetInterval
		chart.Points = []commonapi.ReportingPoint{{Key: string(metric.Id), Label: reportingMetricName(reporting.ExplanationCopy(out.Result.Context), metric.Id), Value: metric.TargetActual, Status: metric.Coverage.Status, Evidence: &commonapi.ReportingEvidenceRef{Metric: metric.Id, ContextId: reportingTarget}}}
	case reportingSdrOutcomes:
		chart = reportingWeekly(out, chart)
	case "forecast_support":
		chart = reportingForecastChart(out, chart)
	case reportingBreakdown:
		chart = reportingBreakdownChart(out, chart, metric)
	case reportingStageCohort:
		chart = reportingStageCohortChart(out, chart)
	case reportingLeadCohort:
		chart = reportingLeadCohortChart(out, chart)
	case reportingAccountCohort:
		chart = reportingAccountCohortChart(out, chart)
	case reportingSourceQualityBlock:
		chart = reportingSourceQualityChart(out, chart)
	case reportingPipelineMovement:
		chart.Coverage = commonapi.ReportingCoverage{Status: reportingUnavailable}
		reason := reporting.ExplanationCopy(out.Result.Context).Say(reportingWords.Collecting)
		chart.Coverage.Reason = &reason
	}
	return chart
}

// labelUnassignedOwner names the point that groups deals with no owner.
func labelUnassignedOwner(out *reporting.Evaluation, chart *commonapi.ReportingChart) {
	for index := range chart.Points {
		if chart.Points[index].Key == ids.Nil.String() {
			chart.Points[index].Label = reporting.ExplanationCopy(out.Result.Context).Say(reportingLabelWords.Unassigned)
		}
	}
}
