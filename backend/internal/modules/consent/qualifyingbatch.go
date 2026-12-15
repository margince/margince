// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// qualifyingBatch says which contacts have a qualifying event inside their own
// reply window.
type qualifyingBatch struct {
	found map[ids.UUID]bool
	// known holds the contacts the sending member marked as known personally.
	known map[ids.UUID]bool
}

// queueQualifyingEvents queues the three arms of latestQualifyingEvent and the
// sending member's known-personally mark for a list of contacts onto batch.
// The three arms are a recorded statement or inquiry, a
// message the contact wrote and a meeting they were in. The arms run the SQL
// fragments of the single read, asked about the contact with no address, as
// the contact page does. Each contact's window is its own country's reply
// window (packRulesFor). The answers are in found once the batch has run.
func queueQualifyingEvents(
	ctx context.Context, tx pgx.Tx, batch *pgx.Batch, contactIDs []ids.UUID,
	countries map[ids.UUID]RecipientCountry, asOf time.Time,
) (qualifyingBatch, error) {
	entity, err := evidenceEntity(ctx, tx, ids.UUID{})
	if err != nil {
		return qualifyingBatch{}, err
	}
	since := make([]time.Time, len(contactIDs))
	for i, id := range contactIDs {
		since[i] = asOf.Add(-packRulesFor(countries[id]).reply)
	}
	out := qualifyingBatch{found: map[ids.UUID]bool{}, known: map[ids.UUID]bool{}}
	collect := func(rows pgx.Rows) error {
		for rows.Next() {
			var contact ids.UUID
			if err := rows.Scan(&contact); err != nil {
				return err
			}
			out.found[contact] = true
		}
		return nil
	}
	if member := storekit.SenderOf(ctx); !member.IsZero() {
		batch.Queue(`
			SELECT DISTINCT q.contact_id FROM consent_qualifying_event q
			WHERE q.contact_id = ANY($1) AND `+knownPersonallySQL("q", "$2", "$3"),
			contactIDs, markerOf(member), entity).Query(func(rows pgx.Rows) error {
			for rows.Next() {
				var contact ids.UUID
				if err := rows.Scan(&contact); err != nil {
					return err
				}
				out.known[contact] = true
			}
			return nil
		})
	}
	windows := `JOIN unnest($1::uuid[], $2::timestamptz[]) w(contact_id, since)`

	// A recorded statement or inquiry.
	args := []any{contactIDs, since, asOf, entity}
	qualification, err := recordedQualificationSQL(ctx, "q", &args)
	if err != nil {
		return qualifyingBatch{}, err
	}
	batch.Queue(`
		SELECT DISTINCT q.contact_id
		FROM consent_qualifying_event q `+windows+` ON w.contact_id = q.contact_id
		WHERE q.occurred_at >= w.since AND q.occurred_at <= $3 AND q.retracted_at IS NULL
		  AND `+recordedEntitiesSQL("q.recorded_for_entities", "$4")+`
		  AND `+qualification, args...).Query(collect)

	// A message the contact wrote.
	args = []any{contactIDs, since, asOf, entity}
	visible, err := activityEvidenceSQL(ctx, "$4", &args)
	if err != nil {
		return qualifyingBatch{}, err
	}
	batch.Queue(`
		SELECT DISTINCT l.contact_id
		FROM activity a
		JOIN activity_link l ON l.activity_id = a.id
		JOIN activity_participant p ON p.activity_id = a.id AND p.role = 'from' AND p.contact_id = l.contact_id
		`+windows+` ON w.contact_id = l.contact_id
		WHERE `+liveInboundSQL+` AND $3::timestamptz IS NOT NULL
		  AND `+occurredday.FromSQL("a", "w.since")+`
		  AND `+visible, args...).Query(collect)

	// A meeting they were in.
	args = []any{contactIDs, since, asOf, entity}
	visible, err = activityEvidenceSQL(ctx, "$4", &args)
	if err != nil {
		return qualifyingBatch{}, err
	}
	batch.Queue(`
		SELECT DISTINCT p.contact_id
		FROM activity a
		JOIN activity_participant p ON p.activity_id = a.id AND p.relinked_at IS NULL
		`+windows+` ON w.contact_id = p.contact_id
		WHERE `+capturedMeetingSQL("$3::timestamptz")+`
		  AND `+occurredday.FromSQL("a", "w.since")+`
		  AND `+visible, args...).Query(collect)
	return out, nil
}
