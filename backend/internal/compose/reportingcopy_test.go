// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"encoding/json"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

func TestFrozenReportingKeepsItsExplanationLanguage(t *testing.T) {
	langcopytest.Census(t, map[string]langcopy.Phrase{"nothingSlipsSummary": nothingSlipsSummary})
	for _, language := range []string{"", "en", "de", "vi"} {
		frame := commonapi.ReportingContext{Timezone: "UTC"}
		if language != "" {
			frame.ProseLanguage = &language
		}
		before := commonapi.ReportingEvaluation{Context: frame, Metrics: []commonapi.ReportingMetric{{Id: reportingForecastLanding, Coverage: commonapi.ReportingCoverage{Status: "ok"}}}}
		raw, err := json.Marshal(before)
		if err != nil {
			t.Fatal(err)
		}
		var stored commonapi.ReportingEvaluation
		if err := json.Unmarshal(raw, &stored); err != nil {
			t.Fatal(err)
		}
		evaluator := metricEvaluator{}
		projected, err := evaluator.ProjectFrozen(stored, nil)
		if err != nil {
			t.Fatal(err)
		}
		coverage := projected.Metrics[0].Coverage
		if coverage.Reason == nil || *coverage.Reason != reporting.ExplanationCopy(frame).Say(reportingWords.RestrictedHistory) || !coverage.Withheld || projected.Metrics[0].Value != nil {
			t.Fatalf("%s changed frozen language or access: %+v", language, projected)
		}
	}
}
