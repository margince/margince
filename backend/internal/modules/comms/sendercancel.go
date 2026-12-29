// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SenderStoppedReason is what a delivery records when its sender took the
// message back before any attempt handed it to the provider.
const SenderStoppedReason = deliveryreason.SenderStoppedText

// StopBySenderTx parks a pending delivery its sender withdrew, in the caller's
// transaction. It leaves parked_at empty: the message did not fail, so the
// sender's failure queue and "Send again" must not offer it. A delivery whose
// handover started, or one already closed, answers ErrTerminal: handover_at
// stays set after any failure that does not prove the message stayed behind.
//
// The caller holds the consent_transmit lease for this delivery. Without it
// an attempt could sit between its load and its handover.
func (s *Store) StopBySenderTx(ctx context.Context, tx pgx.Tx, id ids.UUID) (ids.ActivityID, error) {
	sender, err := stagingUser(ctx)
	if err != nil {
		return ids.ActivityID{}, err
	}
	var activity ids.ActivityID
	err = tx.QueryRow(ctx, `
		UPDATE comms_outbound
		   SET status = 'parked', reason = $3
		 WHERE id = $1 AND status = 'pending' AND inflight_at IS NULL AND handover_at IS NULL
		   AND sender_kind = 'user' AND channel_user_id IS NULL AND user_id = $2
		RETURNING activity_id`, id, sender, SenderStoppedReason).Scan(&activity)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.ActivityID{}, ErrTerminal
	}
	if err != nil {
		return ids.ActivityID{}, fmt.Errorf("comms: stopping a delivery its sender withdrew: %w", err)
	}
	if _, err := storekit.Audit(ctx, tx, "update", "comms_outbound", id,
		map[string]any{"status": StatusPending},
		map[string]any{"status": StatusParked, parkReasonColumn: SenderStoppedReason}); err != nil {
		return ids.ActivityID{}, err
	}
	return activity, nil
}

// StillPending reports whether the delivery still waits to be sent. The
// dispatcher asks it under the transmit lease, because a sender's cancel
// can commit between an attempt's load and the lease it then takes.
func (s *Store) StillPending(ctx context.Context, id ids.UUID) (bool, error) {
	var pending bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT status = 'pending' FROM comms_outbound WHERE id = $1`, id).Scan(&pending)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("comms: reading whether a delivery still waits: %w", err)
	}
	return pending, nil
}
