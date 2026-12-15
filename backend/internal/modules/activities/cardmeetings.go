// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The meetings a record's top card speaks about, for one reader.
//
// next_meeting on the record pages is the soonest meeting whoever attends.
// A card that tells a reader to prepare needs the soonest one the reader sits
// in. A colleague's earlier meeting must not hide it.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CardMeeting is one booked meeting a card names, with the colleagues who
// attend it. The reader is never among Colleagues.
type CardMeeting struct {
	BookedMeeting
	Colleagues []ids.UUID
}

// CardMeetings is the reader's soonest meeting and the soonest one only
// colleagues attend. Either may be absent.
type CardMeetings struct {
	Mine   *CardMeeting
	Theirs *CardMeeting
}

// CardMeetingsInput names the reader, the window and the record's reach.
type CardMeetingsInput struct {
	// Reader is the user the card speaks to; an agent passes the user it acts for.
	Reader ids.UUID
	// After and Until bound the window by start. A meeting counts until its end
	// (occurredday.AheadSQL), so a date-only meeting today still counts.
	After, Until time.Time
	// Reach renders the page's own "this meeting is on this record" predicate
	// over alias a, binding its arguments through arg. The contact and company
	// pages link meetings by different rules, and each card must name the
	// meeting its own next_meeting field would.
	Reach func(arg func(any) int) string
}

// CardMeetingsTx reads both meetings in one statement inside the caller's
// transaction. A meeting the reader may not open is absent from the answer.
func CardMeetingsTx(ctx context.Context, tx pgx.Tx, in CardMeetingsInput) (CardMeetings, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return CardMeetings{}, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where, err := bookedMeetingWhere(ctx, in.After, arg)
	if err != nil {
		return CardMeetings{}, err
	}
	where = append(where, "("+in.Reach(arg)+")",
		fmt.Sprintf("%s <= $%d", occurredday.StartSQL("a"), arg(in.Until)))
	reader := arg(in.Reader)
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		WITH booked AS (
		  SELECT a.id, a.subject, a.occurred_at, a.occurred_precision, %[1]s AS starts,
		         ARRAY(SELECT seat.id FROM (
		                 SELECT a.host_user_id AS id
		                 UNION SELECT ap.user_id FROM activity_participant ap WHERE ap.activity_id = a.id AND %[5]s
		                 UNION SELECT inv.host_user_id FROM meeting_invitation inv WHERE inv.activity_id = a.id) seat
		                 JOIN app_user u ON u.id = seat.id AND NOT u.is_agent
		                WHERE %[2]s ORDER BY seat.id) AS seats
		    FROM activity a WHERE %[3]s)
		(SELECT true, id, subject, occurred_at, occurred_precision, seats FROM booked
		  WHERE $%[4]d = ANY(seats) ORDER BY starts, id LIMIT 1)
		UNION ALL
		(SELECT false, id, subject, occurred_at, occurred_precision, seats FROM booked
		  WHERE NOT $%[4]d = ANY(seats) AND cardinality(seats) > 0 ORDER BY starts, id LIMIT 1)`,
		occurredday.StartSQL("a"), storekit.MeetingResponsibilitySQL("a", "seat.id"),
		joinAnd(where), reader, auth.ParticipantStandsSQL("ap", "a")), args...)
	if err != nil {
		return CardMeetings{}, fmt.Errorf("read the meetings the card names: %w", err)
	}
	defer rows.Close()
	var out CardMeetings
	for rows.Next() {
		var mine bool
		var subject *string
		var meeting CardMeeting
		var seats []ids.UUID
		if err := rows.Scan(&mine, &meeting.ID, &subject, &meeting.StartsAt, &meeting.Precision, &seats); err != nil {
			return CardMeetings{}, fmt.Errorf("read the meetings the card names: %w", err)
		}
		if subject != nil {
			meeting.Subject = *subject
		}
		if mine {
			out.Mine = &meeting
			continue
		}
		meeting.Colleagues = seats
		out.Theirs = &meeting
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return CardMeetings{}, fmt.Errorf("read the meetings the card names: %w", err)
	}
	return out, nil
}
