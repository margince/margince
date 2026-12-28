// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// BookedCopyFolder retires a colleague's live calendar copy of the booked
// occurrence onto the booking, reporting whether it did. compose injects it.
type BookedCopyFolder func(ctx context.Context, tx pgx.Tx, duplicate, booking ids.ActivityID, occurrence BookedOccurrence) (bool, error)

// WithBookedCopyFolder returns a copy that folds a colleague's calendar copy
// of a booking once the host's calendar adds that colleague to it.
func (s *Sink) WithBookedCopyFolder(fold BookedCopyFolder) *Sink {
	c := *s
	c.foldBookedCopy = fold
	return &c
}

// BookedOccurrence is the event occurrence a booking holds: the provider's key
// for the event, the meeting identity of its UID and start, and that start.
type BookedOccurrence struct {
	Event connector.NaturalKey
	Kind  string
	Key   string
	Start time.Time
}

// OccurrenceOfRecord reads the occurrence a calendar record states. False when
// the record carries no UID and start, or the sink has no identity wiring.
func (s *Sink) OccurrenceOfRecord(rec connector.NormalizedRecord) (BookedOccurrence, bool) {
	kind, key := s.identityOfRecord(rec)
	if kind == "" || !rec.CrossDoorIdentity.Stated() {
		return BookedOccurrence{}, false
	}
	return BookedOccurrence{Event: rec.NaturalKey, Kind: kind, Key: key, Start: rec.CrossDoorIdentity.Occurrence}, true
}

// settleBookedRoster settles the host's calendar roster on a booking. The booking
// keeps its title and start. Every replay folds the colleagues' calendar copies,
// so a copy refused once, while archived or restricted, folds at a later replay.
func (s *Sink) settleBookedRoster(ctx context.Context, tx pgx.Tx, booking ids.ActivityID, rec connector.NormalizedRecord) error {
	err := s.stampLaterGuests(ctx, tx, booking, rec)
	occurrence, stated := s.OccurrenceOfRecord(rec)
	if err != nil || s.foldBookedCopy == nil || !stated {
		return err
	}
	_, err = FoldBookedCopiesTx(ctx, tx, s.foldBookedCopy, booking, occurrence)
	return err
}

// BookingHoldsOccurrenceTx answers whether the booking holds the meeting
// identity of the occurrence, which is what ties a stated event to the booking.
func BookingHoldsOccurrenceTx(ctx context.Context, tx pgx.Tx, booking ids.ActivityID, occurrence BookedOccurrence) (bool, error) {
	var holds bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity_identity WHERE activity_id = $1 AND identity_kind = $2 AND identity_key = $3)`,
		booking, occurrence.Kind, occurrence.Key).Scan(&holds)
	if err != nil {
		return false, fmt.Errorf("capture: reading the occurrence a booking holds: %w", err)
	}
	return holds, nil
}

// occurrenceCopiesSQL selects the live calendar copies of a booked occurrence.
// A copy of another start, or one holding another meeting identity, is another
// occurrence. occurrenceCopiesArgs fills its parameters.
const occurrenceCopiesSQL = `FROM activity a
	 WHERE a.source_system = @event_system AND a.source_id = @event_id AND a.kind = 'meeting' AND a.id <> @booking
	   AND a.archived_at IS NULL AND a.restricted_at IS NULL AND a.occurred_at = @start
	   AND NOT EXISTS (SELECT 1 FROM meeting_invitation m WHERE m.activity_id = a.id)
	   AND NOT EXISTS (SELECT 1 FROM activity_identity h
	                    WHERE h.activity_id = a.id AND h.identity_kind = @identity_kind AND h.identity_key <> @identity_key)`

func occurrenceCopiesArgs(booking ids.ActivityID, occurrence BookedOccurrence) pgx.NamedArgs {
	return pgx.NamedArgs{
		"event_system": occurrence.Event.SourceSystem, "event_id": occurrence.Event.SourceID, "booking": booking,
		"start": occurrence.Start, "identity_kind": occurrence.Kind, "identity_key": occurrence.Key,
	}
}

// BookedCopyStandsTx answers whether duplicate is still a live calendar copy of
// the occurrence. A folder asks it under the pair locks, because a calendar move
// can commit after FoldBookedCopiesTx listed the copy.
func BookedCopyStandsTx(ctx context.Context, tx pgx.Tx, duplicate, booking ids.ActivityID, occurrence BookedOccurrence) (bool, error) {
	args := occurrenceCopiesArgs(booking, occurrence)
	args["duplicate"] = duplicate
	var stands bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 `+occurrenceCopiesSQL+` AND a.id = @duplicate)`, args).Scan(&stands)
	if err != nil {
		return false, fmt.Errorf("capture: rereading a calendar copy of a booked meeting: %w", err)
	}
	return stands, nil
}

