// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/reportingcsv"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestReportingCSVNamesACurrencyOnlyForMoney(t *testing.T) {
	sales, leads := float64(2160000), float64(12)
	var evaluation commonapi.ReportingEvaluation
	evaluation.Context.Currency = "EUR"
	evaluation.Context.EvaluatedAt = time.Date(2026, 9, 24, 13, 0, 0, 0, time.UTC)
	evaluation.Metrics = []commonapi.ReportingMetric{
		{Id: reportingBookingsWon, Unit: "EUR", Value: &sales},
		{Id: reportingLeadsCreated, Unit: reportingCountUnit, Value: &leads},
	}
	rows := reportingCSVRows(evaluation, reporting.ExplanationCopy(evaluation.Context))
	header := rows[0]
	unit, currency := slices.Index(header, "unit"), slices.Index(header, reportingCurrency)
	if rows[1][unit] != reportingMoney || rows[1][currency] != "EUR" {
		t.Fatalf("money row: %v", rows[1])
	}
	if rows[2][unit] != reportingCountUnit || rows[2][currency] != "" {
		t.Fatalf("count row names a currency: %v", rows[2])
	}
}

// An edition captured in English names its metric as the German reader's
// screen does. The id and a frozen caption stay as written.
func TestAnEditionFileNamesItsMetricsAsTheReadersCatalogDoes(t *testing.T) {
	reader := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{string(recordTypeDeal): {Read: true}}}})
	catalog, err := metricEvaluator{}.Catalog(reader, textlang.German)
	if err != nil {
		t.Fatal(err)
	}
	shown := catalog.Metrics[slices.IndexFunc(catalog.Metrics, func(m commonapi.ReportingMetricDefinition) bool { return m.Id == reportingBookingsWon })].Label
	var edition reportsapi.ReportingEdition
	edition.Evaluation.Context.ProseLanguage = new("en")
	edition.Evaluation.Metrics = []commonapi.ReportingMetric{{Id: reportingBookingsWon, Unit: reportingCountUnit}}
	edition.Evaluation.Charts = []commonapi.ReportingChart{{Metric: reportingBookingsWon, Kind: reportingOwnerAttainment, Points: []commonapi.ReportingPoint{{Key: "k", Label: "Frozen caption"}}}}
	raw, err := editionCSV(edition, langcopy.For(string(textlang.German)))
	if err != nil || shown != "Gewonnener Umsatz" || !strings.Contains(string(raw), "bookings_won,headline,"+shown+",") || !strings.Contains(string(raw), ",Frozen caption,") {
		t.Fatalf("the German reader's file is %q (%v), the catalog says %q", raw, err, shown)
	}
}

// An edition keeps no metric name, so one retired since its capture is named
// as gone in the reader's language, never by its bare id.
func TestReportingCSVNamesARetiredMetricAsGone(t *testing.T) {
	var evaluation commonapi.ReportingEvaluation
	german := string(textlang.German)
	evaluation.Context.ProseLanguage = &german
	evaluation.Metrics = []commonapi.ReportingMetric{{Id: "retired_metric", Unit: reportingCountUnit}}
	rows := reportingCSVRows(evaluation, reporting.ExplanationCopy(evaluation.Context))
	label := slices.Index(rows[0], "label")
	if rows[1][label] != "Kennzahl nicht mehr verfügbar" {
		t.Fatalf("retired metric row %v", rows[1])
	}
}

