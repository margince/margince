// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/gcal"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/originalstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// BookedLateColleaguesDataTask adds the colleagues the host's calendar lists,
// and who still hold a live calendar copy, to the booking behind each live
// booked meeting. It then folds each copy onto the booking. A pair that holds
// two outcomes, two sets of notes or two audiences stays as it is. It is
// exported so the integration lane runs the task the engine registers.
func BookedLateColleaguesDataTask(pool *pgxpool.Pool) datatask.Task {
	meetings := activities.NewStore(InstallationDB(pool))
	authority := IdentityService(pool)
	return datatask.Task{
		ID: "core/1797592700_booked_meetings_late_colleagues", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1797592700_booked_meetings_late_colleagues"),
		Requires: []string{bookedMeetingsPriorTask, ownDomainsPriorTask},
		Steps: []datatask.Step{{
			Name: "join_late_colleagues", Limit: 100, MinLimit: 1,
			Audit:    datatask.AuditPolicy{PerRecord: true},
			Estimate: estimateStoredOriginals(hostOriginalsSQL, googleCalendar),
			Batch: func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
				return joinLateColleaguesBatch(ctx, tx, meetings, authority, in)
			},
		}},
	}
}

// hostOriginalsSQL selects the stored original of each event a live booking
// delivered and has not released. A store keeps the first original of an event,
// so the batch acts only on one the host's own calendar stored. The host's
// accounts fold into one row, as the cursor pages by original.
var hostOriginalsSQL = `
	FROM raw_capture rc
	JOIN meeting_invitation booked ON booked.provider = rc.source_system AND booked.receipt->>'event_id' = rc.source_id
	JOIN activity booking ON booking.id = booked.activity_id
	LEFT JOIN LATERAL (SELECT array_agg(c.account_label) FILTER (WHERE c.account_label IS NOT NULL) AS labels
	  FROM capture_connection c WHERE c.provider = booked.provider AND c.user_id = booked.host_user_id) host ON true
	WHERE rc.source_system = ANY($1) AND booking.archived_at IS NULL AND booking.restricted_at IS NULL
	  AND ` + activities.InvitationHoldsMeetingSQL("booked")

type hostOriginal struct {
	id, booking, host ids.UUID
	calendars         []string
	sourceID          string
	payload           []byte
}

func joinLateColleaguesBatch(
	ctx context.Context, tx pgx.Tx, meetings *activities.Store, authority authz.Resolver, in datatask.BatchIn,
) (datatask.BatchOut, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return datatask.BatchOut{}, err
	}
	after, err := datatask.UUIDCursor(in.Cursor)
	if err != nil {
		return datatask.BatchOut{}, err
	}
	rows, err := tx.Query(ctx, `SELECT rc.id, booking.id, booked.host_user_id, coalesce(host.labels, '{}'), rc.source_id, `+
		originalstore.SQL("rc")+` `+hostOriginalsSQL+` AND rc.id > $2 ORDER BY rc.id LIMIT $3`, googleCalendar, after, in.Limit)
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("compose: listing stored originals of booked meetings: %w", err)
	}
	originals, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (hostOriginal, error) {
		var o hostOriginal
		return o, row.Scan(&o.id, &o.booking, &o.host, &o.calendars, &o.sourceID, &o.payload)
	})
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("compose: reading stored originals of booked meetings: %w", err)
	}
	scanned := make([]ids.UUID, 0, len(originals))
	changed := 0
	for _, o := range originals {
		scanned = append(scanned, o.id)
		if o.payload, err = originalstore.RepairPayload(ctx, o.payload); err != nil {
			return datatask.BatchOut{}, err
		}
		joined, err := joinLateColleagues(ctx, tx, meetings, authority, o, in.RunID)
		if err != nil {
			return datatask.BatchOut{}, err
		}
		if joined {
			changed++
		}
	}
	return datatask.AdvanceUUID(in, scanned, changed)
}

// joinLateColleagues settles one stored original on its booking when the host's
// calendar stored it and the booking still holds its occurrence. It then folds
// the copies of the colleagues on it.
func joinLateColleagues(
	ctx context.Context, tx pgx.Tx, meetings *activities.Store, authority authz.Resolver, o hostOriginal, run ids.UUID,
) (bool, error) {
	raw, err := decodeStoredOriginal(o.payload)
	if err != nil {
		return false, nil //nolint:nilerr // an original no parser reads is skipped, as live capture skips it
	}
	calendar, err := gcal.SelfAddress(raw)
	if err != nil || calendar == "" || !slices.ContainsFunc(o.calendars, func(label string) bool {
		return strings.EqualFold(strings.TrimSpace(label), calendar)
	}) {
		return false, nil //nolint:nilerr // an original another calendar stored does not speak for the host
	}
	rec, err := gcal.RecordOf(raw, calendar)
	if err != nil || !rec.CrossDoorIdentity.Stated() {
		return false, nil //nolint:nilerr // a drop live capture would make is a drop here too
	}
	booking := ids.From[ids.ActivityKind](o.booking)
	occurrence := capture.BookedOccurrence{
		Event: connector.NaturalKey{SourceSystem: sourceGCal, SourceID: o.sourceID},
		Kind:  activities.IdentityKindMeeting,
		Key:   activities.MeetingIdentityKey(rec.CrossDoorIdentity.Series, capture.OccurrenceText(rec.CrossDoorIdentity)),
		Start: rec.CrossDoorIdentity.Occurrence,
	}
	if holds, err := capture.BookingHoldsOccurrenceTx(ctx, tx, booking, occurrence); err != nil || !holds {
		return false, err
	}
	settled, err := capture.SettleStoredBookedRosterTx(ctx, tx, authority, sourceGCal, booking, o.host, rec, occurrence,
		map[string]any{machineAddressTaggedBy: run.String()})
	if err != nil {
		return false, err
	}
	if settled.Added > 0 {
		if err := contacts.FillParticipantNamesTx(ctx, tx, booking); err != nil {
			return false, err
		}
	}
	folded, err := capture.FoldBookedCopiesTx(ctx, tx, foldBookedOccurrenceCopy(meetings), booking, occurrence)
	return settled.Changed() || folded > 0, err
}
