// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"testing"
	"time"
)

func TestMonthlyBillingKeepsEveryPaymentInItsContractTerm(t *testing.T) {
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	line := recurringDealLine("1", 10000, 1, new(36))
	amounts, err := SpreadDealLines([]DealLineInput{line}, start, start.AddDate(0, -1, 0), 38)
	if err != nil {
		t.Fatal(err)
	}
	for index, amount := range amounts {
		want := int64(10000)
		if index == 0 || index == 37 {
			want = 0
		}
		if amount != want {
			t.Errorf("month %d = %d, want %d", index, amount, want)
		}
	}
}

func TestMilestonesBillOnlyInTheirNamedMonths(t *testing.T) {
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	lines := []DealLineInput{}
	for _, month := range []int{1, 4, 7} {
		line := pricedDealLine("1", 10000, BillingOneTime)
		line.BillsInMonth = &month
		lines = append(lines, line)
	}
	amounts, err := SpreadDealLines(lines, start, start, 9)
	if err != nil {
		t.Fatal(err)
	}
	for index, amount := range amounts {
		want := int64(0)
		if index == 0 || index == 3 || index == 6 {
			want = 10000
		}
		if amount != want {
			t.Errorf("month %d = %d, want %d", index+1, amount, want)
		}
	}
}

func TestIncompleteBillingDoesNotInventAMonthlySpread(t *testing.T) {
	line := pricedDealLine("1", 10000, BillingRecurring)
	if _, err := SpreadDealLines([]DealLineInput{line}, time.Time{}, time.Time{}, 12); err == nil {
		t.Fatal("an unknown term was spread")
	}
}

func TestRevenueWindowKeepsDueMilestonesAndUnknownBilling(t *testing.T) {
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	deal := revenueDeal{Start: &start, Status: "won"}
	line := pricedDealLine("1", 10000, BillingOneTime)
	line.BillsInMonth = new(4)
	if revenueOutsideWindow(deal, []DealLineInput{line}, start, 6) {
		t.Fatal("a due milestone was skipped")
	}
	if !revenueOutsideWindow(deal, []DealLineInput{line}, start.AddDate(0, 6, 0), 6) {
		t.Fatal("a finished milestone stayed in a later window")
	}
	if revenueOutsideWindow(deal, []DealLineInput{pricedDealLine("1", 10000, BillingRecurring)}, start, 6) {
		t.Fatal("incomplete billing was hidden instead of reported")
	}
}
