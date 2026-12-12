// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"math/big"
	"time"
)

func monthIndex(day time.Time) int { return day.Year()*12 + int(day.Month()) - 1 }
func firstOfMonth(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// SpreadDealLines uses the commercial engine's net figures, then places payments in months.
func SpreadDealLines(lines []DealLineInput, start, from time.Time, months int) ([]int64, error) {
	out := make([]int64, months)
	for _, line := range lines {
		figures, err := DealLineTotals(line)
		if err != nil {
			return nil, err
		}
		if figures.NetMinor == nil || figures.CommittedNetMinor == nil {
			return nil, &BillingShapeError{Field: lineItemsField, Reason: "Complete the line prices and billing before spreading revenue."}
		}
		for index := range out {
			offset := monthIndex(from) + index - monthIndex(start)
			if !lineBillsInMonth(line, offset) {
				continue
			}
			out[index], err = minorFromBig(new(big.Int).Add(big.NewInt(out[index]), big.NewInt(*figures.NetMinor)), "monthly_revenue", lineItemsField)
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func lineBillsInMonth(line DealLineInput, offset int) bool {
	if offset < 0 || line.BillingModel == nil {
		return false
	}
	if *line.BillingModel == BillingOneTime {
		month := 1
		if line.BillsInMonth != nil {
			month = *line.BillsInMonth
		}
		return month > 0 && offset == month-1
	}
	if *line.BillingModel != BillingRecurring || line.IntervalMonths == nil || *line.IntervalMonths <= 0 || line.IntervalCount == nil {
		return false
	}
	return offset%*line.IntervalMonths == 0 && offset / *line.IntervalMonths < *line.IntervalCount
}
