// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/deliverystop"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SentByHandReason identifies a delivery stopped after its author sent a copy.
const SentByHandReason = deliveryreason.SentByHand

// HandSentCopy carries the captured mailbox evidence used to stop a duplicate.
type HandSentCopy struct {
	Seat, Connection  ids.UUID
	Activity          ids.ActivityID
	Provider, Subject string
	To, Cc, Bcc       []string
	SentAt            time.Time
}

type handSentCandidate struct {
	ID, Activity               ids.UUID
	Status                     string
	Reason                     *string
	PreviousCopy               *ids.UUID
	Pending, Running, Handover bool
}

const (
	handSentProviderField = "provider"
	handSentActivityField = "activity"
	handSentStatusField   = "status"
)

// AdoptHandSentTx stops one unambiguous waiting copy under its delivery lock.
func (s *Store) AdoptHandSentTx(ctx context.Context, tx pgx.Tx, sentCopy HandSentCopy) error {
	to, err := json.Marshal(append([]string{}, sentCopy.To...))
	if err != nil {
		return err
	}
	cc, err := json.Marshal(append([]string{}, sentCopy.Cc...))
	if err != nil {
		return err
	}
	bcc, err := json.Marshal(append([]string{}, sentCopy.Bcc...))
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT id, activity_id, status, reason, sent_by_hand_activity_id, status = 'pending' OR parked_at IS NOT NULL,
        inflight_at IS NOT NULL, handover_at IS NOT NULL
        FROM comms_outbound o WHERE user_id = @seat AND connection_id = @connection AND provider = @provider
        AND channel_user_id IS NULL AND sender_kind = 'user' AND activity_id <> @activity
        AND (status = 'pending' OR parked_at IS NOT NULL) AND sent_by_hand_activity_id IS DISTINCT FROM @activity
        AND NOT EXISTS (SELECT 1 FROM comms_outbound own WHERE own.activity_id = @activity)
        AND handover_at IS NULL AND @sent_at > created_at AND @sent_at <= created_at + interval '24 hours'
        AND lower(btrim(subject)) = lower(btrim(@subject))
        AND ARRAY(SELECT DISTINCT lower(btrim(value)) FROM jsonb_array_elements_text(recipients) ORDER BY 1)
          = ARRAY(SELECT DISTINCT lower(btrim(value)) FROM jsonb_array_elements_text(@recipients::jsonb) ORDER BY 1)
        AND ARRAY(SELECT DISTINCT lower(btrim(value)) FROM jsonb_array_elements_text(coalesce(cc, '[]'::jsonb)) ORDER BY 1)
          = ARRAY(SELECT DISTINCT lower(btrim(value)) FROM jsonb_array_elements_text(@cc::jsonb) ORDER BY 1)
        AND ARRAY(SELECT DISTINCT lower(btrim(value)) FROM jsonb_array_elements_text(coalesce(bcc,'[]'::jsonb)) ORDER BY 1)
 = ARRAY(SELECT DISTINCT lower(btrim(value)) FROM jsonb_array_elements_text(@bcc::jsonb) ORDER BY 1)
 ORDER BY id FOR UPDATE`, pgx.NamedArgs{
		"seat": sentCopy.Seat, "connection": sentCopy.Connection, handSentProviderField: sentCopy.Provider, handSentActivityField: sentCopy.Activity,
		"sent_at": sentCopy.SentAt, "subject": sentCopy.Subject, "recipients": to, "cc": cc, "bcc": bcc,
	})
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

	return storekit.EmitEvent(ctx, tx, audit, found.Activity, crmcontracts.PublicEventActivityUpdated{
		ChangedFields: crmcontracts.PublicEventActivityChangedFields{DeliveryChanged: new(true)},
	})
}
