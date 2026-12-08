// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// businessReplyInFlightFor bounds how long an unanswered transmission holds
// back the account's own copy of its messages. A worker that died mid-send
// leaves the marker behind, and the copy must still be filed after it.
const businessReplyInFlightFor = 5 * time.Minute

// BusinessReplySend is what the deliveries know about one message a business
// account's link reports it sent.
type BusinessReplySend struct {
	// Activity is the reply the message was sent for; zero when Margince sent
	// no such message.
	Activity ids.ActivityID
	// InFlight is a reply to the same conversation whose outcome is not yet
	// recorded, which the message may be the copy of.
	InFlight bool
}

// BusinessReplySentTx answers which reply, sent as the account seat to
// conversation, the provider numbered providerMessageID.
func BusinessReplySentTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, provider, conversation, providerMessageID string, now time.Time) (BusinessReplySend, error) {
	var send BusinessReplySend
	var activity *ids.ActivityID
	err := tx.QueryRow(ctx, `SELECT
		(SELECT activity_id FROM comms_outbound
		  WHERE connection_id = @seat AND provider = @provider AND channel_user_id = @conversation
		    AND provider_message_id = @message AND status IN ('sent', 'parked')
		  ORDER BY sent_at DESC NULLS LAST, id LIMIT 1),
		EXISTS (SELECT 1 FROM comms_outbound
		  WHERE connection_id = @seat AND provider = @provider AND channel_user_id = @conversation
		    AND status = 'pending' AND inflight_at > @since)`,
		pgx.StrictNamedArgs{
			"seat": seat, "provider": provider, "conversation": conversation,
			"message": providerMessageID, "since": now.Add(-businessReplyInFlightFor),
		}).Scan(&activity, &send.InFlight)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return BusinessReplySend{}, fmt.Errorf("comms: finding the reply a business account's message copies: %w", err)
	}
	if activity != nil {
		send.Activity = *activity
	}
	return send, nil
}
