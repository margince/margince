// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// unaddressedBookedOrganizers selects the organizer rows a booking wrote for
// its host without the host's address. A meeting that already has an addressed
// organizer row for its host keeps what it has.
const unaddressedBookedOrganizers = `FROM activity_participant p
	  JOIN meeting_invitation booked ON booked.activity_id = p.activity_id AND booked.host_user_id = p.user_id
	  JOIN app_user u ON u.id = p.user_id
	 WHERE p.role = 'organizer' AND p.address IS NULL AND u.email <> ''
	   AND NOT EXISTS (SELECT 1 FROM activity_participant addressed
	                    WHERE addressed.activity_id = p.activity_id AND addressed.role = 'organizer'
	                      AND addressed.user_id = p.user_id AND addressed.address IS NOT NULL)`

// bookedHostRow is one organizer row a booking wrote, its meeting, and the
// host's sign-in address.
type bookedHostRow struct {
	ID      ids.UUID
	Meeting ids.UUID
	Address string
}

// AddressBookedOrganizersTx writes the host's sign-in address and its folded
// domain on up to limit booked organizer rows after the cursor. A new booking
// gets them from stampInvitationAttendees. It returns the rows it inspected and
// how many it changed.
func AddressBookedOrganizersTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int) ([]ids.UUID, int, error) {
	return addressBookedRows(ctx, tx, after, limit, bookedAddressing{unaddressed: unaddressedBookedOrganizers, address: "u.email", who: "host"})
}

// bookedAddressing names one kind of attendee row a data task addresses. It holds
// the selection of unaddressed rows, the address SQL, and the row's name in errors.
type bookedAddressing struct{ unaddressed, address, who string }

// addressBookedRows writes the address and folded domain on up to limit selected rows
// after the cursor. It answers the rows it inspected and the count it changed.
func addressBookedRows(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, kind bookedAddressing) ([]ids.UUID, int, error) {
	rows, err := tx.Query(ctx, `SELECT p.id, p.activity_id, `+kind.address+` `+kind.unaddressed+`
		   AND p.id > $1 ORDER BY p.id LIMIT $2`, after, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("activities: reading booked %ss without an address: %w", kind.who, err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[bookedHostRow])
	if err != nil {
		return nil, 0, fmt.Errorf("activities: reading booked %ss without an address: %w", kind.who, err)
	}
	inspected := make([]ids.UUID, 0, len(found))
	meetings := make([]ids.UUID, 0, len(found))
	for _, row := range found {
		inspected = append(inspected, row.ID)
		meetings = append(meetings, row.Meeting)
	}
	if err := storekit.LockMeetingAttendeeWrites(ctx, tx, meetings...); err != nil {
		return nil, 0, err
	}
	if err := lockParticipantEvidenceParents(ctx, tx, inspected); err != nil {
		return nil, 0, err
	}
	changed := 0
	for _, row := range found {
		address, domain := storedParticipantAddress(row.Address)
		tag, err := tx.Exec(ctx, `UPDATE activity_participant SET address = $2, address_domain_folded = $3
			 WHERE id IN (SELECT p.id `+kind.unaddressed+` AND p.id = $1)`, row.ID, address, domain)
		if err != nil {
			return nil, 0, fmt.Errorf("activities: writing a booked %s's address: %w", kind.who, err)
		}
		changed += int(tag.RowsAffected())
	}
	return inspected, changed, nil
}

// CountUnaddressedBookedOrganizers counts the rows AddressBookedOrganizersTx
// has yet to write, reading at most maximum+1 of them.
func CountUnaddressedBookedOrganizers(ctx context.Context, q datatask.Querier, maximum int64) (int64, error) {
	var count int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 `+unaddressedBookedOrganizers+` LIMIT $1) unaddressed`, maximum+1).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("activities: counting booked organizers without an address: %w", err)
	}
	return count, nil
}
