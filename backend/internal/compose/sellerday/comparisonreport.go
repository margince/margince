// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ComparisonReport keeps correlated observations together under their reader.
type ComparisonReport struct {
	Readers               map[ids.UUID]ComparisonSummary
	Salespeople, Managers int
	SpentMicros           int64
	ReadyForDecision      bool
}

// ReportComparison requires the same review window and independent samples.
func ReportComparison(ctx context.Context, trials ...*Comparison) (ComparisonReport, error) {
	if len(trials) == 0 || trials[0] == nil {
		return ComparisonReport{}, apperrors.ErrInvalidArgument
	}
	first := trials[0].plan
	out := ComparisonReport{Readers: map[ids.UUID]ComparisonSummary{}, ReadyForDecision: true}
	for _, trial := range trials {
		if trial == nil {
			return ComparisonReport{}, apperrors.ErrInvalidArgument
		}
		plan := trial.plan
		_, duplicate := out.Readers[plan.Reader]
		if duplicate || !plan.Start.Equal(first.Start) || !plan.End.Equal(first.End) || plan.Reviewer != first.Reviewer {
			return ComparisonReport{}, apperrors.ErrInvalidArgument
		}
		summary, err := trial.Report(ctx)
		if err != nil {
			return ComparisonReport{}, err
		}
		out.Readers[plan.Reader] = summary
		if plan.Role == managerRole {
			out.Managers += summary.Matched
		} else {
			out.Salespeople += summary.Matched
		}
		out.SpentMicros += summary.SpentMicros
		out.ReadyForDecision = out.ReadyForDecision && summary.MeetsReaderTarget
	}
	out.ReadyForDecision = out.ReadyForDecision && out.Salespeople > 0 && out.Managers > 0
	return out, nil
}
