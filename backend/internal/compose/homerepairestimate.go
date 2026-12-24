// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/costestimate"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// owedVerdictEstimator prices a review's model calls like a history import.
type owedVerdictEstimator interface {
	EstimateOwedVerdicts(ctx context.Context, messages int64) (costestimate.BackfillCost, error)
}

// writeVerdictEstimate answers an estimate-only preview: the count and price of
// the chosen scope, with no model asked and nothing sealed for activation.
func (h dataTaskHandlers) writeVerdictEstimate(ctx context.Context, w http.ResponseWriter, r *http.Request, scope activities.OwedReviewScope) {
	var count int64
	err := InstallationDB(h.pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		count, err = activities.OwedReviewCountTx(ctx, tx, scope)
		return err
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	review, err := homeRepairReview(homeRepairScope{}, h.now())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out, err := homeRepairReviewWire(review)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out.Estimate = homeRepairEstimate(ctx, h.owedEstimator, count)
	httperr.WriteJSON(w, http.StatusOK, out)
}

// homeRepairEstimate adds the price to the count. Cost is transparency, never a
// gate: with no estimator or on a read fault the count still stands alone.
func homeRepairEstimate(ctx context.Context, estimator owedVerdictEstimator, count int64) *identityapi.HomeRepairEstimate {
	out := &identityapi.HomeRepairEstimate{Activities: int(count)}
	if estimator == nil {
		return out
	}
	cost, err := estimator.EstimateOwedVerdicts(ctx, count)
	if err != nil {
		slog.ErrorContext(ctx, "classification review cost estimate", "err", err)
		return out
	}
	tokens, quality := int(cost.InputTokens), identityapi.HomeRepairEstimateEstimateQuality(cost.Quality)
	out.EstimatedAiTokens, out.EstimateQuality = &tokens, &quality
	if cost.HasCost {
		minor := int(cost.CostMinor)
		out.EstimatedCostMinor, out.Currency = &minor, &cost.Currency
	}
	return out
}
