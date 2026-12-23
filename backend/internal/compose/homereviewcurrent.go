// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func reviewSources(ctx context.Context, tx pgx.Tx, priorities *attention.HomePriorities, sources []ids.UUID, now time.Time) (map[ids.UUID]activities.HomeSource, error) {
	current, err := activities.HomeSourcesTx(ctx, tx, sources)
	if err != nil {
		return nil, err
	}
	if err := activities.HomeReviewMovesTx(ctx, tx, current, now); err != nil {
		return nil, err
	}
	priorities.ReconcileChecks(current)
	return current, nil
}

func (h homeDealSource) PersonalReview(ctx context.Context) (crmcontracts.HomeReview, error) {
	var out crmcontracts.HomeReview
	err := database.WithTx(ctx, h.pool, func(tx pgx.Tx) error {
		review, err := sellerday.HomeReviewTx(ctx, tx, h.now())
		if err != nil {
			return err
		}
		priorities, err := homePrioritiesFor(ctx, tx, review)
		if err != nil {
			return err
		}
		_, err = reviewSources(ctx, tx, &priorities, priorities.CheckSources(), h.now())
		if err != nil {
			return err
		}
		if reviewed := priorities.ReviewedDeals(); len(reviewed) > 0 {
			actor, ok := principal.Actor(ctx)
			if !ok {
				return apperrors.ErrPermissionDenied
			}
			base, err := identity.BaseCurrencyShownTx(ctx, tx)
			if err != nil {
				return err
			}
			open, err := h.listHomeDeals(ctx, tx, actor.UserID, base, reviewed)
			if err != nil {
				return err
			}
			priorities.ReconcileDeals(open, h.now())
		}
		out = priorities.Review
		return nil
	})
	return out, err
}
