// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A buyer who books a slot through the booking link has answered what they
// asked for. The requests they made before booking are settled with the
// meeting as the evidence, through the same settlement row the model-judged
// pass writes (recordSettlement). The pass then skips them, and the Home row of
// the deal leaves Act now for the booked meeting.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RequestSettledByBooking is what decided_by says of a settlement the booking made.
const RequestSettledByBooking = "booking"

// SettleRequestsByBookingTx settles the open requests the booker made before
// booking, on the leads and contacts the booking names. The request's sender
// must be the booking's attendee address, so another address of the same
// contact or company settles nothing. It runs in the booking's own transaction.
func (s *Store) SettleRequestsByBookingTx(ctx context.Context, tx pgx.Tx, meeting ids.ActivityID, host ids.UserID, links []ActivityLinkInput, attendee string) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	leads, contacts, err := s.writableBookedRecords(ctx, tx, links, host)
	if err != nil || len(leads)+len(contacts) == 0 {
		return 0, err
	}
	rows, err := tx.Query(ctx, `
		SELECT a.id FROM activity a JOIN activity booked ON booked.id = $1 AND `+meetingStandsSQL("booked")+`
		 WHERE `+requestOpenAnyChannelSQL+` AND a.created_at < booked.created_at
		   AND EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = a.id
		        AND ((l.contact_id = ANY($2) AND NOT `+guestDeclinedSQL("booked", "l.contact_id")+`)
		          OR (l.lead_id = ANY($3) AND NOT `+leadGuestDeclinedSQL("booked", "l.lead_id")+`)))
		   AND lower(a.counterparty_email) = lower($4)
		 ORDER BY a.id FOR UPDATE OF a`, meeting, contacts, leads, attendee)
	if err != nil {
		return 0, fmt.Errorf("activities: reading the requests a booking answers: %w", err)
	}
	requests, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return 0, err
	}
	for _, request := range requests {
		in := RequestSettlementInput{
			Request:    RepliedRequest{RequestID: request, NewestAnswerID: meeting.UUID},
			Verdict:    RequestSettled,
			Confidence: 1,
			DecidedBy:  RequestSettledByBooking,
		}
		if err := recordSettlement(ctx, tx, in); err != nil {
			return 0, err
		}
	}
	return len(requests), nil
}
