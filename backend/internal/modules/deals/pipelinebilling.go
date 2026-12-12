// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const billingAskedFromStageField = "billing_asked_from_stage_id"

const billingAskedStageSQL = `(s.semantic='won' OR (s.semantic='open' AND EXISTS(
 SELECT 1 FROM pipeline p JOIN stage threshold ON threshold.id=p.billing_asked_from_stage_id
 WHERE p.id=s.pipeline_id AND p.archived_at IS NULL AND threshold.pipeline_id=p.id
 AND threshold.archived_at IS NULL AND threshold.semantic='open' AND s.position>=threshold.position)))`

func validateBillingStage(ctx context.Context, tx pgx.Tx, pipeline ids.PipelineID, stage *ids.StageID, set bool) error {
	if !set || stage == nil {
		return nil
	}
	var semantic string
	var archived bool
	err := tx.QueryRow(ctx, `SELECT semantic,archived_at IS NOT NULL FROM stage WHERE id=@stage AND pipeline_id=@pipeline`, pgx.NamedArgs{"stage": stage, "pipeline": pipeline}).Scan(&semantic, &archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return &BillingShapeError{Field: billingAskedFromStageField, Reason: "Choose an open stage of this pipeline."}
	}
	if err != nil {
		return err
	}
	if archived {
		return auth.Archived("stage")
	}
	if semantic != string(DealOpen) {
		return &BillingShapeError{Field: billingAskedFromStageField, Reason: "Choose an open stage of this pipeline."}
	}
	return nil
}

func refuseBillingStageRemoval(ctx context.Context, tx pgx.Tx, stage ids.StageID) error {
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pipeline WHERE billing_asked_from_stage_id=@stage AND archived_at IS NULL)`, pgx.NamedArgs{"stage": stage}).Scan(&used); err != nil {
		return err
	}
	if used {
		return &BillingShapeError{Field: billingAskedFromStageField, Reason: "Choose another billing stage before closing or archiving this stage."}
	}
	return nil
}

func refuseBillingStageRetype(ctx context.Context, tx pgx.Tx, stage ids.StageID, semantic *string) error {
	if semantic == nil || *semantic == string(DealOpen) {
		return nil
	}
	return refuseBillingStageRemoval(ctx, tx, stage)
}
