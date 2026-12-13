// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// A seller closing an open deal as lost, after they confirmed it, and taking
// that close back. It shares the lost stage with the close Margince makes on
// its own. It writes no correction row, because the seller did it themselves:
// the receipt is the stage history row of the move, kept by the caller.

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ConfirmedClose is what a confirmed close wrote: the stage the deal left and
// the stage history row of the move. The row is what a take-back must still find
// as the deal's newest move.
type ConfirmedClose struct {
	StageBefore ids.StageID
	HistoryID   ids.UUID
	// AuditLogID is the audit row of the close, which holds the probability override it cleared.
	AuditLogID ids.UUID
}

// CloseLostConfirmed closes one open deal as lost for a seller who confirmed it,
// in the caller's transaction. A pipeline with no lost stage answers ErrNotFound.
func (s *Store) CloseLostConfirmed(ctx context.Context, deal ids.DealID, reason string) (ConfirmedClose, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return ConfirmedClose{}, err
	}
	var out ConfirmedClose
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		lost, err := lostStageOf(ctx, tx, deal)
		if err != nil {
			return err
		}
		if lost.IsZero() {
			return apperrors.ErrNotFound
		}
		var before ids.StageID
		if err := tx.QueryRow(ctx, `SELECT stage_id FROM deal WHERE id = $1`, deal).Scan(&before); err != nil {
			return err
		}
		active, err := s.activeColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		// The target is a lost stage, so the move claims no win.
		moved, err := s.advanceOnTx(ctx, tx, deal, AdvanceDealInput{ToStageID: lost, LostReason: &reason, WonWithoutContractReason: nil}, active)
		out = ConfirmedClose{StageBefore: before, HistoryID: moved.HistoryID, AuditLogID: moved.AuditLogID}
		return err
	})
	return out, err
}

// ReopenConfirmedClose takes a confirmed close back, in the caller's
// transaction, and reports whether it did. A deal that moved again after the
// close is left as it is.
func (s *Store) ReopenConfirmedClose(ctx context.Context, deal ids.DealID, closed ConfirmedClose) (bool, error) {
	if err := auth.Require(ctx, "deal", principal.ActionUpdate); err != nil {
		return false, err
	}
	if closed.HistoryID.IsZero() {
		return false, nil
	}
	reopened := false
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := storekit.LockRow(ctx, tx, dealTable, deal.UUID, storekit.IncludeArchived); err != nil {
			return err
		}
		correction := DealCorrection{DealID: deal, StageHistoryID: &closed.HistoryID}
		from, err := stageMoveToReverse(ctx, tx, correction, closeMovedSince)
		if _, refused := errors.AsType[*CorrectionReversalError](err); refused {
			return nil
		}
		if err != nil {
			return err
		}
		active, err := s.activeColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		history := closed.HistoryID
		// The deal goes back to the open stage it left, so the move claims no win.
		if _, err := s.advanceOnTx(ctx, tx, deal, AdvanceDealInput{ToStageID: from, ReversalOf: &history, WonWithoutContractReason: nil}, active); err != nil {
			return err
		}
		if !closed.AuditLogID.IsZero() {
			correction.AuditLogID = closed.AuditLogID
			if err := s.restoreClosedProbability(ctx, tx, correction, map[string]any{}); err != nil {
				return err
			}
		}
		reopened = true
		return nil
	})
	return reopened, err
}
