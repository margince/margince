// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// ownDomainsPriorTask is the data task whose own-domain folding other meeting tasks build on.
const ownDomainsPriorTask = "core/1792909145"

// bookedMeetingsPriorTask is the prerequisite the own-domain and booked-meeting tasks share.
const bookedMeetingsPriorTask = "core/1790401807"

// BookedMeetingsDataTask folds the calendar copies a meeting booked in Margince
// gained from a colleague's calendar before a colleague's address stood on the
// booking. The booking keeps its outcome, notes and links, takes the copy's,
// and the copy is archived. A pair that holds two outcomes, two sets of notes
// or two audiences stays as it is. It is exported so the integration lane runs
// the task the engine registers.
func BookedMeetingsDataTask(pool *pgxpool.Pool) datatask.Task {
	meetings := activities.NewStore(InstallationDB(pool))
	return datatask.Task{
		ID: "core/1797513900_booked_meetings_one_copy", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1797513900_booked_meetings_one_copy"),
		Requires: []string{bookedMeetingsPriorTask, ownDomainsPriorTask},
		Steps: []datatask.Step{
			foldStep("address_booked_colleagues", "the booking writes the same colleague address on the attendee row it inserts, without a separate audit",
				activities.AddressBookedColleaguesTx, activities.CountUnaddressedBookedColleagues),
			{
				Name: "retire_unclaimed_copies", Limit: 100, MinLimit: 1,
				Audit:    datatask.AuditPolicy{PerRecord: true},
				Estimate: estimateCalendarCopies(calendarCopiesSQL),
				Batch: func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
					return retireCalendarCopiesBatch(ctx, tx, meetings, in, calendarCopiesSQL, true)
				},
			},
			{
				Name: "retire_identity_holding_copies", Limit: 100, MinLimit: 1,
				Audit:    datatask.AuditPolicy{PerRecord: true},
				Estimate: estimateBookedCopiesHoldingIdentity,
				Batch: func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
					return retireIdentityHoldingCopiesBatch(ctx, tx, meetings, in)
				},
			},
		},
	}
}

// bookedCopiesSQL selects each live calendar meeting that carries the event a
// booking delivered, under the event id in the invitation's receipt. The batch
// folds only a copy that holds the booking's current meeting identity. An event
// id alone can match another occurrence or an old slot.
const bookedCopiesSQL = `
	FROM activity own
	JOIN meeting_invitation booked ON booked.provider = own.source_system AND booked.receipt->>'event_id' = own.source_id
	JOIN activity booking ON booking.id = booked.activity_id
	WHERE own.kind = 'meeting' AND own.archived_at IS NULL AND own.restricted_at IS NULL
	  AND booking.archived_at IS NULL AND booking.restricted_at IS NULL AND booking.id <> own.id
	  AND NOT EXISTS (SELECT 1 FROM meeting_invitation own_booking WHERE own_booking.activity_id = own.id)`

func estimateBookedCopiesHoldingIdentity(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
	if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
		return 0, false, err
	}
	var count int64
	if err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 `+bookedCopiesSQL+` LIMIT $1) capped`, maximum+1).Scan(&count); err != nil {
		return 0, false, fmt.Errorf("compose: estimating calendar copies of booked meetings: %w", err)
	}
	return min(count, maximum), count > maximum, nil
}

// retireIdentityHoldingCopiesBatch folds each copy bookedCopiesSQL names, after
// the cursor, onto its booking when the copy's seat is on the booking.
func retireIdentityHoldingCopiesBatch(
	ctx context.Context, tx pgx.Tx, meetings *activities.Store, in datatask.BatchIn,
) (datatask.BatchOut, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return datatask.BatchOut{}, err
	}
	after, err := datatask.UUIDCursor(in.Cursor)
	if err != nil {
		return datatask.BatchOut{}, err
	}
	rows, err := tx.Query(ctx, `SELECT own.id, booking.id `+bookedCopiesSQL+` AND own.id > $1 ORDER BY own.id LIMIT $2`, after, in.Limit)
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("compose: listing calendar copies of booked meetings: %w", err)
	}
	type pair struct{ copyID, booking ids.UUID }
	page, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (pair, error) {
		var p pair
		return p, row.Scan(&p.copyID, &p.booking)
	})
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("compose: reading calendar copies of booked meetings: %w", err)
	}
	scanned := make([]ids.UUID, 0, len(page))
	retired := 0
	for _, p := range page {
		scanned = append(scanned, p.copyID)
		holds, err := activities.BookedMeetingHoldsIdentityTx(ctx, tx, ids.From[ids.ActivityKind](p.booking), ids.From[ids.ActivityKind](p.copyID))
		if err != nil {
			return datatask.BatchOut{}, err
		}
		if !holds {
			continue
		}
		folded, err := foldBookedCopy(meetings)(ctx, tx, ids.From[ids.ActivityKind](p.copyID), ids.From[ids.ActivityKind](p.booking))
		if err != nil {
			return datatask.BatchOut{}, err
		}
		if folded {
			retired++
		}
	}
	return datatask.AdvanceUUID(in, scanned, retired)
}
