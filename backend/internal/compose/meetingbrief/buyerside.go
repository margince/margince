// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// Who speaks for the buyer: a contact in the meeting, or someone who works now
// at the buyer's company. A contact at another company, someone who has left
// or a sending system does not.

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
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

// buyerAuthor names the buyer-side contact who wrote a conversation, or "" when
// a colleague, a sending system or nobody known wrote it.
func buyerAuthor(voice *crmcontracts.ActivityVoice, speaks map[ids.UUID]bool) string {
	if contact, name, ok := authorContact(voice); ok && speaks[contact] {
		return name
	}
	return ""
}

// claimAuthors names, per claim source conversation, the buyer-side contact who
// wrote it. A claim whose source is missing here was not written by the buyer.
func (s *Service) claimAuthors(
	ctx context.Context, tx pgx.Tx, perAttendee map[ids.UUID][]crmcontracts.ConversationClaim, speaks map[ids.UUID]bool,
) (map[string]string, error) {
	seen := map[ids.UUID]bool{}
	var sources []ids.UUID
	for _, claims := range perAttendee {
		for _, claim := range claims {
			if source := ids.UUID(claim.SourceActivityId); !seen[source] {
				seen[source] = true
				sources = append(sources, source)
			}
		}
	}
	if len(sources) == 0 {
		return nil, nil
	}
	voices, err := activities.VoicesByIDBatch(ctx, tx, sources, s.now().UTC())
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(voices))
	for id, voice := range voices {
		if name := buyerAuthor(voice, speaks); name != "" {
			out[id.String()] = name
		}
	}
	return out, nil
}

// buyerSide is who speaks for the buyer: the room, and the contacts who work
// now at the buyer's company. That company is the deal's, else the lead
// attendee's (lead), so a referrer's coworker in a shared room is not the
// buyer's side. The colleagues come from readColleagues, under the reader's row
// scope and with no cap, since a colleague left out would lose their messages'
// authorship.
func (s *Service) buyerSide(ctx context.Context, tx pgx.Tx, room meeting) (map[ids.UUID]bool, error) {
	out := map[ids.UUID]bool{}
	for _, contact := range room.Room {
		out[contact] = true
	}
	var of []ids.UUID
	var company *ids.UUID
	if room.Deal != nil && room.Deal.CompanyID != nil {
		company = room.Deal.CompanyID
	} else if lead, ok := room.lead(); ok {
		of = []ids.UUID{lead.ContactID}
	}
	colleagues, err := s.readColleagues(ctx, tx, of, company, room, 0)
	if err != nil {
		return nil, err
	}
	for _, c := range colleagues {
		out[c.ID] = true
	}
	return out, nil
}
