// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// BookedCopyFolder retires a colleague's live calendar copy of a booking onto
// the booking, reporting whether it did. compose injects it.
type BookedCopyFolder func(ctx context.Context, tx pgx.Tx, duplicate, booking ids.ActivityID) (bool, error)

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
// keeps its title and start. A colleague the roster adds, who already holds a
// calendar copy of the event, has that copy folded onto the booking.
func (s *Sink) settleBookedRoster(ctx context.Context, tx pgx.Tx, booking ids.ActivityID, rec connector.NormalizedRecord) error {
	changed, err := s.stampLaterGuests(ctx, tx, booking, rec)
	occurrence, stated := s.OccurrenceOfRecord(rec)
	if err != nil || !changed || s.foldBookedCopy == nil || !stated {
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

// FoldBookedCopiesTx folds each live calendar copy of the booked event onto
// the booking, and answers how many it retired. A booking that no longer holds
// the occurrence takes none. A copy of another start, or one holding another
// meeting identity, is another occurrence and stays.
func FoldBookedCopiesTx(ctx context.Context, tx pgx.Tx, fold BookedCopyFolder, booking ids.ActivityID, occurrence BookedOccurrence) (int, error) {
	if holds, err := BookingHoldsOccurrenceTx(ctx, tx, booking, occurrence); err != nil || !holds {
		return 0, err
	}
	rows, err := tx.Query(ctx, `
		SELECT a.id FROM activity a
		 WHERE a.source_system = $1 AND a.source_id = $2 AND a.kind = 'meeting' AND a.id <> $3
		   AND a.archived_at IS NULL AND a.restricted_at IS NULL AND a.occurred_at = $4
		   AND NOT EXISTS (SELECT 1 FROM meeting_invitation m WHERE m.activity_id = a.id)
		   AND NOT EXISTS (SELECT 1 FROM activity_identity h
		                    WHERE h.activity_id = a.id AND h.identity_kind = $5 AND h.identity_key <> $6)
		 ORDER BY a.id`, occurrence.Event.SourceSystem, occurrence.Event.SourceID, booking, occurrence.Start, occurrence.Kind, occurrence.Key)
	if err != nil {
		return 0, fmt.Errorf("capture: listing the calendar copies of a booked meeting: %w", err)
	}
	copies, err := pgx.CollectRows(rows, pgx.RowTo[ids.ActivityID])
	if err != nil {
		return 0, fmt.Errorf("capture: reading the calendar copies of a booked meeting: %w", err)
	}
	retired := 0
	for _, duplicate := range copies {
		folded, err := fold(ctx, tx, duplicate, booking)
		if err != nil {
			return retired, err
		}
		if folded {
			retired++
		}
	}
	return retired, nil
}
