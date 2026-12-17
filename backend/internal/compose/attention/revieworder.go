// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type personalReviewSource interface {
	PersonalReview(context.Context) (crmcontracts.HomeReview, error)
}

// ReviewedRanks promotes only active work. Everything else keeps its factual order.
func ReviewedRanks(review *crmcontracts.HomeReview) reviewRanks {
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
		rows[i].reviewRank = ranks.work(row.item)
	}
}

type reviewRanks map[string]int

func (ranks reviewRanks) work(item crmcontracts.WorklistItem) int {
	switch {
	case item.Source == sourceAwaitingReply:
		return ranks["sent:"+item.Id]
	case item.Source == sourceWaiting:
		return ranks["mail:"+item.Id]
	case item.Source == sourceTask:
		return ranks["activity:"+item.Id]
	case item.Subject != nil:
		return ranks[string(item.Subject.Type)+":"+item.Subject.Id.String()]
	}
	return 0
}

func (ranks reviewRanks) orderWork(rows []crmcontracts.WorklistItem) {
	if len(ranks) == 0 {
		return
	}
	slices.SortStableFunc(rows, func(a, b crmcontracts.WorklistItem) int {
		return cmp.Compare(ranks.work(b), ranks.work(a))
	})
}

// A reviewed offer can live on a contact alone. Check it is still unanswered
// before adding it to the same queue as deal work.
func (s *Service) addReviewedOffers(ctx context.Context, day *crmcontracts.Worklist, review *crmcontracts.HomeReview, at time.Time, loc *time.Location) {
	if s.awaiting == nil || review == nil {
		return
	}
	wanted := map[string]bool{}
	for key := range ReviewedRanks(review) {
		if id, sent := strings.CutPrefix(key, "sent:"); sent {
			wanted[id] = true
		}
	}
	for _, row := range day.Queue {
		delete(wanted, row.Id)
	}
	if len(wanted) == 0 {
		return
	}
	rows, _, missing := s.readFollowUps(ctx, sourceAwaitingReply, at, s.awaiting.ReviewFollowUps)
	if missing != nil {
		day.SourcesUnavailable = append(day.SourcesUnavailable, *missing)
	}
	start := len(day.Queue)
	for _, row := range rows {
		id := row.ActivityID.String()
		if wanted[id] && row.EmailSummary != nil && row.EmailSummary.DisplayStatus != crmcontracts.EmailAccessStatusWithheld {
			day.Queue = append(day.Queue, classifyAwaiting(row, at, loc).item)
			delete(wanted, id)
		}
	}
	// Offers added after the normal worklist pass still need the same scoped account labels.
	if start < len(day.Queue) {
		added := day.Queue[start:]
		const contactNames = "contact_names"
		err := s.degradable(ctx, contactNames, laneBudget, func(ctx context.Context) error { return s.labelContacts(ctx, added, contactsOn(added)) })
		if err != nil {
			slog.WarnContext(ctx, "reading reviewed offer contacts", "error", err)
			day.SourcesUnavailable = append(day.SourcesUnavailable, crmcontracts.WorklistSourceUnavailable{Source: contactNames, Reason: crmcontracts.WorklistSourceUnavailableReasonFailed, ContributesRows: new(false)})
		}
		if issue := s.nameTheEmployers(ctx, added); issue != nil {
			day.SourcesUnavailable = append(day.SourcesUnavailable, *issue)
		}
	}
	if len(wanted) > 0 {
		dropUnseenOffers(review, wanted)
	}
}

// dropUnseenOffers removes the reviewed offers no queue row can show, and says
// the review covers only part of the day.
func dropUnseenOffers(review *crmcontracts.HomeReview, unseen map[string]bool) {
	review.Decisions = slices.DeleteFunc(review.Decisions, func(d crmcontracts.HomeDecision) bool {
		id, sent := strings.CutPrefix(d.Obligation, "sent:")
		return sent && unseen[id]
	})
	if review.First != nil && unseen[strings.TrimPrefix(*review.First, "sent:")] {
		review.First = nil
	}
	if review.Coverage != crmcontracts.HomeReviewCoveragePending {
		review.Coverage = crmcontracts.HomeReviewCoveragePartial
	}
}

func leadDecisions(review *crmcontracts.HomeReview) map[string]crmcontracts.HomeDecision {
	if review == nil {
		return nil
	}
	out := make(map[string]crmcontracts.HomeDecision)
	for _, d := range review.Decisions {
		if key, ok := strings.CutPrefix(d.Obligation, "lead:"); ok {
			out[key] = d
		}
	}
	return out
}
