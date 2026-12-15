// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

const billsInMonthField = "bills_in_month"

func validBillsInMonth(model *string, month *int) error {
	if month == nil {
		return nil
	}
	if *month < 1 {
		return &BillingShapeError{Field: billsInMonthField, Reason: "Choose month 1 or a later month after work starts."}
	}
	if model == nil || *model != BillingOneTime {
		return &BillingShapeError{Field: billsInMonthField, Reason: "A billing month is only available on a one-time line."}
	}
	return nil
}