// A landing by the manager's call keeps its basis in the file. That is the
// measure, the split, the records' projection, the call and the range.
// A legacy reading with no basis writes no measure row at all.
func TestReportingCSVCarriesTheLandingsBasisAndRange(t *testing.T) {
	landing := float64(19_000)
	caveat := commonapi.ForecastLandingCaveat("call_below_actual")
	var evaluation commonapi.ReportingEvaluation
	evaluation.Context.Currency = "EUR"
	metric := commonapi.ReportingMetric{
		Id: reportingForecastLanding, Unit: "EUR", Value: &landing, Coverage: commonapi.ReportingCoverage{Status: "ok"},
		RangeLowMinor: new(int64(15_000)), RangeHighMinor: new(int64(33_500)),
		ForecastBasis: &commonapi.ReportingForecastBasis{
			Landing:   commonapi.ForecastLanding{AmountMinor: 19_000, Measure: "manager_call", WonMinor: 10_000, SystemMinor: new(int64(14_000)), Caveat: &caveat},
			CallMinor: new(int64(19_000)),
		},
	}
	evaluation.Metrics = []commonapi.ReportingMetric{metric}
	rows := reportingCSVRows(evaluation, reporting.ExplanationCopy(evaluation.Context))
	block, label, value, context := slices.Index(rows[0], "block"), slices.Index(rows[0], "label"), slices.Index(rows[0], extractionValueKey), slices.Index(rows[0], "context")
	got := map[string][2]string{}
	for _, row := range rows[1:] {
		if row[block] == reportingForecastBasisBlock {
			got[reportingcsv.IDOf(row[label])] = [2]string{row[value], row[context]}
		}
	}
	want := map[string][2]string{
		"measure": {"", "manager_call"}, "won": {"100.00", reportingForecastBasisBlock}, "remaining": {"0.00", reportingForecastBasisBlock},
		"records_projection": {"140.00", reportingForecastBasisBlock}, "manager_call": {"190.00", reportingForecastBasisBlock},
		"caveat": {"", "call_below_actual"}, "range_low": {"150.00", reportingForecastBasisBlock}, "range_high": {"335.00", reportingForecastBasisBlock},
	}
	if len(got) != len(want) {
		t.Fatalf("basis rows %v, want %v", got, want)
	}
	for key, row := range want {
		if got[key] != row {
			t.Fatalf("basis row %s = %v, want %v", key, got[key], row)
		}
	}
	metric.ForecastBasis = nil
	evaluation.Metrics = []commonapi.ReportingMetric{metric}
	for _, row := range reportingCSVRows(evaluation, reporting.ExplanationCopy(evaluation.Context))[1:] {
		if reportingcsv.IDOf(row[label]) == "measure" {
			t.Fatalf("a reading without a basis wrote a measure row: %v", row)
		}
	}
}

// An owner chart the switch limits to the reader's own row says so on that
// row, with the sentence the page draws under the chart.
func TestReportingCSVCarriesAWithheldChartsFlagAndReason(t *testing.T) {
	sold := float64(4)
	reason := reportingCoverageWords.IndividualOff.En
	var evaluation commonapi.ReportingEvaluation
	evaluation.Metrics = []commonapi.ReportingMetric{{Id: reportingLeadsCreated, Unit: reportingCountUnit, Value: &sold, Coverage: commonapi.ReportingCoverage{Status: "ok"}}}
	evaluation.Charts = []commonapi.ReportingChart{{
		Metric: reportingLeadsCreated, Kind: reportingOwnerAttainment, Unit: reportingCountUnit,
		Coverage: commonapi.ReportingCoverage{Status: "ok", Withheld: true, Reason: &reason},
		Points:   []commonapi.ReportingPoint{{Key: "owner:me", Label: "Me", Value: &sold, Status: "ok"}},
	}}
	rows := reportingCSVRows(evaluation, reporting.ExplanationCopy(evaluation.Context))
	block, withheld, why := slices.Index(rows[0], "block"), slices.Index(rows[0], "withheld"), slices.Index(rows[0], "coverage_reason")
	if withheld < 0 || why < 0 {
		t.Fatalf("header %v has no withheld or coverage_reason column", rows[0])
	}
	for _, row := range rows[1:] {
		want := [2]string{"false", ""}
		if row[block] == string(reportingOwnerAttainment) {
			want = [2]string{"true", reason}
		}
		if got := [2]string{row[withheld], row[why]}; got != want {
			t.Fatalf("row %v says %v, want %v", row, got, want)
		}
	}
}
