// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import "testing"

func TestForecastUsesBilledThinkingAndCache(t *testing.T) {
	rows, err := Forecasts()
	if err != nil || len(rows) != 39 {
		t.Fatalf("scenarios: %d %v", len(rows), err)
	}
	for _, r := range rows {
		if r.Exits+r.Reused+r.Eligible != r.Inspected || (r.Option == "leave" && (r.USD != 0 || r.PerThousandEligible != nil)) {
			t.Errorf("unbalanced: %+v", r)
		}
		if r.Scenario != "base" || r.Option != "monthly" {
			continue
		}
		// Each escalation bills 900 fresh, 300 cached and 180 output tokens including 60 thinking.
		if r.Arrivals != 110000 || r.Eligible != 59400 || r.Retries != 178 || r.Escalations != 8910 || r.PrivacyChecks != 113740 ||
			r.DecisionMicros != 59400*120 || r.StrongMicros != 9088*2722 || r.PrivacyMicros != 113740*120 || r.USD != 45.514336 {
			t.Fatalf("incorrect monthly bill: %+v", r)
		}
	}
}
