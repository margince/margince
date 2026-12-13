// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// StrengthsWithEvidence answers ContactStrength for a set of contacts in one
// transaction and a fixed number of statements. Each answer carries its
// contributing activity ids, newest first, up to the same cap.
//
// A contact the caller may not read, or an archived one, is absent from the
// map. The single read answers it with ErrNotFound, and the caller treats both
// as no strength. The gates are StrengthForContactsAsOf's: the contact grant,
// then the contact row scope.
func (s *Store) StrengthsWithEvidence(
	ctx context.Context, contactIDs []ids.ContactID, now time.Time,
) (map[ids.ContactID]RelationshipStrength, error) {
	out := map[ids.ContactID]RelationshipStrength{}
	if len(contactIDs) == 0 {
		return out, nil
	}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		scored, err := StrengthForContactsAsOf(ctx, tx, contactIDs, now)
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
		return contributingForContacts(ctx, tx, visible, now, out)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// contributingForContacts fills ContributingIDs of each contact in out with the
// newest activities the §4 window counts for it, the set strengthInputs cites
// for one contact.
func contributingForContacts(
	ctx context.Context, tx pgx.Tx, contactIDs []ids.ContactID,
	now time.Time, out map[ids.ContactID]RelationshipStrength,
) error {
	rows, err := tx.Query(ctx, `
		SELECT ranked.contact_id, ranked.id FROM (
			SELECT l.contact_id, a.id,
			       row_number() OVER (PARTITION BY l.contact_id ORDER BY a.occurred_at DESC, a.id DESC) AS n
			FROM activity a
			JOIN activity_link l ON l.activity_id = a.id AND l.contact_id = ANY($1)
			WHERE `+strengthAdmittedSQL("$4::timestamptz")+` AND `+occurredday.FromSQL("a", "$2")+`
		) ranked
		WHERE ranked.n <= $3
		ORDER BY ranked.contact_id, ranked.n`,
		contactIDs, now.AddDate(0, 0, -relStrengthWindowDays), relStrengthEvidenceCap, now)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var contactID ids.ContactID
		var activityID ids.ActivityID
		if err := rows.Scan(&contactID, &activityID); err != nil {
			return err
		}
		rs := out[contactID]
		rs.ContributingIDs = append(rs.ContributingIDs, activityID)
		out[contactID] = rs
	}
	return rows.Err()
}
