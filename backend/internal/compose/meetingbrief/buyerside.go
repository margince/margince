// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// Who speaks for the buyer: a contact in the meeting, or a colleague who works
// now at a company where someone in the meeting works. A referrer from another
// company, a former employee or a sending system does not.

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/employment"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// authorContact is the contact record a voice names as a message's author.
func authorContact(voice *crmcontracts.ActivityVoice) (ids.UUID, string, bool) {
	if voice == nil || voice.Author == nil || voice.Author.ContactId == nil ||
		voice.Author.Kind != crmcontracts.ActivityAuthorKindContactRecord || voice.Author.DisplayName == nil {
		return ids.Nil, "", false
	}
	name := strings.TrimSpace(*voice.Author.DisplayName)
	return ids.UUID(*voice.Author.ContactId), name, name != ""
}

// buyerSide reports which of these authors speak for the buyer of a meeting
// whose room holds these contacts.
func buyerSide(ctx context.Context, tx pgx.Tx, authors, room []ids.UUID) (map[ids.UUID]bool, error) {
	out := map[ids.UUID]bool{}
	if len(authors) == 0 || len(room) == 0 {
		return out, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	wanted, inRoom := arg(authors), arg(room)
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT a.id FROM unnest($%[1]d::uuid[]) AS a(id)
		 WHERE a.id = ANY($%[2]d::uuid[])
		    OR EXISTS (SELECT 1 FROM relationship theirs
		                 JOIN relationship ours ON ours.company_id = theirs.company_id
		                WHERE theirs.contact_id = a.id AND ours.contact_id = ANY($%[2]d::uuid[])
		                  AND %[3]s AND %[4]s)`,
		wanted, inRoom, employment.CurrentMembershipSQL("theirs"), employment.CurrentMembershipSQL("ours")), args...)
	if err != nil {
		return nil, fmt.Errorf("meeting brief: reading who speaks for the buyer: %w", err)
	}
	speakers, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("meeting brief: reading who speaks for the buyer: %w", err)
	}
	for _, speaker := range speakers {
		out[speaker] = true
	}
	return out, nil
}
