// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"github.com/margince/margince/backend/internal/compose/metriccopy"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

var reportingForecastLabels = map[string]langcopy.Phrase{
	"forecast_won":           metriccopy.ForecastLabels.Won,
	"forecast_supported":     metriccopy.ForecastLabels.Supported,
	"forecast_upside":        metriccopy.ForecastLabels.Upside,
	"forecast_call":          metriccopy.ForecastLabels.Call,
	forecastOpenContext:      metriccopy.ForecastLabels.Open,
	reportingForecastLanding: metriccopy.ForecastLabels.Landing,
	forecastRangeLowContext:  metriccopy.ForecastLabels.RangeLow,
	forecastRangeHighContext: metriccopy.ForecastLabels.RangeHigh,
}
