// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstanding

// A newer exchange on an open deal that the deal owner may not open has a
// holder. The holder is asked once to share it or to say it is not about the
// deal. The question opens and closes where the standing of the deal is
// recomputed. A capture, a share, a relink, a decline and the closing of the
// deal already queue that recompute.

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/mailshare"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ReviewTargets names the owner of each deal and says whether it is open.
type ReviewTargets interface {
	StandingTargetsTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) ([]deals.StandingTarget, error)
}

// HolderReviews keeps the review tasks of hidden deal mail true.
type HolderReviews struct {
	seat    dealstatus.SeatContext
	targets ReviewTargets
	lookups Lookups
	tasks   *activities.Store
}

// NewHolderReviews binds the review to the seat lookup, the deals store and
// the activities store.
func NewHolderReviews(seat dealstatus.SeatContext, targets ReviewTargets, lookups Lookups, tasks *activities.Store) *HolderReviews {
	return &HolderReviews{seat: seat, targets: targets, lookups: lookups, tasks: tasks}
}

// heldMail is a hidden mail with the colleague who is asked about it.
type heldMail struct{ message, holder ids.UUID }

// ReconcileTx opens the reviews the deals call for, and settles each open
// review of these deals that nothing calls for any more. It writes in the
// caller's transaction under the system principal in ctx.
func (r *HolderReviews) ReconcileTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, asOf time.Time) error {
	held := heldMailOfDeals{reviews: r, asOf: asOf, byDeal: map[ids.UUID][]heldMail{}}
	targets, err := r.targets.StandingTargetsTx(ctx, tx, dealIDs)
	if err != nil {
		return err
	}
	for _, target := range targets {
		mails, err := held.of(ctx, tx, target)
		if err != nil {
			return err
		}
		for _, mail := range mails {
			if _, err := r.tasks.OpenHolderReviewTx(ctx, tx, target.DealID, mail.message, mail.holder); err != nil {
				return err
			}
		}
	}
	open, err := activities.OpenHolderReviewsOfDealsTx(ctx, tx, dealIDs)
	if err != nil {
		return err
	}
	for _, review := range open {
		still, err := r.stillCalledFor(ctx, tx, review, &held)
		if err != nil {
			return err
		}
		if !still {
			if err := r.tasks.SettleHolderReviewTx(ctx, tx, review); err != nil {
				return err
			}
		}
	}
	return nil
}

// stillCalledFor says the mail is still hidden from the owner of an open deal.
// It also says the review's holder is still the one to ask.
func (r *HolderReviews) stillCalledFor(ctx context.Context, tx pgx.Tx, review activities.HolderReview, held *heldMailOfDeals) (bool, error) {
	dealIDs, err := r.lookups.OpenDealsOfActivityTx(ctx, tx, review.Message)
	if err != nil || len(dealIDs) == 0 {
		return false, err
	}
	targets, err := r.targets.StandingTargetsTx(ctx, tx, dealIDs)
	if err != nil {
		return false, err
	}
	for _, target := range targets {
		mails, err := held.of(ctx, tx, target)
		if err != nil {
			return false, err
		}
		if slices.Contains(mails, heldMail{message: review.Message, holder: review.Holder}) {
			return true, nil
		}
	}
	return false, nil
}

// heldMailOfDeals reads each deal once per pass.
type heldMailOfDeals struct {
	reviews *HolderReviews
	asOf    time.Time
	byDeal  map[ids.UUID][]heldMail
}

// of is the hidden mail of one open deal with its holders. A deal that is
// closed or has no owner who can sign in has none.
func (h *heldMailOfDeals) of(ctx context.Context, tx pgx.Tx, target deals.StandingTarget) ([]heldMail, error) {
	if mails, read := h.byDeal[target.DealID]; read {
		return mails, nil
	}
	h.byDeal[target.DealID] = nil
	if !target.Live || target.OwnerID == nil {
		return nil, nil
	}
	owner, signedIn, err := h.reviews.seat(ctx, tx, *target.OwnerID)
	if err != nil || !signedIn {
		return nil, err
	}
	hidden, err := activities.HiddenNewerMailTx(ctx, tx, owner, target.DealID, h.asOf)
	if err != nil {
		return nil, err
	}
	var mails []heldMail
	for _, mail := range hidden {
		holder, found, err := activities.ReviewHolderTx(ctx, tx, mail.Message)
		if err != nil {
			return nil, err
		}
		if !found || holder == *target.OwnerID {
			continue
		}
		// The holder was already asked from the email itself, so a second
		// question about the same mail would only repeat it.
		asked, err := mailshare.RequestedOfHolderTx(ctx, tx, mail.Message, holder)
		if err != nil {
			return nil, err
		}
		if !asked {
			mails = append(mails, heldMail{message: mail.Message, holder: holder})
		}
	}
	h.byDeal[target.DealID] = mails
	return mails, nil
}
