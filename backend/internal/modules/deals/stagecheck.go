// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// What a deal's current stage asks for, and which of it the evidence shows.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// DealStageCheck is nil for a deal that is not open, and for a caller who may
// not read pipelines: the criteria are pipeline configuration.
func (s *Store) DealStageCheck(ctx context.Context, dealID ids.DealID) (*dealsapi.DealStageCheck, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "pipeline", principal.ActionRead); errors.Is(err, apperrors.ErrPermissionDenied) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var out *dealsapi.DealStageCheck
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisibleLive(ctx, tx, dealTable, dealID.UUID); err != nil {
			return err
		}
		var stageID ids.StageID
		err := tx.QueryRow(ctx, `SELECT stage_id FROM deal WHERE id = $1 AND status = $2`,
			dealID, string(DealOpen)).Scan(&stageID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("deals: reading the deal's stage: %w", err)
		}
		out, err = s.stageCheck(ctx, tx, stageID, dealID)
		return err
	})
	return out, err
}

func (s *Store) stageCheck(ctx context.Context, tx pgx.Tx, stageID ids.StageID, dealID ids.DealID) (*dealsapi.DealStageCheck, error) {
	stage, err := readStage(ctx, tx, stageID, storekit.LiveOnly)
	if err != nil {
		return nil, err
	}
	standing, err := s.readProgressionCriteria(ctx, tx, stageID, dealID)
	if err != nil {
		return nil, err
	}
	out := &dealsapi.DealStageCheck{
		StageId: openapi_types.UUID(stageID.UUID), StageName: stage.Name, StageNameTranslations: stage.NameTranslations,
		AutomaticMove: stage.AutomaticMove,
		Criteria: make([]dealsapi.DealStageCriterion, 0, len(standing)),
	}
	for _, c := range standing {
		out.Criteria = append(out.Criteria, dealsapi.DealStageCriterion{
			CriterionId: openapi_types.UUID(c.CriterionID.UUID), Label: c.Label,
			Kind: dealsapi.DealStageCriterionKind(c.Kind), Required: c.Required, Met: criterionSettled(c.CriterionFact),
		})
	}
	return out, nil
}
