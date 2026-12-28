// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// One meeting stored as two live rows is folded onto one of them. The calendar
// sync and the repair data tasks share this rule, so a pair the sync keeps is
// one the tasks keep too.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
)

// foldMeetingDuplicateTx retires duplicate onto survivor when that loses
// nothing. A booked survivor first takes the copy's outcome, notes, links and
// filed rows, so a copy a member worked on folds too.
// The caller has proved that seat's calendar binds the event to survivor.
// calendar names the account the event came from, or is empty when any
// connected calendar of the duplicate's provider will do. It answers whether
// the duplicate was retired.
func foldMeetingDuplicateTx(
	ctx context.Context, tx pgx.Tx, meetings *activities.Store,
	duplicate, survivor ids.ActivityID, seat ids.UUID, calendar string,
) (bool, error) {
	live, err := lockFoldPair(ctx, tx, duplicate, survivor)
	if err != nil || !live {
		return false, err
	}
	booked, err := meetingIsBooked(ctx, tx, survivor)
	if err != nil {
		return false, err
	}
	if !booked {
		if notes, err := activities.MeetingCopyHasInternalNotesTx(ctx, tx, duplicate); err != nil || notes {
			return false, err
		}
		if widens, err := activities.MeetingCopyWidensReadersTx(ctx, tx, duplicate, survivor); err != nil || widens {
			return false, err
		}
	}
	retirable, err := copyRetiresCleanly(ctx, tx, duplicate, survivor, seat, calendar, booked)
	if err != nil || !retirable {
		return false, err
	}
	if booked {
		if carried, err := meetings.CarryBookedCopyTx(ctx, tx, duplicate, survivor); err != nil || !carried {
			return false, err
		}
	}
	if err := capture.CarryImportTx(ctx, tx, duplicate, survivor, seat); err != nil {
		return false, err
	}
	if err := meetings.RetireMeetingCopyTx(ctx, tx, duplicate, survivor); err != nil {
		return false, err
	}
	// The organizer's import may have come over with the copy, and the survivor
	// may be the guest's row a human worked on.
	if _, err := meetings.ClaimOrganizerHostTx(ctx, tx, survivor); err != nil {
		return false, err
	}
	// The survivor's audience follows the seats now recorded on it.
	return true, activities.RecomputeAudiencesTx(ctx, tx, []ids.ActivityID{survivor})
}

// lockFoldPair locks both rows in id order, so two folds of one pair cannot
// deadlock, and answers whether both are still live and unrestricted. The
// checks after it judge rows that stay as read until the fold commits.
func lockFoldPair(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID) (bool, error) {
	if err := storekit.LockMeetingAttendeeWrites(ctx, tx, duplicate.UUID, survivor.UUID); err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `
		SELECT archived_at IS NULL AND restricted_at IS NULL FROM activity
		 WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`, duplicate, survivor)
	if err != nil {
		return false, fmt.Errorf("compose: locking a meeting stored twice: %w", err)
	}
	open, err := pgx.CollectRows(rows, pgx.RowTo[bool])
	if err != nil {
		return false, fmt.Errorf("compose: reading a meeting stored twice: %w", err)
	}
	return len(open) == 2 && open[0] && open[1], nil
}

// sameImportAccess compares the import fields that decide who may read a
// meeting: the posture and the verdict.
const sameImportAccess = `(kept.posture_at_import, kept.verdict_status, kept.verdict_reason, kept.verdict_reasons)
	IS NOT DISTINCT FROM (other.posture_at_import, other.verdict_status, other.verdict_reason, other.verdict_reasons)`

// sameImporter matches two import rows of one importer: one seat, or one
// shared mailbox, which names no seat.
const sameImporter = `(kept.user_id, kept.connection_id) IS NOT DISTINCT FROM (other.user_id, other.connection_id)`

