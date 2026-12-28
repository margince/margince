// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstanding

// A newer exchange on an open deal that the deal owner may not open has a
// holder. The holder is asked once per conversation and deal to share it, keep
// it private or say it is not about the deal. The question opens and closes
// where the standing of the deal is recomputed. A capture, a share, a relink,
// a decline and the closing of the deal already queue that recompute.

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
	tasks   *activities.Store
}

// NewHolderReviews binds the review to the seat lookup, the deals store and
// the activities store.
func NewHolderReviews(seat dealstatus.SeatContext, targets ReviewTargets, tasks *activities.Store) *HolderReviews {
	return &HolderReviews{seat: seat, targets: targets, tasks: tasks}
}

// ReconcileTx opens the reviews the deals call for, and settles each open
// review of these deals that nothing calls for any more. It writes in the
// caller's transaction under the system principal in ctx.
func (r *HolderReviews) ReconcileTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, asOf time.Time) error {
	held := heldMailOfDeals{reviews: r, asOf: asOf, byDeal: map[ids.UUID][]activities.HeldConversation{}}
	targets, err := r.targets.StandingTargetsTx(ctx, tx, dealIDs)
	if err != nil {
		return err
	}
	for _, target := range targets {
		conversations, err := held.of(ctx, tx, target)
		if err != nil {
			return err
		}
		for _, conversation := range conversations {
			if _, err := r.tasks.OpenHolderReviewTx(ctx, tx, conversation); err != nil {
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

// stillCalledFor says the conversation is still hidden from its open deal's
// owner and the holder is still the one to ask. A task under the older per-mail key never is.
func (r *HolderReviews) stillCalledFor(ctx context.Context, tx pgx.Tx, review activities.HolderReview, held *heldMailOfDeals) (bool, error) {
	if !review.Current {
		return false, nil
	}
	targets, err := r.targets.StandingTargetsTx(ctx, tx, []ids.UUID{review.Question.Deal})
	if err != nil {
		return false, err
	}
	for _, target := range targets {
		conversations, err := held.of(ctx, tx, target)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(conversations, review.Question.SameQuestion) {
			return true, nil
		}
	}
	return false, nil
}

// heldMailOfDeals reads each deal once per pass.
type heldMailOfDeals struct {
	reviews *HolderReviews
	asOf    time.Time
	byDeal  map[ids.UUID][]activities.HeldConversation
}

// of is the hidden conversations of one open deal with their holders. A deal
// that is closed or has no owner who can sign in has none.
func (h *heldMailOfDeals) of(ctx context.Context, tx pgx.Tx, target deals.StandingTarget) ([]activities.HeldConversation, error) {
	if conversations, read := h.byDeal[target.DealID]; read {
		return conversations, nil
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
	var conversations []activities.HeldConversation
	for _, mail := range hidden {
		holder, found, err := activities.ReviewHolderTx(ctx, tx, mail.Message)
		if err != nil {
			return nil, err
		}
		if !found || holder == *target.OwnerID {
			continue
		}
		asked, err := h.alreadyAnswered(ctx, tx, mail.Message, holder)
		if err != nil {
			return nil, err
		}
		if !asked {
			conversations, err = h.withMail(ctx, tx, conversations, mail, target.DealID, holder)
			if err != nil {
				return nil, err
			}
		}
	}
	h.byDeal[target.DealID] = conversations
	return conversations, nil
}

// alreadyAnswered says the holder was asked from the email itself, or chose
// to keep the conversation private.
func (h *heldMailOfDeals) alreadyAnswered(ctx context.Context, tx pgx.Tx, message, holder ids.UUID) (bool, error) {
	asked, err := mailshare.RequestedOfHolderTx(ctx, tx, message, holder)
	if err != nil || asked {
		return asked, err
	}
	return activities.ConversationKeptPrivateTx(ctx, tx, message, holder)
}

// withMail adds a hidden mail to its conversation's question. The mails come
// newest first, so the first one seen is the newest and the last the oldest.
// Mail an answered question already covered is left out.
func (h *heldMailOfDeals) withMail(ctx context.Context, tx pgx.Tx, held []activities.HeldConversation, mail activities.HiddenDealMail, deal, holder ids.UUID) ([]activities.HeldConversation, error) {
	conversation, _, err := activities.HolderConversationTx(ctx, tx, mail.Message, holder)
	if err != nil {
		return nil, err
	}
	question := activities.HeldConversation{Deal: deal, Conversation: conversation, Holder: holder, Epoch: mail.Message, Newest: mail.Message}
	through, answered, err := activities.AnsweredThroughTx(ctx, tx, question)
	if err != nil || (answered && !mail.At.After(through)) {
		return held, err
	}
	if i := slices.IndexFunc(held, question.SameQuestion); i >= 0 {
		held[i].Epoch = mail.Message
		return held, nil
	}
	return append(held, question), nil
}
