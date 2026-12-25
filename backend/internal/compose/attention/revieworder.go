// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func actionable(d briefapi.HomeDecision) bool {
	return d.Action == briefapi.HomeDecisionActionAct || d.Action == briefapi.HomeDecisionActionCheck
}

type personalReviewSource interface {
	PersonalReview(context.Context) (briefapi.HomeReview, error)
}

// ReviewedRanks promotes only active work. Everything else keeps its factual order.
func ReviewedRanks(review *briefapi.HomeReview) reviewRanks {
	if review == nil {
		return nil
	}
	ranks := make(map[string]int, len(review.Decisions))
	for i, decision := range review.Decisions {
		if actionable(decision) {
			ranks[decision.Obligation] = len(review.Decisions) - i
		}
	}
	// A retired first keeps its mark but no rank, so it sorts like any other row.
	if review.First != nil && ranks[*review.First] > 0 {
		ranks[*review.First] = len(review.Decisions) + 1
	}
	return ranks
}

func orderReviewedLeads(rows []briefapi.HomeLeadRow, review *briefapi.HomeReview) {
	ranks := ReviewedRanks(review)
	if len(ranks) == 0 {
		return
	}
	slices.SortStableFunc(rows, func(a, b briefapi.HomeLeadRow) int {
		return cmp.Compare(ranks["lead:"+b.Id.String()], ranks["lead:"+a.Id.String()])
	})
	for i := range rows {
		rows[i].Rank = i
	}
}

// rankReviewedWork gives each row its rank in the reader's personal review, and
// answers the page's `ordered_by_review`. A later page answers nothing, because
// it follows the order its first page froze.
func (s *Service) rankReviewedWork(ctx context.Context, scope string, cursor worklistCursor, rows []ranked) *bool {
	src, ok := s.homeDeals.(personalReviewSource)
	if !ok || scope != scopeMine || s.taskOwner != ids.Nil || s.homeAllRows || len(rows) == 0 {
		return nil
	}
	review, err := src.PersonalReview(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Worklist could not read personal priorities", "error", err)
		return nil
	}
	ranks := ReviewedRanks(&review)
	for i, row := range rows {
		rows[i].reviewRank = ranks.work(row.item)
	}
	if cursor != (worklistCursor{}) || !reviewDecides(rows) {
		return nil
	}
	return new(true)
}

// reviewDecides says whether a review rank separates two rows that the pin and
// the band leave level. Leads go back to their own order, so two of them never
// count as such a pair.
func reviewDecides(rows []ranked) bool {
	type place struct {
		pinned bool
		band   string
	}
	placeOf := func(row ranked) place {
		return place{pinned: row.item.Level == levelPinned, band: bandOfRow(row)}
	}
	leads := reorderedLeads(rows)
	otherWork := map[place]int{}
	for _, row := range rows {
		if len(leads) > 0 && row.leadPosition > 0 {
			continue
		}
		at := placeOf(row)
		if rank, seen := otherWork[at]; seen && rank != row.reviewRank {
			return true
		}
		otherWork[at] = row.reviewRank
	}
	return slices.ContainsFunc(leads, func(i int) bool {
		rank, seen := otherWork[placeOf(rows[i])]
		return seen && rank != rows[i].reviewRank
	})
}

type reviewRanks map[string]int

func (ranks reviewRanks) work(item briefapi.WorklistItem) int {
	switch {
	case item.Source == sourceAwaitingReply:
		return ranks["sent:"+item.Id]
	case item.Source == sourceWaiting:
		return ranks["mail:"+item.Id]
	case item.Source == sourceTask:
		rank := ranks["activity:"+item.Id]
		if id := foldedOffer(item); id != "" {
			return max(rank, ranks["sent:"+id])
		}
		return rank
	case item.Subject != nil:
		return ranks[string(item.Subject.Type)+":"+item.Subject.Id.String()]
	}
	return 0
}

// A task can carry an unrelated source message. Only the merged reminder
// has both its mail summary and the waiting reason.
func foldedOffer(item briefapi.WorklistItem) string {
	if item.Source == sourceTask && item.EmailSummary != nil && hasReason(item, "you_wrote_last") {
		return item.EmailSummary.ActivityId.String()
	}
	return ""
}

func (ranks reviewRanks) orderWork(rows []briefapi.WorklistItem) {
	if len(ranks) == 0 {
		return
	}
	slices.SortStableFunc(rows, func(a, b briefapi.WorklistItem) int {
		return cmp.Compare(ranks.work(b), ranks.work(a))
	})
}

// ReviewFollowUpLimit keeps optional outbound mail from displacing incoming requests.
const ReviewFollowUpLimit = 12

