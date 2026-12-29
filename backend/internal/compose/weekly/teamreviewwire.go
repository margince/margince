// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package weekly

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// addTeamWeekToWire puts the roster, quality, coverage, summary and the live
// lists on the wire. Each is omitted where the snapshot or the read has none,
// so an older week reads "not measured" rather than zeros.
func addTeamWeekToWire(out *briefapi.TeamWeeklyReview, review TeamReview) {
	if len(review.Members) > 0 {
		members := make([]briefapi.TeamWeeklyMember, 0, len(review.Members))
		for _, m := range review.Members {
			members = append(members, briefapi.TeamWeeklyMember{
				UserId: openapi_types.UUID(m.UserID), DisplayName: m.DisplayName, Measured: m.Measured,
			})
		}
		out.Members = &members
	}
	q := review.Quality
	if q.ProposalsAccepted != nil || q.ProposalsRejected != nil || q.AutoChangeReversals != nil {
		out.Quality = &briefapi.TeamWeeklyQuality{
			ProposalsAccepted: q.ProposalsAccepted, ProposalsRejected: q.ProposalsRejected,
			AutoChangeReversals: q.AutoChangeReversals,
		}
	}
	if len(review.Coverage) > 0 {
		coverage := make([]briefapi.TeamWeeklyCoverage, 0, len(review.Coverage))
		for _, c := range review.Coverage {
			coverage = append(coverage, coverageToWire(c))
		}
		out.Coverage = &coverage
		replan := review.ReplanRecommended()
		out.ReplanRecommended = &replan
	}
	out.Summary = optional.NonEmpty(review.Summary)
	if review.Attention.Read {
		exceptions := review.Attention.Exceptions
		if exceptions == nil {
			exceptions = []commonapi.InputCheck{}
		}
		stale := make([]briefapi.TeamWeeklyStaleDeal, 0, len(review.Attention.StaleDeals))
		for _, d := range review.Attention.StaleDeals {
			stale = append(stale, briefapi.TeamWeeklyStaleDeal{
				DealId: openapi_types.UUID(d.DealID), DealName: d.DealName,
				OwnerId: openapi_types.UUID(d.OwnerID), LastActivityAt: d.LastActivityAt,
				DaysQuiet: d.DaysQuiet,
			})
		}
		out.Exceptions, out.StaleDeals = &exceptions, &stale
	}
}

// coverageToWire sends the figures only beside a basis, which is what the
// table's own CHECK guarantees about the row.
func coverageToWire(c Coverage) briefapi.TeamWeeklyCoverage {
	out := briefapi.TeamWeeklyCoverage{
		PeriodKind:        briefapi.TeamWeeklyCoveragePeriodKind(c.PeriodKind),
		BaseCurrency:      c.BaseCurrency,
		ReplanRecommended: c.ReplanRecommended,
	}
	if c.Absent != "" {
		absent := briefapi.TeamWeeklyCoverageAbsent(c.Absent)
		out.Absent = &absent
		return out
	}
	basis := briefapi.TeamWeeklyCoverageBasis(c.Basis)
	out.Basis = &basis
	out.ReferenceLandingMinor, out.NeededOpenMinor = &c.ReferenceLandingMinor, &c.NeededOpenMinor
	out.CurrentOpenMinor, out.RemainingToSupportMinor = &c.CurrentOpenMinor, &c.RemainingToSupportMinor
	out.CoverageBp = &c.CoverageBp
	if basis == briefapi.TeamWeeklyCoverageBasisManagerCall {
		out.CallNeedsReview = c.CallNeedsReview
	}
	return out
}

func patternsToWire(patterns []Pattern) []briefapi.TeamWeeklyPattern {
	out := make([]briefapi.TeamWeeklyPattern, 0, len(patterns))
	for _, p := range patterns {
		out = append(out, briefapi.TeamWeeklyPattern{
			Kind: briefapi.TeamWeeklyPatternKind(p.Kind), Label: p.Label,
		})
	}
	return out
}

func funnelToWire(funnel []FunnelDeviation) *[]briefapi.TeamWeeklyFunnelDeviation {
	out := make([]briefapi.TeamWeeklyFunnelDeviation, 0, len(funnel))
	for _, f := range funnel {
		out = append(out, briefapi.TeamWeeklyFunnelDeviation{
			PipelineId: openapi_types.UUID(f.PipelineID), PipelineName: f.PipelineName,
			StageId: openapi_types.UUID(f.StageID), StageName: f.StageName,
			NextStageName: optional.NonEmpty(f.NextStageName),
			RepEntered:    f.RepEntered, RepConverted: f.RepConverted,
			TeamEntered: f.TeamEntered, TeamConverted: f.TeamConverted,
			DeviationBp: f.DeviationBp,
		})
	}
	return &out
}
