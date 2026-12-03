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

// roomClaims is what the room's contacts claimed, who speaks for the buyer, and
// which buyer-side contact wrote each claim's source conversation.
type roomClaims struct {
	byAttendee map[ids.UUID][]crmcontracts.ConversationClaim
	buyerSide  map[ids.UUID]bool
	statedBy   map[string]string
}

// readRoomClaims reads the room's claims with their authors named. A claim
// whose source no buyer-side contact wrote has no statedBy entry.
func (s *Service) readRoomClaims(ctx context.Context, tx pgx.Tx, room meeting, scope *ids.ProjectID) (roomClaims, error) {
	var out roomClaims
	var err error
	if out.byAttendee, err = s.claimsPerAttendee(ctx, tx, room, scope); err != nil {
		return roomClaims{}, err
	}
	if out.buyerSide, err = s.buyerSide(ctx, tx, room); err != nil {
		return roomClaims{}, err
	}
	seen := map[ids.UUID]bool{}
	var sources []ids.UUID
	for _, claims := range out.byAttendee {
		for _, claim := range claims {
			if source := ids.UUID(claim.SourceActivityId); !seen[source] {
				seen[source] = true
				sources = append(sources, source)
			}
		}
	}
	voices, err := activities.VoicesByIDBatch(ctx, tx, sources, s.now().UTC())
	if err != nil {
		return roomClaims{}, err
	}
	out.statedBy = make(map[string]string, len(voices))
	for id, voice := range voices {
		if name := buyerAuthor(voice, out.buyerSide); name != "" {
			out.statedBy[id.String()] = name
		}
	}
	return out, nil
}

// markStatedBy names who wrote each claim's source conversation.
func markStatedBy(claims []ClaimIn, statedBy map[string]string) {
	for i := range claims {
		claims[i].StatedBy = statedBy[claims[i].SourceID]
	}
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
