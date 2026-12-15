// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"context"
	"fmt"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// CustomCloseWindow checks the window close_window=custom names, for a reading
// and for a saved report alike. Unlike the reporting interval it may lie in the
// future: it bounds expected close dates.
func CustomCloseWindow(window *crmcontracts.ReportingWindow) (crmcontracts.ReportingWindow, error) {
	return customCloseWindowWithin(window, maxWindowMonths)
}

// CustomCloseWindowFor is CustomCloseWindow for the evaluation running under
// ctx, which may be a goal-year reading.
func CustomCloseWindowFor(ctx context.Context, window *crmcontracts.ReportingWindow) (crmcontracts.ReportingWindow, error) {
	return customCloseWindowWithin(window, windowMonthsFor(ctx))
}

func customCloseWindowWithin(window *crmcontracts.ReportingWindow, months int) (crmcontracts.ReportingWindow, error) {
	if window == nil {
		return crmcontracts.ReportingWindow{}, fmt.Errorf("choose the expected-close window close_window=custom names: %w", apperrors.ErrInvalidArgument)
	}
	if !window.EndAt.After(window.StartAt) || window.EndAt.After(window.StartAt.AddDate(0, months, 0)) {
		return crmcontracts.ReportingWindow{}, fmt.Errorf("choose an expected-close window of up to %s that ends after it starts: %w", monthsInWords(months), apperrors.ErrInvalidArgument)
	}
	return *window, nil
}
