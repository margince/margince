// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func voiceTestParty(address string, contact, seat *ids.UUID, name string) commonapi.EmailParty {
	p := commonapi.EmailParty{Address: address}
	if name != "" {
		p.DisplayName = &name
	}
	if contact != nil {
		id := openapi_types.UUID(*contact)
		p.ContactId = &id
	}
	if seat != nil {
		id := openapi_types.UUID(*seat)
		p.UserId = &id
	}
	return p
}

func TestTheAuthorIsTheRecordedFromPartyNeverTheDirection(t *testing.T) {
	t.Parallel()
	contact, seat := ids.NewV7(), ids.NewV7()
	mail := commonapi.Activity{Kind: commonapi.ActivityKindEmail}
	sendingSystem := commonapi.ActivityAutomaticKindSendingSystem
	notice := commonapi.Activity{Kind: commonapi.ActivityKindEmail, AutomaticKind: &sendingSystem}
	cases := []struct {
		name string
		mail commonapi.Activity
		from commonapi.EmailParty
		want commonapi.ActivityAuthorKind
	}{
		{"a contact", mail, voiceTestParty("p@client.example", &contact, nil, "Pia"), commonapi.ActivityAuthorKindContactRecord},
		{"a seat capture stamped", mail, voiceTestParty("sam@acme.example", nil, &seat, "Sam"), commonapi.ActivityAuthorKindColleague},
		{"a sending system with a contact minted for it", notice, voiceTestParty("noreply@tool.example", &contact, nil, ""), commonapi.ActivityAuthorKindMachine},
		{"an address nobody resolved", mail, voiceTestParty("x@else.example", nil, nil, ""), commonapi.ActivityAuthorKindUnresolved},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := authorOf(c.mail, emailParties{from: []commonapi.EmailParty{c.from}})
			if got == nil || got.Kind != c.want {
				t.Fatalf("author = %+v, want kind %q", got, c.want)
			}
		})
	}
}

// A colleague is never read off an address that matches a seat's login. A
// sender types From, and only capture holds the checks that prove it.
func TestASeatsAddressWithoutTheStampIsNotAColleague(t *testing.T) {
	t.Parallel()
	mail := commonapi.Activity{Kind: commonapi.ActivityKindEmail}
	got := authorOf(mail, emailParties{from: []commonapi.EmailParty{voiceTestParty("sam@acme.example", nil, nil, "")}})
	if got == nil || got.Kind == commonapi.ActivityAuthorKindColleague {
		t.Fatalf("author = %+v; an unstamped address was credited to a colleague", got)
	}
}

func TestAMessageWithNoFromPartyHasNoAuthor(t *testing.T) {
	t.Parallel()
	inbound := commonapi.ActivityDirectionInbound
	mail := commonapi.Activity{Kind: commonapi.ActivityKindEmail, Direction: &inbound}
	if got := authorOf(mail, emailParties{}); got != nil {
		t.Fatalf("author = %+v, want none: a direction names nobody", got)
	}
}

func TestANoteIsWrittenByTheSeatThatLoggedItOrTheImportedAuthor(t *testing.T) {
	t.Parallel()
	seat, name := ids.NewV7(), "Carla"
	note := commonapi.Activity{Kind: commonapi.ActivityKindNote, Voice: writerSeatVoice(&seat, &name, nil)}
	got := authorOf(note, emailParties{})
	if got == nil || got.Kind != commonapi.ActivityAuthorKindColleague || got.DisplayName == nil || *got.DisplayName != "Carla" {
		t.Fatalf("author = %+v, want the colleague Carla", got)
	}
	note.Author = &commonapi.SourceAuthor{DisplayName: "Old CRM user"}
	got = authorOf(note, emailParties{})
	if got == nil || got.Kind != commonapi.ActivityAuthorKindUnresolved || *got.DisplayName != "Old CRM user" {
		t.Fatalf("author = %+v, want the imported author", got)
	}
	if got := authorOf(commonapi.Activity{Kind: commonapi.ActivityKindNote}, emailParties{}); got != nil {
		t.Fatalf("author = %+v, want none: a row that records no writer names nobody", got)
	}
}

