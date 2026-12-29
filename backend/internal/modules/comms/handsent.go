// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/handsent"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/deliverystop"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// SentByHandReason identifies a delivery stopped after its author sent a copy.
const SentByHandReason = deliveryreason.SentByHand

type handSentCandidate struct {
	ID, Activity               ids.UUID
	Status                     string
	Reason                     *string
	PreviousCopy               *ids.UUID
	Pending, Running, Handover bool
}

const (
	handSentActivityField = "activity"
	handSentStatusField   = "status"
)

// The window opens when the message was scheduled, if it was, and not when its
// delivery was staged. So a copy sent just before the fire still counts.
var repeatedDeliverySQL = `o.user_id = @copy_seat AND o.connection_id = @copy_connection AND o.provider = @copy_provider
        AND o.channel_user_id IS NULL AND o.sender_kind = 'user' AND o.activity_id <> @copy_activity
        AND (o.status = 'pending' OR o.parked_at IS NOT NULL) AND o.sent_by_hand_activity_id IS DISTINCT FROM @copy_activity
        AND @copy_sent_at > coalesce((SELECT ` + handsent.SinceSQL("ss") + ` FROM scheduled_send ss WHERE ss.delivery_id = o.id), o.created_at)
        AND @copy_sent_at <= o.created_at + interval '24 hours'
        AND ` + handsent.Message{Subject: "o.subject", To: "o.recipients", Cc: "o.cc", Bcc: "o.bcc"}.RepeatsSQL()

// HandSentRivals counts the deliveries a captured copy could stand for.
type HandSentRivals struct {
	// Pending may be with the provider already, and then the copy may be its echo.
	Pending int
	// GivenUp are parked, and send nothing by themselves.
	GivenUp int
}

// HandSentRivalsTx counts the deliveries the captured copy could stand for.
func (s *Store) HandSentRivalsTx(ctx context.Context, tx pgx.Tx, sentCopy handsent.Copy) (HandSentRivals, error) {
	if err := auth.Require(ctx, handSentActivityField, principal.ActionRead); err != nil {
		return HandSentRivals{}, err
	}
	args, err := sentCopy.Args()
	if err != nil {
		return HandSentRivals{}, err
	}
	var rivals HandSentRivals
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE o.status = 'pending'), count(*) FILTER (WHERE o.status <> 'pending')
		  FROM comms_outbound o WHERE `+repeatedDeliverySQL, args).Scan(&rivals.Pending, &rivals.GivenUp); err != nil {
		return HandSentRivals{}, fmt.Errorf("comms: counting the deliveries a hand-sent copy repeats: %w", err)
	}
	return rivals, nil
}

// AdoptHandSentTx stops one unambiguous waiting copy under its delivery lock.
func (s *Store) AdoptHandSentTx(ctx context.Context, tx pgx.Tx, sentCopy handsent.Copy) error {
	args, err := sentCopy.Args()
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT o.id, o.activity_id, o.status, o.reason, o.sent_by_hand_activity_id, o.status = 'pending' OR o.parked_at IS NOT NULL,
        o.inflight_at IS NOT NULL, o.handover_at IS NOT NULL
        FROM comms_outbound o WHERE o.handover_at IS NULL AND `+repeatedDeliverySQL+`
        ORDER BY o.id FOR UPDATE`, args)
	if err != nil {
		return fmt.Errorf("comms: matching a hand-sent copy: %w", err)
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowToStructByPos[handSentCandidate])
	if err != nil {
		return fmt.Errorf("comms: reading hand-sent matches: %w", err)
	}
	if len(candidates) != 1 {
		if len(candidates) > 1 {
			slog.WarnContext(ctx, "comms: ambiguous hand-sent match", "matches", len(candidates))
		}
		return nil
	}
	found := candidates[0]
	if !deliverystop.Allowed(deliverystop.State{Waiting: found.Pending, Running: found.Running, Handover: found.Handover}) {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE comms_outbound SET status = 'parked', parked_at = NULL,
        reason = @reason, sent_by_hand_activity_id = @copy WHERE id = @id AND status IN ('pending','parked')`,
		pgx.NamedArgs{"id": found.ID, "copy": sentCopy.Activity, parkReasonColumn: SentByHandReason})
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("the delivery changed before it could be stopped. Refresh the email and try again: %w", apperrors.ErrConflict)
	}

	audit, err := storekit.Audit(ctx, tx, "update", "comms_outbound", found.ID,
		map[string]any{handSentStatusField: found.Status, parkReasonColumn: found.Reason, "sent_by_hand_activity_id": found.PreviousCopy},
		map[string]any{handSentStatusField: StatusParked, parkReasonColumn: SentByHandReason, "sent_by_hand_activity_id": sentCopy.Activity})
	if err != nil {
		return err
	}

	return storekit.EmitEvent(ctx, tx, audit, found.Activity, eventsapi.PublicEventActivityUpdated{
		ChangedFields: eventsapi.PublicEventActivityChangedFields{DeliveryChanged: new(true)},
	})
}
