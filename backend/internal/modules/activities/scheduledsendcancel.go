// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CancelScheduledSend withdraws a message before it fires, gives up on one
// already held, or discards one whose delivery the send checks parked.
//
// It does not touch the timer. The job wakes, finds the row no longer
// scheduled, and does nothing. A crash between this write and the timer acts
// the same way.
func (s *Store) CancelScheduledSend(ctx context.Context, id ids.UUID) error {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	if _, err := s.GetScheduledSend(ctx, id); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		return s.cancelTx(ctx, tx, id, cancellableSQL+` OR (`+deliveryParkedSQL+`)`)
	})
}

// cancellableSQL is a message that has not fired: the only kind an edit or a
// hold's answer may cancel.
const cancellableSQL = `status IN ('scheduled','held')`

// CancelInTx is CancelScheduledSend's write in the caller's transaction, as
// RescheduleInTx is. It cancels only a message that has not fired.
func (s *Store) CancelInTx(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	return s.cancelTx(ctx, tx, id, cancellableSQL)
}

func (s *Store) cancelTx(ctx context.Context, tx pgx.Tx, id ids.UUID, closable string) error {
	// Locked in a statement of its own, so the update below reads with a
	// snapshot taken after the lock: a repeat that committed while this
	// waited (lockRepeatedTx) then counts, and the discard answers 409.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM scheduled_send WHERE id = $1 FOR UPDATE`, id); err != nil {
		return fmt.Errorf("scheduled send: locking before cancelling: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE scheduled_send
		   SET status = 'cancelled', held_reason = NULL,
		       version = version + 1, updated_at = now()
		 WHERE id = $1 AND (`+closable+`)`, id)
	if err != nil {
		return fmt.Errorf("scheduled send: cancelling: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.ErrVersionSkew
	}
	if _, err := storekit.Audit(ctx, tx, "cancel", "scheduled_send", id, nil, nil); err != nil {
		return err
	}
	// Answered, like the reschedule above: a cancelled message needs no
	// decision, so its card must not outlive it.
	if err := s.resolveHeld(ctx, tx, id, HeldResolvedByRep); err != nil {
		return err
	}
	// A refusal's review is answered too: the sender decided not to send.
	// It closes after the message row, in the lock order closeReview states.
	return s.closeReview(ctx, tx, id, ReviewOutcomeCancelled)
}
