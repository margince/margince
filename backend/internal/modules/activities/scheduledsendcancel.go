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
// It does not touch the timer. The job wakes, reads a row that is no longer
// scheduled, and does nothing — which is also what happens if the process dies
// between this write and any attempt to cancel the job, so there is one
// behaviour rather than two.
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

// CancelInTx is CancelScheduledSend's write, in the CALLER's transaction — the
// same reason RescheduleInTx exists. It cancels only a message that has not
// fired.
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
	// AND THE REVIEW, if this message was one a refusal froze. Cancelling
	// answers the question that review asks — not by sending, but by deciding
	// not to — and one left live shows a decider work about a dead message.
	// After the message row, in the lock order closeReview states.
	return s.closeReview(ctx, tx, id, ReviewOutcomeCancelled)
}

// closeReview ends the review this message left behind, if a review surface is
// wired and this message had one.
//
// ONE HELPER rather than the same nil check at three call sites, because the
// check is not the interesting part — the OUTCOME is, and a reader comparing
// the three sites should see only that difference between them.
//
// ALWAYS AFTER THE MESSAGE ROW HAS MOVED. That is the lock order every other
// path takes: the resume claims the scheduled_send FOR UPDATE and then reaches
// for its review. Closing the review first would take the two locks in the
// opposite order, and a cancel racing a resume would deadlock — Postgres aborts
// one of them with a fault neither caller can act on.
func (s *Store) closeReview(
	ctx context.Context, tx pgx.Tx, id ids.UUID, outcome ReviewOutcome,
) error {
	if s.reviewCloser == nil {
		return nil
	}
	return s.reviewCloser.CloseReviewForIntentTx(ctx, tx, id, outcome)
}

// resolveHeld clears the inbox card a hold raised, once the rep has acted on
// the message. A surface with no notifier wired has nothing to clear.
func (s *Store) resolveHeld(ctx context.Context, tx pgx.Tx, id ids.UUID, how HeldResolution) error {
	if s.heldNotifier == nil {
		return nil
	}
	return s.heldNotifier.ResolveHeldInTx(ctx, tx, id, how)
}
