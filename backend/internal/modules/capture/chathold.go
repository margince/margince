// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// What an extension's hold on a chat message writes. It is the ledger row and
// import verdict a classifier's `held` verdict writes. So the message shows in
// the seat's held list, and its owner opens it as any other held chat burst.
// Nothing is dropped or deleted.

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// extensionHoldReason marks a ledger row an extension hook settled, so a reader
// can tell it from a classifier's verdict and an owner's decision.
const extensionHoldReason = "extension_hold"

// audienceReasonVerdict is what the derivation stamps for a held verdict with
// no kind, mirroring activities.ReasonVerdict.
const audienceReasonVerdict = "verdict"

// holdChatMessage holds the stored message after a hook asked. A fault is
// logged and never fails the capture: the message is then filed as core would
// have, and the log names it. It reports whether a seat's ledger held it.
func (s *Sink) holdChatMessage(ctx context.Context, activity ids.UUID) (held bool) {
	err := s.db.Tx(ctx, func(tx pgx.Tx) (err error) {
		held, err = holdChatMessageTx(ctx, tx, ids.ActivityID{UUID: activity})
		return err
	})
	if err != nil {
		slog.Warn("capture: an extension asked to hold a chat message and the hold failed", "activity", activity, "err", err)
		return false
	}
	return held
}

// holdChatMessageTx holds the message for every seat that imported it. It
// places the message in a burst, as the classifier would, so one decision opens
// it again. A message no seat imported has no ledger to hold it in, and keeps
// its audience; the result is false then.
func holdChatMessageTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (bool, error) {
	rows, err := tx.Query(ctx, `SELECT user_id FROM capture_import WHERE activity_id = $1 AND user_id IS NOT NULL`, id)
	if err != nil {
		return false, fmt.Errorf("capture: reading the seats that imported a chat message: %w", err)
	}
	seats, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return false, fmt.Errorf("capture: reading the seats that imported a chat message: %w", err)
	}
	var held bool
	for _, seat := range seats {
		ok, err := holdBurstForSeatTx(ctx, tx, id, seat)
		if err != nil {
			return false, err
		}
		held = held || ok
	}
	if len(seats) == 0 {
		return false, nil
	}
	return held, narrowHeldChatTx(ctx, tx, id)
}

// holdBurstForSeatTx reports whether the seat's ledger now holds the message.
// It is false when no burst takes the message, as for a restricted activity.
func holdBurstForSeatTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, seat ids.UUID) (bool, error) {
	burst, err := assignChatBurstTx(ctx, tx, id, seat)
	if err != nil || burst.IsZero() {
		return false, err
	}
	key := threadverdict.BurstKey(burst.String())
	if err := LockThreadHoldTx(ctx, tx, key); err != nil {
		return false, err
	}
	// An answered question stays: a hold is only ever added, never replaced.
	if _, err := tx.Exec(ctx, `
		INSERT INTO capture_thread_verdict (thread_key, user_id, first_activity_id, status, disposition_reason, resolved_at, next_attempt_at)
		VALUES ($1, $2, $3, $4, $5, now(), NULL)
		ON CONFLICT (thread_key, user_id) DO UPDATE
		   SET status = EXCLUDED.status, disposition_reason = EXCLUDED.disposition_reason,
		       resolved_at = now(), next_attempt_at = NULL, claimed_by = NULL, claimed_until = NULL, updated_at = now()
		 WHERE capture_thread_verdict.status = $6`,
		key, seat, id, VerdictHeld, extensionHoldReason, VerdictPending); err != nil {
		return false, fmt.Errorf("capture: recording an extension's hold on a chat burst: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE capture_import SET verdict_status = $3
		 WHERE activity_id = $1 AND user_id = $2 AND verdict_status IS DISTINCT FROM $4`,
		id, seat, VerdictHeld, VerdictHeldByOwner); err != nil {
		return false, fmt.Errorf("capture: recording an extension's hold on a chat message: %w", err)
	}
	return true, nil
}

// narrowHeldChatTx closes the message to its participants, with the audit row
// and event every audience change writes.
func narrowHeldChatTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	var stored string
	var storedReason *string
	err := tx.QueryRow(ctx, `
		SELECT audience, audience_reason FROM activity
		 WHERE id = $1 AND audience = $2 AND archived_at IS NULL AND restricted_at IS NULL FOR NO KEY UPDATE`,
		id, audienceWorkspace).Scan(&stored, &storedReason)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("capture: reading the audience of a chat message to hold: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE activity SET audience = $2, audience_reason = $3 WHERE id = $1`,
		id, audienceParticipants, audienceReasonVerdict); err != nil {
		return fmt.Errorf("capture: holding a chat message an extension holds: %w", err)
	}
	before := map[string]any{auditedAudience: stored, auditedAudienceReason: ""}
	after := map[string]any{auditedAudience: audienceParticipants, auditedAudienceReason: audienceReasonVerdict}
	changedBefore, changedAfter := storekit.ChangedColumns(before, after)
	auditID, err := storekit.Audit(ctx, tx, "update", "activity", id.UUID, changedBefore, changedAfter)
	if err != nil {
		return err
	}
	audience := eventsapi.PublicEventActivityChangedFieldsAudience(audienceParticipants)
	return storekit.EmitEvent(ctx, tx, auditID, id.UUID, eventsapi.PublicEventActivityUpdated{
		ChangedFields: eventsapi.PublicEventActivityChangedFields{Audience: &audience},
	})
}
