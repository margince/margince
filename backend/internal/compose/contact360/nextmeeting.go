// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

// The next booked meeting with this contact.
//
// It reads through the CONTACT's own activity-link predicate rather than the
// account's. The two answer different questions and would give different
// answers: the soonest meeting at a company is often one this contact is not
// in, and a page that named it would tell a rep to prepare for a room they are
// not walking into.
//
// Absent means either nothing is booked or the caller cannot read meetings.
// Only `sections_omitted` separates the two, because the wire field is an
// omitempty pointer and nil and absent are the same bytes.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// nextMeetingSection reads the soonest booked meeting and who is in it.
func (s *Service) nextMeetingSection(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, now time.Time, opts AssembleOptions, out *contactsapi.Contact360) error {
	if err := requireRead(ctx, "activity"); err != nil {
		return err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	reach := fmt.Sprintf(contactReachesActivity, bind(arg(contactID))) + projectScope(opts, arg)
	where, err := activities.BookedMeetingFilter(ctx, tx, now, reach, &args)
	if err != nil {
		return err
	}
	// Who is in the room and which deal it is about, under the same grants
	// the Worklist names a next meeting's room with.
	room, err := activities.MeetingRoomColumns(ctx, arg)
	if err != nil {
		return err
	}

	var meeting commonapi.Contact360NextMeeting
	var activityID ids.UUID
	var subject *string
	var dealID *ids.UUID
	var participants []byte
	query := fmt.Sprintf(`
		SELECT a.id, a.occurred_at, a.occurred_precision, a.subject, %s
		FROM activity a
		WHERE %s ORDER BY %s, a.id LIMIT 1`, room, where, occurredday.StartSQL("a"))
	err = tx.QueryRow(ctx, query, args...).
		Scan(&activityID, &meeting.StartsAt, &meeting.OccurredPrecision, &subject, &dealID, &participants)
	if errors.Is(err, pgx.ErrNoRows) {
		// Nothing booked. That IS the answer, and the strip renders "None".
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the next meeting: %w", err)
	}

	meeting.ActivityId = openapi_types.UUID(activityID)
	meeting.Subject = subject
	inRoom, err := activities.ScanMeetingRoom(dealID, participants)
	if err != nil {
		return err
	}
	inRoom.Onto(&meeting)
	out.NextMeeting = &meeting
	return nil
}
