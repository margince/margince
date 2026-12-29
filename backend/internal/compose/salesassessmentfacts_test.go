// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/salesassessment"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestAssessmentMoneyUsesTheCurrencyScale(t *testing.T) {
	for currency, want := range map[string]string{"EUR": "120.50 EUR", "JPY": "12050 JPY", "KWD": "12.050 KWD", "hours": "12050 hours", "ratio": "12050 ratio"} {
		if got := salesassessment.FigureText(12050, currency); got != want {
			t.Errorf("%s: %q, want %q", currency, got, want)
		}
	}
}

func TestAssessmentForecastCellsKeepTheForecastPeriod(t *testing.T) {
	month := commonapi.ReportingWindow{StartAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), EndAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	quarter := commonapi.ReportingWindow{StartAt: month.StartAt.AddDate(0, -1, 0), EndAt: month.EndAt.AddDate(0, 1, 0)}
	value := 1200.0
	low := int64(1000)
	evaluation := commonapi.ReportingEvaluation{Context: commonapi.ReportingContext{Currency: "EUR", Interval: month}, Metrics: []commonapi.ReportingMetric{{Id: reportingForecastLanding, Value: &value, RangeLowMinor: &low, Coverage: commonapi.ReportingCoverage{Status: "ok"}, ForecastBasis: &commonapi.ReportingForecastBasis{Period: quarter}}}}
	cells := assessmentForecastCells(evaluation, time.UTC)
	found := false
	for _, cell := range cells {
		if cell.ID == "forecast:range_low" {
			found = true
		}
		if cell.ID == "forecast:range_low" && cell.Window != "2026-10-01 to 2027-01-01" {
			t.Fatalf("range window: %s", cell.Window)
		}
	}
	if !found {
		t.Fatal("no forecast cells")
	}
	if got := salesassessment.FigureText(1.7, "hours"); got != "1.7 hours" {
		t.Fatalf("response time: %q", got)
	}
}

func TestACandidateAmountIsDisplayedAsACellOfTheSameFigure(t *testing.T) {
	in := salesassessment.Input{
		Cells:      []salesassessment.CellIn{{ID: "metric:open_pipeline", Value: "25000 EUR", Unit: "EUR"}},
		Candidates: []salesassessment.CandidateIn{{ID: "deal-1", Amount: "25000 EUR"}},
	}
	salesassessment.DisplayFigures(&in, string(textlang.English))
	if in.Candidates[0].Display == "" || in.Candidates[0].Display != in.Cells[0].Display {
		t.Fatalf("candidate display %q, want the cell's %q", in.Candidates[0].Display, in.Cells[0].Display)
	}
}
