// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// StrengthsWithEvidence answers ContactStrength for a set of contacts in one
// transaction and a fixed number of statements. Each answer carries its
// contributing activity ids, newest first, up to the same cap.
//
// A contact outside the caller's contact row scope is absent from the map;
// the single read answers it with ErrNotFound. Both reads keep archived
// contacts, whose strength the record still shows.
func (s *Store) StrengthsWithEvidence(
	ctx context.Context, contactIDs []ids.ContactID, now time.Time,
) (map[ids.ContactID]RelationshipStrength, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return nil, err
	}
	out := map[ids.ContactID]RelationshipStrength{}
	if len(contactIDs) == 0 {
		return out, nil
	}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		scored, err := strengthForContactsAt(ctx, tx, contactIDs, now, strengthRead{archived: true})
		if err != nil {
			return err
		}
		visible := make([]ids.ContactID, 0, len(scored))
		for _, one := range scored {
			out[one.ContactID] = one.Strength
			visible = append(visible, one.ContactID)
		}
		if len(visible) == 0 {
			return nil
		}
		cited, err := contributingActivities(ctx, tx, visible, now, nil)
		if err != nil {
			return err
		}
		for contactID, activityIDs := range cited {
			rs := out[contactID]
			rs.ContributingIDs = activityIDs
			out[contactID] = rs
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// contributingActivities cites, for each contact, the newest activities the
// strength window counts, at most relStrengthEvidenceCap each, in the total
// order occurred_at then id, newest first. The single read and the batch read
// both use it, so they choose the same evidence. A project narrows it as the
// fold is narrowed.
func contributingActivities(
	ctx context.Context, tx pgx.Tx, contactIDs []ids.ContactID,
	now time.Time, within *ids.ProjectID,
) (map[ids.ContactID][]ids.ActivityID, error) {
	args := []any{contactIDs, now.AddDate(0, 0, -relStrengthWindowDays), relStrengthEvidenceCap, now}
	narrowed := ""
	if within != nil {
		args = append(args, *within)
		narrowed = " AND " + activityWithinProject("a", len(args))
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT ranked.contact_id, ranked.id FROM (
			SELECT l.contact_id, a.id,
			       row_number() OVER (PARTITION BY l.contact_id ORDER BY a.occurred_at DESC, a.id DESC) AS n
			FROM activity a
			JOIN activity_link l ON l.activity_id = a.id AND l.contact_id = ANY($1)
			WHERE %s AND %s%s
		) ranked
		WHERE ranked.n <= $3
		ORDER BY ranked.contact_id, ranked.n`,
		strengthAdmittedSQL("$4::timestamptz"), occurredday.FromSQL("a", "$2"), narrowed), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[ids.ContactID][]ids.ActivityID{}
	for rows.Next() {
		var contactID ids.ContactID
		var activityID ids.ActivityID
		if err := rows.Scan(&contactID, &activityID); err != nil {
			return nil, err
		}
		out[contactID] = append(out[contactID], activityID)
	}
	return out, rows.Err()
}
