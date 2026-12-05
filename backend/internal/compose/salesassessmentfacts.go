// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"time"

	"github.com/margince/margince/backend/internal/compose/salesassessment"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

func assessmentForecastCells(evaluation crmcontracts.ReportingEvaluation, zone *time.Location) []salesassessment.CellIn {
	cells := []salesassessment.CellIn{}
	for _, metric := range evaluation.Metrics {
		if metric.Id != reportingForecastLanding || metric.Value == nil || metric.Coverage.Withheld {
			continue
		}
		cells = append(cells, assessmentForecastMetricCells(evaluation, metric, zone)...)
	}
	return cells
}

func assessmentForecastMetricCells(evaluation crmcontracts.ReportingEvaluation, metric crmcontracts.ReportingMetric, zone *time.Location) []salesassessment.CellIn {
	cells := []salesassessment.CellIn{}
	words := reporting.ExplanationCopy(evaluation.Context)
	label := func(key string) string { return words.Say(assessmentForecastLabels[key]) }
	window := evaluation.Context.Interval
	if metric.ForecastBasis != nil {
		window = metric.ForecastBasis.Period
	}
	add := func(id string, value *float64) {
		if value != nil {
			cells = append(cells, assessmentCell("forecast:"+id, label(id), value, evaluation.Context.Currency, assessmentWindow(window, zone), metric.Coverage))
		}
	}
	if metric.RangeLowMinor != nil {
		value := float64(*metric.RangeLowMinor)
		add("range_low", &value)
	}
	if metric.RangeHighMinor != nil {
		value := float64(*metric.RangeHighMinor)
		add("range_high", &value)
	}
	if comparison := metric.TargetComparison; comparison != nil {
		cells = append(cells, salesassessment.CellIn{ID: "forecast:target_status", Label: label("target_status"), Value: assessmentTargetStatus(string(comparison.Status), words), Coverage: "ok"})
		if comparison.Status == "compared" || comparison.Status == "target_reached" {
			add("target", comparison.Target)
			add("remaining", comparison.Remaining)
			add("gap", comparison.Gap)
		}
	}
	if basis := metric.ForecastBasis; basis != nil {

		cells = append(cells, salesassessment.CellIn{ID: "forecast:basis", Label: label("basis"), Value: assessmentBasis(string(basis.Landing.Measure), words), Coverage: "ok"})
		if basis.OpenPipelineMinor != nil {
			v := float64(*basis.OpenPipelineMinor)
			add("period_pipeline", &v)
		}
		if basis.CallMinor != nil {
			v := float64(*basis.CallMinor)
			add("call", &v)
		}
		for _, count := range []struct {
			key   string
			value *int64
		}{{"eligible", &basis.EligibleCount}, {"included", basis.IncludedCount}, {"fx_missing", &basis.FxMissingCount}} {
			if count.value != nil && (count.key != "fx_missing" || *count.value > 0) {
				v := float64(*count.value)
				cells = append(cells, assessmentCell("forecast:"+count.key, label(count.key), &v, "count", assessmentWindow(window, zone), metric.Coverage))
			}
		}
	}
	return cells
}

func assessmentBasis(basis string, words langcopy.Spoken) string {
	if basis == "manager_call" {
		return words.Say(assessmentForecastLabels["call"])
	}
	if phrase, known := assessmentBasisWords[basis]; known {
		return words.Say(phrase)
	}
	return words.Say(assessmentBasisWords["weighted"])
}

func assessmentTargetStatus(status string, words langcopy.Spoken) string {
	if phrase, known := assessmentTargetStatusWords[status]; known {
		return words.Say(phrase)
	}
	return words.Say(assessmentTargetStatusWords["unmatched"])
}
