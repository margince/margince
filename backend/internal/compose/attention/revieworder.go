// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"cmp"
	"context"
	"log/slog"
	"slices"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type personalReviewSource interface {
	PersonalReview(context.Context) (crmcontracts.HomeReview, error)
}

// ReviewedRanks promotes only active work. Everything else keeps its factual order.
func ReviewedRanks(review *crmcontracts.HomeReview) map[string]int {
	if review == nil {
		return nil
	}
	ranks := make(map[string]int, len(review.Decisions))
	for i, decision := range review.Decisions {
		if decision.Action == crmcontracts.HomeDecisionActionAct || decision.Action == crmcontracts.HomeDecisionActionCheck {
			ranks[decision.Obligation] = len(review.Decisions) - i
		}
	}
	if review.First != nil {
		ranks[*review.First] = len(review.Decisions) + 1
	}
	return ranks
}

func orderReviewedLeads(rows []crmcontracts.HomeLeadRow, review *crmcontracts.HomeReview) {
	ranks := ReviewedRanks(review)
	if len(ranks) == 0 {
		return
	}
	slices.SortStableFunc(rows, func(a, b crmcontracts.HomeLeadRow) int {
		return cmp.Compare(ranks["lead:"+b.Id.String()], ranks["lead:"+a.Id.String()])
	})
	for i := range rows {
		rows[i].Rank = i
	}
}

func (s *Service) rankReviewedWork(ctx context.Context, scope string, rows []ranked) {
	src, ok := s.homeDeals.(personalReviewSource)
	if !ok || scope != scopeMine || s.taskOwner != ids.Nil || s.homeAllRows || len(rows) == 0 {
		return
	}
	review, err := src.PersonalReview(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Worklist could not read personal priorities", "error", err)
		return
	}
	ranks := ReviewedRanks(&review)
	for i, row := range rows {
		switch {
		case row.item.Source == sourceAwaitingReply:
			rows[i].reviewRank = ranks["sent:"+row.item.Id]
		case row.item.Source == sourceWaiting:
			rows[i].reviewRank = ranks["mail:"+row.item.Id]
		case row.item.Source == sourceTask:
			rows[i].reviewRank = ranks["activity:"+row.item.Id]
		case row.item.Subject != nil:
			rows[i].reviewRank = ranks[string(row.item.Subject.Type)+":"+row.item.Subject.Id.String()]
		}
	}
}
