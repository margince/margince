// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// Who speaks for the buyer: a contact in the meeting, or a colleague of the
// lead attendee who works now at their company. A contact at another company,
// someone who has left or a sending system does not.

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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

// buyerSide is who speaks for the buyer: the room, and the colleagues of the
// lead attendee at the company the brief is about. Only the lead's company
// counts, so a referrer's coworker in a shared room is not the buyer's side.
// The colleagues come from readColleagues, under the reader's row scope and
// with no cap, since a colleague left out would lose their messages' authorship.
func (s *Service) buyerSide(ctx context.Context, tx pgx.Tx, room meeting) (map[ids.UUID]bool, error) {
	out := map[ids.UUID]bool{}
	for _, contact := range room.Room {
		out[contact] = true
	}
	if len(room.Attendees) == 0 {
		return out, nil
	}
	colleagues, err := s.readColleagues(ctx, tx, []ids.UUID{room.Attendees[0].ContactID}, room, 0)
	if err != nil {
		return nil, err
	}
	for _, c := range colleagues {
		out[c.ID] = true
	}
	return out, nil
}
