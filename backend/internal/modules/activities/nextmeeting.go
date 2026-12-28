// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Is anything booked with this record, and when.
//
// WHY IT IS NOT A SCAN OF THE TIMELINE. The deal card used to answer this by
// walking the page of activities it had already read — 25 rows, newest first.
// That page is a summary, and an absence derived from a summary is not an
// absence: a deal with 25 rows of notes and mail newer than the meeting would
// report nothing booked while the meeting sat on page two, and the card would
// then tell a rep to arrange what they had already arranged.
//
// So the question is asked of the database, ordered the way the answer needs,
// bounded to one row. The same shape compose/contact360's next-meeting section
// already uses for a contact; this is its sibling for any linked record, which
// is why it lives in the module rather than in one of the two readers.
//
// A BOOKED MEETING IS ONE WITHOUT A CONTRARY STATUS. meeting_status NULL means
// nobody recorded one, which is the ordinary case for a meeting somebody typed
// in, and reading it as "not booked" would hide most of the calendar. Only an
// explicit non-booked status (cancelled, proposed) takes a meeting out of the
// answer.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// BookedMeeting is the next thing on the calendar with a record: enough to say
// that something is agreed and to name it, not the meeting's full row.
type BookedMeeting struct {
	ID       ids.UUID
	Subject  string
	StartsAt time.Time
	// Precision is PrecisionDay when StartsAt is only a date's anchor.
	Precision string
}

// NextBookedMeetingInput narrows the question to one record.
type NextBookedMeetingInput struct {
	// EntityType and EntityID name the record the meeting must be linked to,
	// in the same vocabulary every other link read uses.
	EntityType string
	EntityID   ids.UUID
	// After is the caller's clock, injected so a test can pin it: a meeting must
	// still be ahead of it (occurredday.AheadSQL).
	After time.Time
}

// NextBookedMeeting answers the soonest booked meeting linked to a record,
// reporting whether there is one at all.
//
// No meeting is a real answer and not an error: "nothing is booked" is the
// finding a caller is asking for as often as the meeting itself.
func (s *Store) NextBookedMeeting(
	ctx context.Context, in NextBookedMeetingInput,
) (BookedMeeting, bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return BookedMeeting{}, false, err
	}
	var meeting BookedMeeting
	var found bool
	err := s.tx(ctx, func(tx pgx.Tx) (err error) {
		meeting, found, err = nextBookedMeeting(ctx, tx, in)
		return err
	})
	return meeting, found, err
}

// NextBookedMeetingTx is NextBookedMeeting inside a caller-opened transaction,
// for a composite read whose sections must describe one instant. Same gate,
// same query; only the transaction is borrowed.
func (s *Store) NextBookedMeetingTx(
	ctx context.Context, tx pgx.Tx, in NextBookedMeetingInput,
) (BookedMeeting, bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return BookedMeeting{}, false, err
	}
	return nextBookedMeeting(ctx, tx, in)
}

func nextBookedMeeting(
	ctx context.Context, tx pgx.Tx, in NextBookedMeetingInput,
) (BookedMeeting, bool, error) {
	target, ok := linkTargetOf(in.EntityType)
	if !ok {
		return BookedMeeting{}, false, &InvalidLinkTypeError{EntityType: in.EntityType}
	}
	// The record the question is narrowed to is gated before it is answered:
	// "is anything booked with this deal" tells the asker the deal exists, so
	// a record out of their scope answers not-found rather than "nothing".
	if err := auth.EnsureVisible(ctx, tx, in.EntityType, in.EntityID); err != nil {
		return BookedMeeting{}, false, err
	}
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	where, err := bookedMeetingWhere(ctx, in.After, arg)
	if err != nil {
		return BookedMeeting{}, false, err
	}
	where = append(where, "EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = a.id AND "+target.linkedSQL("l", arg(in.EntityID))+")")
	var meeting BookedMeeting
	var subject *string
	err = tx.QueryRow(ctx, `SELECT a.id, a.subject, a.occurred_at, a.occurred_precision
		FROM activity a
		WHERE `+joinAnd(where)+`
		ORDER BY `+occurredday.StartSQL("a")+`, a.id
		LIMIT 1`, args...).Scan(&meeting.ID, &subject, &meeting.StartsAt, &meeting.Precision)
	if errors.Is(err, pgx.ErrNoRows) {
		return BookedMeeting{}, false, nil
	}
	if err != nil {
		return BookedMeeting{}, false, fmt.Errorf("read the next booked meeting: %w", err)
	}
	if subject != nil {
		meeting.Subject = *subject
	}
	return meeting, true, nil
}

func bookedMeetingWhere(ctx context.Context, after time.Time, arg func(any) int) ([]string, error) {
	scope, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	where := bookedMeetingTerms(after, arg)
	if scope != "" {
		where = append(where, scope)
	}
	return where, nil
}

func bookedMeetingTerms(after time.Time, arg func(any) int) []string {
	return []string{
		"a.kind = 'meeting'",
		activityLive,
		"(a.meeting_status IS NULL OR a.meeting_status = 'booked')",
		occurredday.AheadSQL("a", fmt.Sprintf("$%d", arg(after))),
	}
}

// BookedMeetingFilter checks only meetings in the record's reach before a card picks one.
func BookedMeetingFilter(ctx context.Context, tx pgx.Tx, after time.Time, reach string, args *[]any) (string, error) {
	arg := func(v any) int { *args = append(*args, v); return len(*args) }
	where := joinAnd(append(bookedMeetingTerms(after, arg), "("+reach+")"))
	scope, err := auth.ActivityContentAmong(ctx, tx, "a", "SELECT a.id FROM activity a WHERE "+where, *args, arg)
	if err != nil {
		return "", err
	}
	if scope == "" {
		return where, nil
	}
	return where + " AND (" + scope + ")", nil
}