// meetingIsBooked answers whether a booking stands behind the meeting.
func meetingIsBooked(ctx context.Context, tx pgx.Tx, meeting ids.ActivityID) (bool, error) {
	var booked bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM meeting_invitation WHERE activity_id = $1)`, meeting).Scan(&booked)
	if err != nil {
		return false, fmt.Errorf("compose: reading whether a booking stands behind a meeting: %w", err)
	}
	return booked, nil
}

// copyRetiresBaseSQL holds what every retirement needs. The calendar is still
// connected, the importers read the survivor as they read the copy, and no
// booking stands behind the copy.
const copyRetiresBaseSQL = `
		SELECT EXISTS (SELECT 1 FROM capture_connection c JOIN activity d ON d.id = $1
		                WHERE c.provider = d.source_system AND c.user_id = $3 AND c.status = 'connected'
		                  AND ($4 = '' OR lower(btrim(c.account_label)) = lower(btrim($4))))
		   AND NOT EXISTS (SELECT 1 FROM capture_import other
		                    WHERE other.activity_id = $1 AND other.user_id IS DISTINCT FROM $3
		                      AND NOT EXISTS (SELECT 1 FROM capture_import kept
		                                       WHERE kept.activity_id = $2 AND ` + sameImporter + `
		                                         AND ` + sameImportAccess + `))
		   AND NOT EXISTS (SELECT 1 FROM capture_import kept
		                    JOIN capture_import other ON other.activity_id = $1 AND other.user_id = kept.user_id
		                   WHERE kept.activity_id = $2 AND kept.user_id = $3
		                     AND NOT ` + sameImportAccess + `)
		   AND NOT EXISTS (SELECT 1 FROM meeting_invitation booked WHERE booked.activity_id = $1)`

// copyRetiresUnbookedSQL is what a retirement with no booking behind the
// survivor adds. No member changed the copy, and the survivor holds every
// link of the copy. A booking carries both over instead.
var copyRetiresUnbookedSQL = `
		   AND NOT EXISTS (SELECT 1 FROM audit_log worked
		                    WHERE worked.entity_type = 'activity' AND worked.entity_id = $1 AND ` + meetingoutcome.UserWorkSQL("worked") + `)
		   AND NOT EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = $1 AND NOT EXISTS (
		         SELECT 1 FROM activity_link s WHERE s.activity_id = $2 AND s.entity_type = l.entity_type
		            AND (s.contact_id, s.company_id, s.deal_id, s.lead_id, s.project_id)
		                IS NOT DISTINCT FROM (l.contact_id, l.company_id, l.deal_id, l.lead_id, l.project_id)))`

// copyRetiresCleanly answers whether archiving the copy loses nothing.
//   - The seat still has the copy's calendar connected.
//   - Every other importer of the copy imports the survivor with the same
//     posture and verdict, and so does the seat where it has both.
//   - No booking stands behind the copy.
//   - Unless the survivor is a booking, which carries them over: no member or
//     agent changed the copy, and every record it is filed under is the
//     survivor's too.
func copyRetiresCleanly(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID, seat ids.UUID, calendar string, booked bool) (bool, error) {
	query := copyRetiresBaseSQL
	if !booked {
		query += copyRetiresUnbookedSQL
	}
	var clean bool
	if err := tx.QueryRow(ctx, query, duplicate, survivor, seat, calendar).Scan(&clean); err != nil {
		return false, fmt.Errorf("compose: reading whether a calendar copy retires cleanly: %w", err)
	}
	return clean, nil
}

// calendarCopySeatTx answers the seat whose calendar stamped the duplicate, and
// whether that seat is on the survivor already, as an importer or a bound guest.
// found is false for a duplicate that is archived or gone.
func calendarCopySeatTx(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID) (seat *ids.UUID, onSurvivor, found bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT `+auth.ConnectorSeatSQL("d")+`::uuid,
		       EXISTS (SELECT 1 FROM capture_import ci WHERE ci.activity_id = $2 AND ci.user_id::text = `+auth.ConnectorSeatSQL("d")+`)
		    OR EXISTS (SELECT 1 FROM activity_participant ap JOIN activity s ON s.id = ap.activity_id
		                WHERE ap.activity_id = $2 AND ap.user_id::text = `+auth.ConnectorSeatSQL("d")+`
		                  AND `+auth.ParticipantStandsSQL("ap", "s")+`)
		  FROM activity d WHERE d.id = $1 AND d.archived_at IS NULL`, duplicate, survivor).Scan(&seat, &onSurvivor)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, fmt.Errorf("compose: reading whose calendar stored a meeting copy: %w", err)
	}
	return seat, onSurvivor, true, nil
}

