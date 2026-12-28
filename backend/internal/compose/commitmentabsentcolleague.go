// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/promisenames"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// senderOwesAnAbsentColleaguesWork says whether a reply naming the sender as
// promiser gives them a colleague's work. That holds when the promised
// sentence names a colleague who is not on the message and the writer does
// not speak of themselves in it. "Demo on the 5th with Robin" is then Robin's
// work, and the sender gets no task for it. "I'll run the demo with Robin"
// stays the sender's promise. The names come from the seat roster, never from
// a list in the code.
func senderOwesAnAbsentColleaguesWork(
	ctx context.Context, tx pgx.Tx, ref, sentence string, parties []commitmentParty,
) (bool, error) {
	if !commitmentPartyHasRole(parties, ref, commitmentSenderRole) || promisenames.WriterIsTheSubject(sentence) {
		return false, nil
	}
	present := map[ids.UUID]bool{}
	for _, party := range parties {
		if party.Seat != nil {
			present[*party.Seat] = true
		}
	}
	rows, err := tx.Query(ctx, `SELECT id, display_name, coalesce(greeting_name, '') FROM app_user WHERE NOT is_agent AND `+identity.LiveMemberSQL(""))
	if err != nil {
		return false, fmt.Errorf("reading the colleagues a promise may name: %w", err)
	}
	defer rows.Close()
	words := promisenames.SentenceWords(sentence)
	for rows.Next() {
		var seat ids.UUID
		var display, greeting string
		if err := rows.Scan(&seat, &display, &greeting); err != nil {
			return false, fmt.Errorf("reading the colleagues a promise may name: %w", err)
		}
		if !present[seat] && promisenames.NamesColleague(words, display, greeting) {
			return true, nil
		}
	}
	return false, rows.Err()
}
