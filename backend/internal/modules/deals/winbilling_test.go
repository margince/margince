// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"testing"

	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
)

func TestWinBillingUsesTheLineEnginesRounding(t *testing.T) {
	for _, test := range []struct {
		name, model  string
		amount       int64
		months       int
		price, total int64
	}{
		{"full one-time total", BillingOneTime, 360000, 1, 360000, 360000},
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
		{100, 2, BillingOneTime}, {-1, 12, BillingRecurring}, {100, 0, BillingRecurring}, {100, 1201, BillingRecurring}, {100, 12, "unknown"},
	} {
		if _, _, err := winBillingLine(test.amount, test.months, test.model); err == nil {
			t.Fatalf("accepted %+v", test)
		}
	}
}

func TestBillingAllocations(t *testing.T) {
	priced := dealsapi.DealProduct{AmountMinor: new(int64(30)), ProductName: "Setup"}
	unpriced := dealsapi.DealProduct{ProductName: "Support"}
	for _, tc := range []struct {
		name     string
		products []dealsapi.DealProduct
		prices   []int64
	}{
		{"no products", nil, []int64{100}},
		{"product without amount", []dealsapi.DealProduct{unpriced}, []int64{100}},
		{"partial split", []dealsapi.DealProduct{priced}, []int64{30, 70}},
		{"one missing", []dealsapi.DealProduct{unpriced, priced}, []int64{70, 30}},
		{"ambiguous", []dealsapi.DealProduct{unpriced, unpriced}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := allocateBilling(100, "EUR", tc.products, commercialBillingInput{BillingModel: new(BillingOneTime)})
			if (err != nil) != (tc.prices == nil) || len(plan.lines) != len(tc.prices) {
				t.Fatalf("plan %+v, err %v", plan, err)
			}
			for i, price := range tc.prices {
				if *plan.lines[i].UnitPriceMinor != price || (plan.lines[i].ProductID != nil) != (i < len(tc.products)) {
					t.Fatalf("line %d: %+v", i, plan.lines[i])
				}
			}
		})
	}
}

func TestBillingTermAcrossProducts(t *testing.T) {
	a := DealLineInput{BillingModel: new(BillingRecurring), IntervalMonths: new(3), IntervalCount: new(4)}
	b := DealLineInput{BillingModel: new(BillingRecurring), IntervalMonths: new(1), IntervalCount: new(12)}
	if _, months := dealBilling([]DealLineInput{a, b}); months == nil || *months != 12 {
		t.Fatal("equivalent annual terms differ")
	}
	b.IntervalCount = new(6)
	if model, months := dealBilling([]DealLineInput{a, b}); model == nil || *model != BillingRecurring || months != nil {
		t.Fatal("unequal terms share a length")
	}
	b.BillingModel = new(BillingOneTime)
	if model, months := dealBilling([]DealLineInput{a, b}); model == nil || *model != "mixed" || months != nil {
		t.Fatal("different schedules read alike")
	}
}
