// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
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

// businessReplySentSQL reads three facts of one seat and conversation. Which
// delivery the provider numbered @message. Whether a send is still in flight.
// And the oldest send whose outcome nobody learned, with the same words.
const businessReplySentSQL = `SELECT
	(SELECT activity_id FROM comms_outbound
	  WHERE connection_id = @seat AND provider = @provider AND channel_user_id = @conversation
	    AND provider_message_id = @message AND status IN ('sent', 'parked')
	  ORDER BY sent_at DESC NULLS LAST, id LIMIT 1),
	EXISTS (SELECT 1 FROM comms_outbound
	  WHERE connection_id = @seat AND provider = @provider AND channel_user_id = @conversation
	    AND status = 'pending' AND inflight_at > @since),
	(SELECT activity_id FROM comms_outbound
	  WHERE connection_id = @seat AND provider = @provider AND channel_user_id = @conversation
	    AND inflight_at IS NOT NULL AND provider_message_id IS NULL
	    AND (status = 'parked' OR status = 'pending' AND inflight_at <= @since)
	    AND btrim(body, E' \t\r\n') = btrim(@body, E' \t\r\n')
	  ORDER BY inflight_at, id LIMIT 1)`

// BusinessReplySentTx answers which reply, sent as the account seat to
// conversation, the provider numbered providerMessageID. A send whose worker
// died after the provider took it recorded no number. Once it is no longer in
// flight, a copy with its words is taken as its copy, so the reply is kept once.
func BusinessReplySentTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, provider, conversation, providerMessageID, body string, now time.Time) (BusinessReplySend, error) {
	var numbered, unknown *ids.ActivityID
	var inFlight bool
	err := tx.QueryRow(ctx, businessReplySentSQL, pgx.StrictNamedArgs{
		"seat": seat, "provider": provider, "conversation": conversation,
		"message": providerMessageID, "body": body, "since": now.Add(-businessReplyInFlightFor),
	}).Scan(&numbered, &inFlight, &unknown)
	if err != nil {
		return BusinessReplySend{}, fmt.Errorf("comms: finding the reply a business account's message copies: %w", err)
	}
	switch {
	case numbered != nil:
		return BusinessReplySend{Activity: *numbered}, nil
	case inFlight:
		return BusinessReplySend{InFlight: true}, nil
	case unknown != nil:
		return BusinessReplySend{Activity: *unknown}, nil
	}
	return BusinessReplySend{}, nil
}
