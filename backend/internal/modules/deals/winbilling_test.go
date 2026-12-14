// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import "testing"

func TestWinBillingUsesTheLineEnginesRounding(t *testing.T) {
	for _, test := range []struct {
		name, model  string
		amount       int64
		months       int
		price, total int64
	}{
		{"full one-time total", BillingOneTime, 360000, 36, 360000, 360000},
		{"monthly", BillingRecurring, 360000, 36, 10000, 360000},
		{"round down", BillingRecurring, 100, 3, 33, 99},
		{"round half up", BillingRecurring, 101, 2, 51, 102},
	} {
		t.Run(test.name, func(t *testing.T) {
			line, total, err := winBillingLine(test.amount, test.months, test.model)
			if err != nil {
				t.Fatal(err)
			}
			if *line.UnitPriceMinor != test.price || total != test.total {
				t.Fatalf("line price/total = %d/%d, want %d/%d", *line.UnitPriceMinor, total, test.price, test.total)
			}
			if test.model == BillingRecurring && (line.IntervalCount == nil || *line.IntervalCount != test.months || line.IntervalMonths == nil || *line.IntervalMonths != 1) {
				t.Fatalf("monthly term = %+v", line)
			}
		})
	}
}

func TestWinBillingRefusesInvalidCommercialAnswers(t *testing.T) {
	for _, test := range []struct {
		amount int64
		months int
		model  string
	}{
		{-1, 12, BillingRecurring}, {100, 0, BillingRecurring}, {100, 1201, BillingRecurring}, {100, 12, "unknown"},
	} {
		if _, _, err := winBillingLine(test.amount, test.months, test.model); err == nil {
			t.Fatalf("accepted %+v", test)
		}
	}
}
