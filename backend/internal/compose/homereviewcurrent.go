// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"strings"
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
		out, err = h.checkedReview(ctx, tx, priorities, false)
		return err
	})
	return out, err
}

// DatedOrder is for display only. No private words from the publication
// survive in the reader's separate order.
func (h homeDealSource) DatedOrder(ctx context.Context) (crmcontracts.HomeReview, error) {
	var out crmcontracts.HomeReview
	err := database.WithTx(ctx, h.pool, func(tx pgx.Tx) error {
		result, err := sellerday.PriorityOrderTx(ctx, tx, h.now())
		if err != nil || result.At.IsZero() {
			return err
		}
		out, err = h.checkedReview(ctx, tx, attention.PersonalPriorities(result, true), true)
		return err
	})
	return out, err
}

func (h homeDealSource) checkedReview(ctx context.Context, tx pgx.Tx, p attention.HomePriorities, dated bool) (crmcontracts.HomeReview, error) {
	var empty crmcontracts.HomeReview
	actor, ok := principal.Actor(ctx)
	if !ok {
		return empty, apperrors.ErrPermissionDenied
	}
	now := h.now()
	sources, err := reviewSources(ctx, tx, &p, p.CheckSources(), now)
	if err != nil {
		return empty, err
	}
	names := map[string]string{}
	for id, source := range sources {
		if source.TaskTitle != nil && source.TaskAssignee != nil && *source.TaskAssignee == actor.UserID {
			names["activity:"+id.String()] = *source.TaskTitle
		}
	}
	if reviewed := p.ReviewedDeals(); len(reviewed) > 0 {
		base, err := identity.BaseCurrencyShownTx(ctx, tx)
		if err != nil {
			return empty, err
		}
		open, err := h.listHomeDeals(ctx, tx, actor.UserID, base, reviewed)
		if err != nil {
			return empty, err
		}
		p.ReconcileDeals(open, now)
		for _, deal := range open {
			names["deal:"+deal.ID.String()] = deal.Name
		}
	}
	if dated {
		nameDatedChoices(p.Review.Decisions, names)
	}
	return p.Review, nil
}

func nameDatedChoices(items []crmcontracts.HomeDecision, names map[string]string) {
	for i, d := range items {
		name := names[d.Obligation]
		if name == "" && strings.HasPrefix(d.Obligation, "activity:") {
			items[i] = crmcontracts.HomeDecision{Obligation: d.Obligation, Action: crmcontracts.HomeDecisionActionUnknown}
		} else if name != "" && d.Why != "" {
			items[i].Why = name + " — " + d.Why
		}
	}
}