// foldCapturedMeeting is the sink's capture.MeetingFolder. The seat folded for
// is the one whose calendar stamped the duplicate. An unproven fold also needs
// that seat to be on the survivor already, as an importer or a bound guest.
func foldCapturedMeeting(meetings *activities.Store) capture.MeetingFolder {
	return func(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID, proven bool) (bool, error) {
		seat, onSurvivor, found, err := calendarCopySeatTx(ctx, tx, duplicate, survivor)
		if err != nil || !found || seat == nil || (!proven && !onSurvivor) {
			return false, err
		}
		return foldMeetingDuplicateTx(ctx, tx, meetings, duplicate, survivor, *seat, "")
	}
}

// foldBookedCopy is activities' BookedCopyFolder: a colleague's calendar copy
// of a booking folds onto it once that colleague is on the booking.
func foldBookedCopy(meetings *activities.Store) activities.BookedCopyFolder {
	return func(ctx context.Context, tx pgx.Tx, duplicate, booking ids.ActivityID) (bool, error) {
		seat, onBooking, found, err := calendarCopySeatTx(ctx, tx, duplicate, booking)
		if err != nil || !found || seat == nil || !onBooking {
			return false, err
		}
		return foldMeetingDuplicateTx(ctx, tx, meetings, duplicate, booking, *seat, "")
	}
}

// foldBookedOccurrenceCopy is capture's BookedCopyFolder. The copy was listed
// before the pair locks, so it folds only if it still holds the booked occurrence.
func foldBookedOccurrenceCopy(meetings *activities.Store) capture.BookedCopyFolder {
	fold := foldBookedCopy(meetings)
	return func(ctx context.Context, tx pgx.Tx, duplicate, booking ids.ActivityID, occurrence capture.BookedOccurrence) (bool, error) {
		live, err := lockFoldPair(ctx, tx, duplicate, booking)
		if err != nil || !live {
			return false, err
		}
		if stands, err := capture.BookedCopyStandsTx(ctx, tx, duplicate, booking, occurrence); err != nil || !stands {
			return false, err
		}
		return fold(ctx, tx, duplicate, booking)
	}
}

// keepOrganizerHost hands a meeting a calendar sync replays to its organizer.
func keepOrganizerHost(meetings *activities.Store) capture.MeetingHostKeeper {
	return func(ctx context.Context, tx pgx.Tx, meeting ids.ActivityID) error {
		_, err := meetings.ClaimOrganizerHostTx(ctx, tx, meeting)
		return err
	}
}

// foldSeriesSplitsTx folds each meeting a split series replaced at meeting's
// slot on seat's calendar onto the split series' meeting. Calendar capture and
// the repair task share it. It answers how many it folded.
func foldSeriesSplitsTx(
	ctx context.Context, tx pgx.Tx, meetings *activities.Store, meeting ids.ActivityID, seat ids.UUID,
) (int, error) {
	splits, err := activities.SeriesSplitsTx(ctx, tx, meeting, seat)
	if err != nil {
		return 0, err
	}
	folded := 0
	for _, split := range splits {
		done, err := foldSeriesSplitTx(ctx, tx, meetings, split, seat)
		if err != nil {
			return folded, err
		}
		if done {
			folded++
		}
	}
	return folded, nil
}

// foldSeriesSplitTx locks the pair and asks the rule again before it folds,
// because the pair was found before the lock. A pair that no longer holds, or
// whose replaced row does not retire cleanly, stays.
func foldSeriesSplitTx(
	ctx context.Context, tx pgx.Tx, meetings *activities.Store, split activities.SeriesSplit, seat ids.UUID,
) (bool, error) {
	live, err := lockFoldPair(ctx, tx, split.Replaced, split.Survivor)
	if err != nil || !live {
		return false, err
	}
	stands, err := activities.SeriesSplitStandsTx(ctx, tx, split, seat)
	if err != nil || !stands {
		return false, err
	}
	folded, err := foldMeetingDuplicateTx(ctx, tx, meetings, split.Replaced, split.Survivor, seat, "")
	if err == nil && !folded {
		slog.WarnContext(ctx, "compose: a meeting split into a new series stays stored twice because the old row does not retire cleanly",
			"old", split.Replaced.String(), "new", split.Survivor.String())
	}
	return folded, err
}

// foldCapturedSeriesSplits is the sink's capture.SeriesSplitFolder.
func foldCapturedSeriesSplits(meetings *activities.Store) capture.SeriesSplitFolder {
	return func(ctx context.Context, tx pgx.Tx, meeting ids.ActivityID, seat ids.UUID) error {
		_, err := foldSeriesSplitsTx(ctx, tx, meetings, meeting, seat)
		return err
	}
}
