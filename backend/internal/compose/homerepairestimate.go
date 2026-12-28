// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/capturelabel"
	"github.com/margince/margince/backend/internal/compose/costestimate"
	"github.com/margince/margince/backend/internal/compose/owedverdict"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
)

// reviewPricer prices a review's model calls like a history import.
type reviewPricer interface {
	EstimateReview(ctx context.Context, call costestimate.ReviewCall, messages int64) (costestimate.BackfillCost, error)
}

// reviewEstimate is what an estimate needs to know of one review.
type reviewEstimate struct {
	count func(context.Context, pgx.Tx, activities.OwedReviewScope) (int64, error)
	call  costestimate.ReviewCall
}

// reviewEstimateFor answers false for a source whose review has no estimate.
func reviewEstimateFor(source string) (reviewEstimate, bool) {
	switch source {
	case repairSourceVerdict:
		return reviewEstimate{activities.OwedReviewCountTx, costestimate.ReviewCall{
			Task: ai.TaskOwedVerdict, BatchSize: owedBatchSize, AnswerTokens: costestimate.VerdictOutTokens,
			SystemChars: len(owedverdict.SystemFor(promptfence.New())), MessageChars: owedBodyLimit + owedPriorBodyLimit,
		}}, true
	case repairSourceReply:
		return reviewEstimate{activities.ReplyReviewCountTx, costestimate.ReviewCall{
			Task: ai.TaskCaptureClassify, BatchSize: classifyBatchSize, AnswerTokens: costestimate.ClassifyVerdictTokens,
			SystemChars: len(capturelabel.SystemFor(promptfence.New())), MessageChars: classifyBodyLimit,
		}}, true
	}
	return reviewEstimate{}, false
}

// writeReviewEstimate answers an estimate-only preview: the count and price of
// the chosen scope, with no model asked and nothing sealed for activation.
func (h dataTaskHandlers) writeReviewEstimate(ctx context.Context, w http.ResponseWriter, r *http.Request, scope activities.OwedReviewScope, estimate reviewEstimate) {
	var count int64
	err := InstallationDB(h.pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		count, err = estimate.count(ctx, tx, scope)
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
	out.Estimate = homeRepairEstimate(ctx, h.reviewPricer, estimate.call, count)
	httperr.WriteJSON(w, http.StatusOK, out)
}

// homeRepairEstimate adds the price to the count. Cost is transparency, never a
// gate: with no pricer or on a read fault the count still stands alone.
func homeRepairEstimate(ctx context.Context, pricer reviewPricer, call costestimate.ReviewCall, count int64) *identityapi.HomeRepairEstimate {
	out := &identityapi.HomeRepairEstimate{Activities: int(count)}
	if pricer == nil {
		return out
	}
	cost, err := pricer.EstimateReview(ctx, call, count)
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
