// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"slices"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
)

// correctionMovedForecast reports whether a correction lowered the deal's
// probability. A correction recorded before deals had their own probability
// names the forecast category it lowered instead.
func correctionMovedForecast(c deals.CorrectionReceipt) bool {
	return slices.Contains(c.Fields, "win_probability_override") || slices.Contains(c.Fields, "forecast_category")
}

// CorrectionValues is the before and after of a close-date correction. A card
// says a date moved only when the correction wrote the date.
func CorrectionValues(c deals.CorrectionReceipt) *commonapi.CloseDateChange {
	change := &commonapi.CloseDateChange{DateChanged: slices.Contains(c.Fields, "expected_close_date"), ForecastChanged: correctionMovedForecast(c)}
	if c.BeforeClose != nil {
		change.Before = c.BeforeClose
	}
	if c.AfterClose != nil {
		change.After = c.AfterClose
	}
	if c.Basis != "" {
		change.Basis = &c.Basis
	}
	if basis := c.EstimateBasis; basis != nil {
		change.EstimateBasis = &commonapi.CloseDateEstimateBasis{WonDeals: basis.WonDeals, MedianDaysPerStage: basis.MedianDaysPerStage, RemainingStages: basis.RemainingStages}
	}
	return change
}
