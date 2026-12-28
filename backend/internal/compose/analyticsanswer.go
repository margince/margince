// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

func analyticsAnswerWire(answer AnalyticsAnswer) commonapi.AnalyticsAnswer {
	out := commonapi.AnalyticsAnswer{
		Columns: answer.Columns, Rows: answer.Rows,
		Withheld: answer.Withheld, TotalSafe: answer.TotalSafe,
		SchemaVersion:        answer.SchemaVersion,
		PopulationNarrowed:   populationNarrowedWire(answer.PopulationNarrowed),
		ExcludedByPermission: answer.ExcludedByPermission,
	}
	if answer.Floor > 0 {
		out.Floor = &answer.Floor
	}
	if answer.BaseCurrency != "" {
		out.BaseCurrency = &answer.BaseCurrency
	}
	if !answer.RateDate.IsZero() {
		out.RateDate = &answer.RateDate
	}
	return out
}

func keptAnalyticsAnswer(answer commonapi.AnalyticsAnswer) commonapi.AnalyticsAnswer {
	answer.ExcludedByPermission = nil
	return answer
}