// A reviewed offer can live on a contact alone. Check it is still unanswered
// before adding it to the same queue as deal work.
func (s *Service) addReviewedOffers(ctx context.Context, day *briefapi.Worklist, review *briefapi.HomeReview, at time.Time, loc *time.Location) bool {
	if s.awaiting == nil || review == nil {
		return false
	}
	pending := review.Coverage == briefapi.HomeReviewCoveragePending && len(review.Decisions) == 0
	wanted, seen := missingOffers(day, review)
	if !pending && len(wanted) == 0 {
		return false
	}
	rows, cut, missing := s.readFollowUps(ctx, sourceAwaitingReply, at, s.awaiting.ReviewFollowUps)
	if missing != nil {
		day.SourcesUnavailable = append(day.SourcesUnavailable, *missing)
	}
	start := len(day.Queue)
	appendOffers(day, rows, wanted, seen, pending, at, loc)
	// Offers added after the normal worklist pass still need the same scoped account labels.
	if start < len(day.Queue) {
		added := day.Queue[start:]
		const contactNames = "contact_names"
		err := s.degradable(ctx, contactNames, laneBudget, func(ctx context.Context) error {
			return errors.Join(s.labelContacts(ctx, added), s.nameDealCompanies(ctx, added))
		})
		if err != nil {
			slog.WarnContext(ctx, "naming reviewed offers", "error", err)
			day.SourcesUnavailable = append(day.SourcesUnavailable, briefapi.WorklistSourceUnavailable{Source: contactNames, Reason: briefapi.WorklistSourceUnavailableReasonFailed, ContributesRows: new(false)})
		}
		if issue := s.nameTheEmployers(ctx, added); issue != nil {
			day.SourcesUnavailable = append(day.SourcesUnavailable, *issue)
		}
	}
	// A short scan cannot prove the buyer replied. Leave the decision
	// for the independent plan check and retry on the next Home read.
	if len(wanted) > 0 && (cut || missing != nil && missing.Reason == briefapi.WorklistSourceUnavailableReasonFailed) {
		return true
	}
	if len(wanted) > 0 {
		dropDecisions(review, "sent:", wanted)
	}
	return false
}

// Point the review at the row with both Reply and Done. A task already
// ranked in its own right keeps its advice.
func carryOffer(review *briefapi.HomeReview, sent, task string) {
	from, to := "sent:"+sent, "activity:"+task
	rows := review.Decisions
	offer := slices.IndexFunc(rows, func(d briefapi.HomeDecision) bool { return d.Obligation == from && actionable(d) })
	if offer < 0 {
		return
	}
	existing := slices.IndexFunc(rows, func(d briefapi.HomeDecision) bool { return d.Obligation == to })
	if existing >= 0 && !actionable(rows[existing]) && rows[existing].Action != briefapi.HomeDecisionActionRoutine {
		dropDecisions(review, "sent:", map[string]bool{sent: true})
		return
	}
	if review.First != nil && *review.First == from {
		review.First = &to
	}
	if existing >= 0 && actionable(rows[existing]) {
		review.Decisions = slices.Delete(rows, offer, offer+1)
		return
	}
	rows[offer].Obligation = to
	if existing >= 0 {
		review.Decisions = slices.Delete(rows, existing, existing+1)
	}
}

// A saved first action must still have a supporting row.
func dropDecisions(review *briefapi.HomeReview, prefix string, unseen map[string]bool) {
	stale := func(key string) bool {
		id, matches := strings.CutPrefix(key, prefix)
		return matches && unseen[id]
	}
	review.Decisions = slices.DeleteFunc(review.Decisions, func(d briefapi.HomeDecision) bool {
		if !stale(d.Obligation) {
			return false
		}
		if review.Revision != nil && actionable(d) {
			slog.Debug("Home priority withheld", "revision", *review.Revision, "source", prefix, "reason", "supporting_row_unavailable")
		}
		return true
	})
	if review.First != nil && stale(*review.First) {
		review.First = nil
		for i := range review.Decisions {
			d := &review.Decisions[i]
			if actionable(*d) && strings.TrimSpace(d.Why) != "" {
				review.First = &d.Obligation
				break
			}
		}
	}
	if review.Coverage != briefapi.HomeReviewCoveragePending {
		review.Coverage = briefapi.HomeReviewCoveragePartial
	}
}

func leadDecisions(review *briefapi.HomeReview) map[string]briefapi.HomeDecision {
	if review == nil {
		return nil
	}
	out := make(map[string]briefapi.HomeDecision)
	for _, d := range review.Decisions {
		if key, ok := strings.CutPrefix(d.Obligation, "lead:"); ok {
			out[key] = d
		}
	}
	return out
}

func missingOffers(day *briefapi.Worklist, review *briefapi.HomeReview) (map[string]bool, map[string]bool) {
	wanted := map[string]bool{}
	for key := range ReviewedRanks(review) {
		if id, sent := strings.CutPrefix(key, "sent:"); sent {
			wanted[id] = true
		}
	}
	seen := make(map[string]bool, len(day.Queue))
	for _, row := range day.Queue {
		seen[row.Id] = true
		delete(wanted, row.Id)
		if id := foldedOffer(row); id != "" {
			seen[id] = true
			delete(wanted, id)
			carryOffer(review, id, row.Id)
		}
	}
	return wanted, seen
}

func appendOffers(day *briefapi.Worklist, rows []AwaitedReply, wanted, seen map[string]bool, pending bool, at time.Time, loc *time.Location) {
	start := len(day.Queue)
	for _, row := range rows {
		id := row.ActivityID.String()
		// A scrub can remove the whole review. Use only live, readable commitments
		// until the next assessment, without manufacturing a rank or model advice.
		eligible := wanted[id] || (pending && row.DirectCommitment && len(day.Queue)-start < ReviewFollowUpLimit)
		if eligible && !seen[id] && row.EmailSummary != nil && row.EmailSummary.DisplayStatus != commonapi.EmailAccessStatusWithheld {
			seen[id] = true
			day.Queue = append(day.Queue, classifyAwaiting(row, at, loc).item)
			delete(wanted, id)
		}
	}
}
