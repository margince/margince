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
	"github.com/margince/margince/backend/internal/platform/config"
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
		return nil, nil //nolint:nilnil // nil is the absence of a check, as the comment above says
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
	if move := stage.AutomaticMove; move != nil && move.Enabled {
		if move.Enabled, err = s.movesThisDeal(ctx, tx, dealID); err != nil {
			return nil, err
		}
	}
	legalOn, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), LegalReviewEnabled)
	if err != nil {
		return nil, fmt.Errorf("deals: reading the legal review switch: %w", err)
	}
	out := &dealsapi.DealStageCheck{
		StageId: openapi_types.UUID(stageID.UUID), StageName: stage.Name, StageNameTranslations: stage.NameTranslations,
		AutomaticMove: stage.AutomaticMove,
		Criteria:      make([]dealsapi.DealStageCriterion, 0, len(standing)),
	}
	for _, c := range standing {
		met, err := criterionMetOnDeal(ctx, tx, dealID, c.CriterionFact, legalOn)
		if err != nil {
			return nil, err
		}
		out.Criteria = append(out.Criteria, dealsapi.DealStageCriterion{
			CriterionId: openapi_types.UUID(c.CriterionID.UUID), Label: c.Label,
			Kind: dealsapi.DealStageCriterionKind(c.Kind), Required: c.Required, Met: met,
		})
	}
	return out, nil
}

// StageMoveOwnerSwitch reports whether an owner lets Margince move their deals.
type StageMoveOwnerSwitch func(ctx context.Context, tx pgx.Tx, owner ids.UUID) (bool, error)

// WithStageMoveOwnerSwitch binds the reading the nightly pass decides by.
func (s *Store) WithStageMoveOwnerSwitch(read StageMoveOwnerSwitch) *Store {
	s.ownerMovesStages = read
	return s
}

// WithStageMoveOwnerSwitch is Store.WithStageMoveOwnerSwitch for the transport.
func (h Handlers) WithStageMoveOwnerSwitch(read StageMoveOwnerSwitch) Handlers {
	h.store = h.store.WithStageMoveOwnerSwitch(read)
	return h
}

// movesThisDeal reports whether the deal has a live owner who lets Margince
// move it. Without one the nightly pass moves nothing.
func (s *Store) movesThisDeal(ctx context.Context, tx pgx.Tx, dealID ids.DealID) (bool, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return false, err
	}
	var owner *ids.UUID
	var ownerless bool
	err := tx.QueryRow(ctx, `SELECT d.owner_id, `+NoLiveOwnerSQL("d")+` FROM deal d WHERE d.id = $1`, dealID).
		Scan(&owner, &ownerless)
	if err != nil {
		return false, fmt.Errorf("deals: reading who owns the deal: %w", err)
	}
	if ownerless || owner == nil {
		return false, nil
	}
	if s.ownerMovesStages == nil {
		return true, nil
	}
	return s.ownerMovesStages(ctx, tx, *owner)
}
