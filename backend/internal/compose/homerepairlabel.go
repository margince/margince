// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/capturekind"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A reviewed label repair re-asks the capture classifier for the attention label
// of chosen mail. It rewrites only a label the record proves a machine wrote;
// see activities.LabelReviewCandidate.

//nolint:dupl // The reply repair has this shape for another column.
func previewHomeRepairLabels(ctx context.Context, pool *pgxpool.Pool, brain completer, after ids.UUID, scope activities.OwedReviewScope, limit int, asOf time.Time, now func() time.Time) (datatask.ReviewRequest, error) {
	if limit < 1 || limit > 1000 {
		return datatask.ReviewRequest{}, apperrors.ErrInvalidArgument
	}
	var candidates []activities.LabelReviewCandidate
	err := InstallationDB(pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		candidates, err = activities.LabelReviewPageTx(ctx, tx, after, scope, min(limit, 25), classifyBodyLimit)
		return err
	})
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	predictions, err := reviewedLabelPredictions(ctx, brain, candidates)
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	reviewed := homeRepairScope{Tasks: make([]homeRepairTaskRef, 0, len(candidates))}
	for _, candidate := range candidates {
		reviewed.Tasks = append(reviewed.Tasks, homeRepairLabelRef(candidate, predictions[candidate.Message.ID]))
	}
	review, err := homeRepairReview(reviewed, asOf)
	if err != nil || len(reviewed.Tasks) == 0 {
		return review, err
	}
	err = InstallationDB(pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		review.PreviewToken, err = datatask.SealReviewTx(ctx, tx, homeRepairTaskID, review, now())
		return err
	})
	return review, err
}

func reviewedLabelPredictions(ctx context.Context, brain completer, candidates []activities.LabelReviewCandidate) (map[ids.UUID]string, error) {
	eligible := make([]unlabeledMessage, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Pristine && candidate.EvidenceComplete && candidate.Message.Body != "" {
			eligible = append(eligible, candidate.Message)
		}
	}
	return reviewedClassifyPredictions(ctx, brain, eligible, func(r classifyResult) string { return r.Label })
}

func homeRepairLabelRef(candidate activities.LabelReviewCandidate, predicted string) homeRepairTaskRef {
	return homeRepairClassifyRef(repairSourceLabel, candidate.Message, candidate.Snapshot, capturekind.Canonical(candidate.Label), classifyEvidence{Pristine: candidate.Pristine, Complete: candidate.EvidenceComplete}, predicted)
}

func validateHomeRepairLabelTx(ctx context.Context, tx pgx.Tx, expected homeRepairTaskRef) error {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	candidate, err := activities.LabelReviewTx(ctx, tx, expected.ID, classifyBodyLimit)
	if err != nil {
		return err
	}
	if expected.AfterVerdict != "" && !classifyLabels[expected.AfterVerdict] {
		return apperrors.ErrInvalidArgument
	}
	if actual := homeRepairLabelRef(candidate, reviewedPrediction(expected)); actual != expected {
		return apperrors.ErrConflict
	}
	return nil
}

//nolint:dupl // The reply repair has this shape for another column.
func applyHomeRepairLabel(ctx context.Context, tx pgx.Tx, expected homeRepairTaskRef, activation datatask.Activation, runID ids.UUID) (bool, error) {
	skip := func(err error) (bool, error) {
		return false, recordHomeRepairSkip(ctx, tx, expected, classificationSkipReason(err), activation.RuleVersion, runID)
	}
	candidate, err := activities.LabelReviewTx(ctx, tx, expected.ID, classifyBodyLimit)
	if err == nil {
		err = validateHomeRepairLabelTx(ctx, tx, expected)
	}
	if replySkippable(err) {
		return skip(err)
	}
	if err != nil {
		return false, err
	}
	if expected.Action != repairReclassifyMessage {
		return false, recordHomeRepairSkip(ctx, tx, expected, expected.Reason, activation.RuleVersion, runID)
	}
	var wrote bool
	err = pgx.BeginFunc(ctx, tx, func(savepoint pgx.Tx) error {
		var err error
		wrote, err = activities.ApplyReviewedLabelTx(ctx, savepoint, candidate, expected.AfterVerdict, expected.Reason, runID, classifyBodyLimit)
		if err == nil && wrote {
			return capture.RefreshRepairedMailTx(ctx, savepoint, candidate.Message.ID)
		}
		return err
	})
	if replySkippable(err) {
		return skip(err)
	}
	return wrote, err
}
