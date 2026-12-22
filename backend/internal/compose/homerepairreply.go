// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A reviewed reply repair re-asks the capture classifier for the reply verdict
// of chosen mail. The attention label has no author record, so it is not touched.

func previewHomeRepairReplies(ctx context.Context, pool *pgxpool.Pool, brain completer, after ids.UUID, scope activities.OwedReviewScope, limit int, asOf time.Time, now func() time.Time) (datatask.ReviewRequest, error) {
	if limit < 1 || limit > 1000 {
		return datatask.ReviewRequest{}, apperrors.ErrInvalidArgument
	}
	var candidates []activities.ReplyReviewCandidate
	err := InstallationDB(pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		candidates, err = activities.ReplyReviewPageTx(ctx, tx, after, scope, min(limit, 25), classifyBodyLimit)
		return err
	})
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	predictions, err := reviewedReplyPredictions(ctx, brain, candidates)
	if err != nil {
		return datatask.ReviewRequest{}, err
	}
	reviewed := homeRepairScope{Tasks: make([]homeRepairTaskRef, 0, len(candidates))}
	for _, candidate := range candidates {
		reviewed.Tasks = append(reviewed.Tasks, homeRepairReplyRef(candidate, predictions[candidate.Message.ID]))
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

func reviewedReplyPredictions(ctx context.Context, brain completer, candidates []activities.ReplyReviewCandidate) (map[ids.UUID]string, error) {
	predictions := make(map[ids.UUID]string, len(candidates))
	if brain == nil {
		return predictions, nil
	}
	eligible := make([]unlabeledMessage, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Pristine && candidate.EvidenceComplete && candidate.Message.Body != "" {
			eligible = append(eligible, candidate.Message)
		}
	}
	engine := &CaptureClassifier{brain: brain, log: slog.Default()}
	for start := 0; start < len(eligible); start += classifyBatchSize {
		batch := eligible[start:min(start+classifyBatchSize, len(eligible))]
		if stop, err := predictReplyBatch(ctx, engine, batch, predictions); stop || err != nil {
			return predictions, err
		}
	}
	return predictions, nil
}

// predictReplyBatch records one batch's outcome. It reports stop when the
// budget or an unbound lane ends the preview; the rest stay unattempted.
func predictReplyBatch(ctx context.Context, engine *CaptureClassifier, batch []unlabeledMessage, predictions map[ids.UUID]string) (bool, error) {
	results, _, err := engine.ask(ctx, batch)
	if sweepPaused(err) {
		return true, nil
	}
	if err != nil && !declinedByTheModels(err) && !modelFault(ctx, err) {
		return false, err
	}
	outcome := reviewPredictionUncertain
	if err != nil {
		outcome = reviewPredictionDeclined
	}
	for _, msg := range batch {
		predictions[msg.ID] = outcome
	}
	for _, result := range results {
		if id, perr := ids.Parse(result.ID); perr == nil && result.confident() && result.Reply != "" {
			predictions[id] = result.Reply
		}
	}
	return false, nil
}

func homeRepairReplyRef(candidate activities.ReplyReviewCandidate, predicted string) homeRepairTaskRef {
	item := homeRepairTaskRef{Source: repairSourceReply, ID: candidate.Message.ID, Version: candidate.Message.Version, Snapshot: candidate.Snapshot, BeforeVerdict: candidate.Verdict, Action: repairHumanReview, Reason: reasonClassificationUncertain}
	switch {
	case !candidate.Pristine:
		item.Reason = "human_changed_or_provenance_missing"
	case !candidate.EvidenceComplete || candidate.Message.Body == "":
		item.Reason = "classification_evidence_incomplete"
	case predicted == "":
		item.Reason = "classification_not_attempted"
	case predicted == reviewPredictionDeclined:
		item.Reason = reasonClassificationDeclined
	case predicted == reviewPredictionUncertain:
	case predicted == candidate.Verdict:
		item.AfterVerdict, item.Action, item.Reason = predicted, repairLeaveCurrent, "classification_current"
	default:
		item.AfterVerdict, item.Action, item.Reason = predicted, repairReclassifyMessage, "classification_changed"
	}
	return item
}

func validateHomeRepairReplyTx(ctx context.Context, tx pgx.Tx, expected homeRepairTaskRef) error {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	candidate, err := activities.ReplyReviewTx(ctx, tx, expected.ID, classifyBodyLimit)
	if err != nil {
		return err
	}
	if expected.AfterVerdict != "" && !replyVerdicts[expected.AfterVerdict] {
		return apperrors.ErrInvalidArgument
	}
	prediction := expected.AfterVerdict
	if prediction == "" {
		switch expected.Reason {
		case reasonClassificationUncertain:
			prediction = reviewPredictionUncertain
		case reasonClassificationDeclined:
			prediction = reviewPredictionDeclined
		}
	}
	if actual := homeRepairReplyRef(candidate, prediction); actual != expected {
		return apperrors.ErrConflict
	}
	return nil
}

func applyHomeRepairReply(ctx context.Context, tx pgx.Tx, expected homeRepairTaskRef, activation datatask.Activation, runID ids.UUID) (bool, error) {
	skip := func(err error) (bool, error) {
		return false, recordHomeRepairSkip(ctx, tx, expected, classificationSkipReason(err), activation.RuleVersion, runID)
	}
	candidate, err := activities.ReplyReviewTx(ctx, tx, expected.ID, classifyBodyLimit)
	if err == nil {
		err = validateHomeRepairReplyTx(ctx, tx, expected)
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
		wrote, err = activities.ApplyReviewedReplyVerdictTx(ctx, savepoint, candidate, expected.AfterVerdict, expected.Reason, runID, classifyBodyLimit)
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

func replySkippable(err error) bool {
	return errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrConflict)
}