func TestAMeetingIsWrittenByItsOrganizer(t *testing.T) {
	t.Parallel()
	host, organizer := ids.NewV7(), ids.NewV7()
	meeting := commonapi.Activity{Kind: commonapi.ActivityKindMeeting, Voice: writerSeatVoice(&host, nil, nil)}
	got := authorOf(meeting, emailParties{organizers: []commonapi.EmailParty{voiceTestParty("o@acme.example", nil, &organizer, "")}})
	if got == nil || got.UserId == nil || ids.UUID(*got.UserId) != organizer {
		t.Fatalf("author = %+v, want the organizer", got)
	}
	got = authorOf(meeting, emailParties{})
	if got == nil || got.UserId == nil || ids.UUID(*got.UserId) != host {
		t.Fatalf("author = %+v, want the host when no organizer is recorded", got)
	}
}

// The seat capture recorded as an invitation's sender wins over the From
// party the header states.
func TestAnInvitationIsWrittenByTheSeatCaptureRecorded(t *testing.T) {
	t.Parallel()
	seat := ids.NewV7()
	invite := commonapi.Activity{Kind: commonapi.ActivityKindEmail, Voice: writerSeatVoice(&seat, nil, nil)}
	got := authorOf(invite, emailParties{from: []commonapi.EmailParty{voiceTestParty("sam@acme.example", nil, nil, "")}})
	if got == nil || got.Kind != commonapi.ActivityAuthorKindColleague || ids.UUID(*got.UserId) != seat {
		t.Fatalf("author = %+v, want the recorded seat", got)
	}
}

func TestAWithheldRowIsNotReadForAnAuthor(t *testing.T) {
	t.Parallel()
	withheld := commonapi.ActivityContentStateWithheld
	if contentReadable(commonapi.Activity{ContentState: &withheld}) || !contentReadable(commonapi.Activity{}) {
		t.Fatal("a withheld row must not be read for an author, and an available one must")
	}
}

func TestTheContactsPartIsItsStrongestVisibleRole(t *testing.T) {
	t.Parallel()
	cases := []struct {
		stored []string
		want   commonapi.ActivityVoiceContactRole
	}{
		{[]string{"cc", "from"}, commonapi.ActivityVoiceContactRoleAuthor},
		{[]string{"cc", "to"}, commonapi.ActivityVoiceContactRoleAddressee},
		{[]string{"cc"}, commonapi.ActivityVoiceContactRoleCc},
		{[]string{"attendee", "organizer"}, commonapi.ActivityVoiceContactRoleOrganizer},
		{[]string{"attendee"}, commonapi.ActivityVoiceContactRoleAttendee},
		{nil, commonapi.ActivityVoiceContactRoleOther},
	}
	for _, c := range cases {
		if got := contactRoleOf(c.stored); got != c.want {
			t.Errorf("contactRoleOf(%v) = %q, want %q", c.stored, got, c.want)
		}
	}
}

func TestOnlyTheAuthorOrAnAddresseeKeepsTheMove(t *testing.T) {
	t.Parallel()
	needs := commonapi.EmailSummaryMoveNeedsReply
	for role, want := range map[commonapi.ActivityVoiceContactRole]commonapi.EmailSummaryMove{
		commonapi.ActivityVoiceContactRoleAuthor:    needs,
		commonapi.ActivityVoiceContactRoleAddressee: needs,
		commonapi.ActivityVoiceContactRoleCc:        commonapi.EmailSummaryMoveNone,
		commonapi.ActivityVoiceContactRoleAttendee:  commonapi.EmailSummaryMoveNone,
		commonapi.ActivityVoiceContactRoleOther:     commonapi.EmailSummaryMoveNone,
	} {
		if got := moveForContact(role, needs); got != want {
			t.Errorf("moveForContact(%q) = %q, want %q", role, got, want)
		}
	}
}

// The logged path keeps a bare header address beside the contact it resolved
// to; the author is the identified one.
func TestAnIdentifiedFromPartyWinsOverItsBareHeaderAddress(t *testing.T) {
	t.Parallel()
	contact := ids.NewV7()
	mail := commonapi.Activity{Kind: commonapi.ActivityKindEmail}
	from := []commonapi.EmailParty{
		voiceTestParty("p@client.example", nil, nil, ""),
		voiceTestParty("p@client.example", &contact, nil, "Pia"),
	}
	got := authorOf(mail, emailParties{from: from})
	if got == nil || got.ContactId == nil || ids.UUID(*got.ContactId) != contact {
		t.Fatalf("author = %+v, want the contact the header resolved to", got)
	}
}
