// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/modules/ai"
)

// These scenarios are synthetic capacity assumptions. All percentages use integer counts.
type demand struct {
	Scenario                                            string
	ExitPct, ReusePct, EscalatePct, RetryPct, ReviewPct int
	Input, Cached, Output, Thinking, ExtraSeatPct       int
}

func scenarios() []demand {
	return []demand{
		{"low", 60, 25, 5, 1, 1, 600, 200, 60, 20, 5},
		{"base", 40, 10, 15, 2, 5, 1200, 300, 120, 60, 10},
		{"high", 10, 0, 45, 5, 15, 2400, 0, 240, 160, 30},
	}
}

// Forecast reports gross cost separately from the volume that needs a decision.
type Forecast struct {
	Scenario, Option                                                                  string
	Arrivals, Inspected, Exits, Reused, Eligible, Escalations, Retries, PrivacyChecks int
	DecisionMicros, StrongMicros, PrivacyMicros                                       int64
	USD, PerThousandArrivals                                                          float64
	PerThousandEligible                                                               *float64
	QueueHours, ReviewHours, StoredMB, ReadMB                                         float64
}

func (d demand) estimate(option string, n, pct int, cheap, strong ai.ModelRate) Forecast {
	f := Forecast{Scenario: d.Scenario, Option: option, Arrivals: n, Inspected: n * pct / 100}
	f.Exits = f.Inspected * d.ExitPct / 100
	f.Reused = (f.Inspected - f.Exits) * d.ReusePct / 100
	f.Eligible = f.Inspected - f.Exits - f.Reused
	f.Escalations = f.Eligible * d.EscalatePct / 100
	f.Retries = f.Escalations * d.RetryPct / 100
	f.PrivacyChecks = (f.Inspected - f.Reused) * (100 + d.ExtraSeatPct) / 100
	decision := ai.Usage{TokensIn: d.Input}
	frontier := ai.Usage{TokensIn: d.Input, CachedTokens: d.Cached, TokensOut: d.Output + d.Thinking, ReasoningTokens: d.Thinking}
	f.DecisionMicros = int64(f.Eligible) * ai.PriceCall(decision, cheap)
	f.StrongMicros = int64(f.Escalations+f.Retries) * ai.PriceCall(frontier, strong)
	f.PrivacyMicros = int64(f.PrivacyChecks) * ai.PriceCall(decision, cheap)
	f.USD = float64(f.DecisionMicros+f.StrongMicros+f.PrivacyMicros) / 1e6
	f.PerThousandArrivals = f.USD * 1000 / float64(n)
	if f.Eligible > 0 {
		value := f.USD * 1000 / float64(f.Eligible)
		f.PerThousandEligible = &value
	}
	f.QueueHours = float64(f.Eligible+f.Escalations+f.Retries+f.PrivacyChecks) / (2 * 3600)
	f.ReviewHours = float64(f.Inspected*d.ReviewPct/100) * 30 / 3600
	f.StoredMB = float64(f.Inspected) * 1024 / 1e6
	f.ReadMB = float64(f.Inspected) * 8192 / 1e6
	return f
}

// Forecasts uses one dated rate sheet so the options remain comparable.
func Forecasts() ([]Forecast, error) {
	var cheap, strong ai.ModelRate
	for _, r := range ai.SeedModelRates(time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)) {
		switch {
		case r.Provider == "gemini_decision" && r.ModelID == "gemini-decision-2" && r.Lane == ai.LaneDecisions:
			cheap = r
		case r.Provider == "gemini" && r.ModelID == "gemini-4-hydrogen" && r.Lane == ai.LaneChat:
			strong = r
		}
	}
	if cheap.InputPerMTokMicroUSD <= 0 || strong.InputPerMTokMicroUSD <= 0 || strong.OutputPerMTokMicroUSD <= 0 {
		return nil, errors.New("check the decision and escalation price sheets")
	}
	var rows []Forecast
	for _, d := range scenarios() {
		rows = append(rows, d.estimate("monthly", 50*100*22, 100, cheap, strong))
		for _, n := range []int{30000, 100000, 1000000} {
			for _, option := range []struct {
				name    string
				percent int
			}{{"leave", 0}, {"access", 5}, {"target", 20}, {"full", 100}} {
				rows = append(rows, d.estimate(option.name, n, option.percent, cheap, strong))
			}
		}
	}
	return rows, nil
}