// SettleStoredBookedRosterTx is SettleStoredMeetingRosterTx for a booking. It
// adds only the colleagues who still hold a live calendar copy of the occurrence.
// The stored original is the event's first version, so the host may have removed the others since.
func SettleStoredBookedRosterTx(
	ctx context.Context, tx pgx.Tx, authority authz.Resolver, connectorName string, booking ids.ActivityID,
	seat ids.UUID, rec connector.NormalizedRecord, occurrence BookedOccurrence, evidence map[string]any,
) (LaterGuests, error) {
	holders, err := bookedCopyHoldersTx(ctx, tx, booking, occurrence)
	if err != nil || len(holders) == 0 {
		return LaterGuests{}, err
	}
	return settleStoredRosterTx(ctx, tx, authority, connectorName, booking, seat, rec,
		func(p connector.MessageParticipant) bool { return holders[correspondence.Fold(p.Email)] }, evidence)
}

// bookedCopyHoldersTx answers the address each live calendar copy of the
// occurrence gives the colleague whose calendar stored it.
func bookedCopyHoldersTx(ctx context.Context, tx pgx.Tx, booking ids.ActivityID, occurrence BookedOccurrence) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT ap.address FROM activity_participant ap JOIN activity c ON c.id = ap.activity_id
		 WHERE c.id IN (SELECT a.id `+occurrenceCopiesSQL+`)
		   AND ap.address IS NOT NULL AND ap.user_id::text = `+auth.ConnectorSeatSQL("c"),
		occurrenceCopiesArgs(booking, occurrence))
	if err != nil {
		return nil, fmt.Errorf("capture: listing who holds a calendar copy of a booked meeting: %w", err)
	}
	addresses, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("capture: reading who holds a calendar copy of a booked meeting: %w", err)
	}
	holders := make(map[string]bool, len(addresses))
	for _, address := range addresses {
		holders[correspondence.Fold(address)] = true
	}
	return holders, nil
}

// FoldBookedCopiesTx folds each live calendar copy of the booked event onto
// the booking, and answers how many it retired. A booking that no longer holds
// the occurrence takes none.
func FoldBookedCopiesTx(ctx context.Context, tx pgx.Tx, fold BookedCopyFolder, booking ids.ActivityID, occurrence BookedOccurrence) (int, error) {
	if holds, err := BookingHoldsOccurrenceTx(ctx, tx, booking, occurrence); err != nil || !holds {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT a.id `+occurrenceCopiesSQL+` ORDER BY a.id`, occurrenceCopiesArgs(booking, occurrence))
	if err != nil {
		return 0, fmt.Errorf("capture: listing the calendar copies of a booked meeting: %w", err)
	}
	copies, err := pgx.CollectRows(rows, pgx.RowTo[ids.ActivityID])
	if err != nil {
		return 0, fmt.Errorf("capture: reading the calendar copies of a booked meeting: %w", err)
	}
	retired := 0
	for _, duplicate := range copies {
		folded, err := fold(ctx, tx, duplicate, booking, occurrence)
		if err != nil {
			return retired, err
		}
		if folded {
			retired++
		}
	}
	return retired, nil
}
