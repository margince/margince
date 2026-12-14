// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The review the product filed on a deal itself, found before any write is
// suggested. A review is the seller's own reminder, set by Margince. The
// buyer agreed nothing in it. The advice opens it instead of offering a second
// follow-up beside it.

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/elapsed"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// reviewLookupLimit bounds the system tasks read for each deal.
const reviewLookupLimit = 4

// reviewsOf keeps the product's own tasks that are a review of the deal. A
// reminder that stands for the buyer's request has its own rules and is left out.
func reviewsOf(tasks []activities.OpenTask) []activities.OpenTask {
	out := slices.DeleteFunc(slices.Clone(tasks), func(task activities.OpenTask) bool {
		return task.SourceSystem == provenance.EmailRequestSource
	})
	slices.SortStableFunc(out, func(a, b activities.OpenTask) int {
		switch {
		case a.DueAt == nil && b.DueAt == nil:
			return 0
		case a.DueAt == nil:
			return 1
		case b.DueAt == nil:
			return -1
		}
		return a.DueAt.Compare(*b.DueAt)
	})
	return out
}

// openReview is the review that is due first.
func openReview(f facts) (activities.OpenTask, bool) {
	if len(f.reviews) == 0 {
		return activities.OpenTask{}, false
	}
	return f.reviews[0], true
}

// reviewMove opens the existing review. It offers no create, so accepting it
// twice, on Home and on the deal, files nothing.
func reviewMove(f facts, review activities.OpenTask) crmcontracts.DealStatusCardMove {
	said := statusCopyFor(cmp.Or(f.say, f.lang))
	id := openapi_types.UUID(review.ID)
	reason := said.Say(statusWords.ReviewUndated)
	if review.DueAt != nil {
		days := elapsed.Days(f.now, *review.DueAt, f.loc)
		reason = fmt.Sprintf(said.Say(statusWords.ReviewDue), said.untilOrSince(days))
	}
	return ruleMove(ruleOpenReview, reason, map[string]any{argActivityID: id},
		untimed(&id, fmt.Sprintf(said.Say(statusWords.ReviewTask), review.Subject)))
}

// untilOrSince spells a day count that may lie in the past.
func (said statusCopy) untilOrSince(days int) string {
	if days < 0 {
		return said.spell(-days)
	}
	return said.until(days)
}

// heldSince spells when the newest held meeting took place.
func heldSince(f facts) string {
	said := statusCopyFor(cmp.Or(f.say, f.lang))
	return said.since(f.now, activitywhen.MomentOf(*f.lastHeld), f.loc)
}

// readReviews reads the open quiet-deal reminders the product filed for the
// deal's owner. Another seat's reminder and any other system task are left out.
func (s *Service) readReviews(ctx context.Context, dealID ids.DealID, f *facts) error {
	entityType, owner := linkDeal, ownerOf(*f)
	system, _, err := s.activities.ListOpenTasks(ctx, activities.ListOpenTasksInput{
		AsOf:       f.now,
		EntityType: &entityType, EntityID: &dealID.UUID, Limit: reviewLookupLimit,
		OnlySourceSystems: provenance.EngineReminderSources(), AssignedToOrNobody: &owner,
	})
	if err != nil {
		return fmt.Errorf("deal status: reading the reviews the product filed: %w", err)
	}
	f.reviews = reviewsOf(system)
	return nil
}
