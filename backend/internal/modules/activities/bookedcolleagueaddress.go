// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// unaddressedBookedColleagues selects the attendee rows a booking wrote for a
// colleague without the colleague's address, with the address the booking's
// roster stored for that colleague. A meeting that lists the address already
// keeps what it has.
const unaddressedBookedColleagues = `FROM activity_participant p
	  JOIN meeting_invitation booked ON booked.activity_id = p.activity_id
	 CROSS JOIN LATERAL (SELECT listed->>'Address' AS address
	                       FROM jsonb_array_elements(coalesce(booked.appointment->'Roster', '[]'::jsonb)) listed
	                      WHERE listed->>'Basis' = 'user' AND listed->>'ID' = p.user_id::text
	                        AND coalesce(listed->>'Address', '') <> '' LIMIT 1) roster
	 WHERE p.role = 'attendee' AND p.user_id IS NOT NULL AND p.address IS NULL
	   AND NOT EXISTS (SELECT 1 FROM activity_participant held
	                    WHERE held.activity_id = p.activity_id AND lower(held.address) = lower(roster.address))`

// AddressBookedColleaguesTx writes a colleague's roster address and its folded
// domain on up to limit booked attendee rows after the cursor. A new booking
// gets them from stampInvitationAttendees. It returns the rows it inspected and
// how many it changed.
func AddressBookedColleaguesTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int) ([]ids.UUID, int, error) {
	return addressBookedRows(ctx, tx, after, limit, bookedAddressing{unaddressed: unaddressedBookedColleagues, address: "roster.address", who: "colleague"})
}

// CountUnaddressedBookedColleagues counts the rows AddressBookedColleaguesTx
// has yet to write, reading at most maximum+1 of them.
func CountUnaddressedBookedColleagues(ctx context.Context, q datatask.Querier, maximum int64) (int64, error) {
	var count int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 `+unaddressedBookedColleagues+` LIMIT $1) unaddressed`, maximum+1).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("activities: counting booked colleagues without an address: %w", err)
	}
	return count, nil
}
