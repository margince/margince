// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The lead attendee: the person the brief is about, a contact or else a lead
// record. Three readers take it through lead(): the buyer's side, the contact
// page the brief reuses and the account a question names. So they cannot name
// different people.

import (
	"context"
	"slices"

	"github.com/margince/margince/backend/internal/compose/contact360"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// leadFirst moves the lead to the front of the room, ahead of the display cap.
// The lead is the first attendee who works now at the deal's company. With
// none, it is the organiser, when the organiser is a contact and so not one of
// us. Else it is the first attendee by name.
func leadFirst(room []attendeeRow) []attendeeRow {
	lead := slices.IndexFunc(room, func(a attendeeRow) bool { return a.AtDealCompany })
	if lead < 0 {
		lead = slices.IndexFunc(room, func(a attendeeRow) bool { return a.Organizer })
	}
	if lead <= 0 {
		return room
	}
	out := make([]attendeeRow, 0, len(room))
	out = append(out, room[lead])
	out = append(out, room[:lead]...)
	return append(out, room[lead+1:]...)
}

// lead is the room's lead attendee; false when the caller may see nobody in it.
func (room meeting) lead() (attendeeRow, bool) {
	if len(room.Attendees) == 0 {
		return attendeeRow{}, false
	}
	return room.Attendees[0], true
}

// lead is the brief's lead attendee, first in the room as leadFirst left it.
func (in Input) lead() (AttendeeIn, bool) {
	if len(in.Attendees) == 0 {
		return AttendeeIn{}, false
	}
	return in.Attendees[0], true
}

// cite is the record an attendee line points at: their contact, or their lead.
func (a AttendeeIn) cite() Evidence {
	if a.LeadID != "" {
		return Evidence{EntityType: citeLead, EntityID: a.LeadID}
	}
	return Evidence{EntityType: citeContact, EntityID: a.ContactID}
}

// idOrEmpty is an attendee's id as the input carries it, "" for the kind
// they are not.
func idOrEmpty(id ids.UUID) string {
	if id.IsZero() {
		return ""
	}
	return id.String()
}

// withCounterpart adds what the lead attendee's own record says: a contact's
// page, or a lead's company and the room's own history. With nobody in the
// room this caller may see, there is nothing to add; the header still stands.
func (s *Service) withCounterpart(ctx context.Context, in *Input, room meeting, scope *ids.ProjectID) (*crmcontracts.ProjectScope, error) {
	lead, ok := room.lead()
	switch {
	case !ok:
		return nil, nil
	case lead.ContactID.IsZero():
		in.Company = lead.Employer
		leadRecent(in)
		return nil, nil
	}
	// Scoped like the claims. A meeting on one engagement must not take the
	// account's other engagement as this room's recent history.
	view, err := s.view.AssembleScoped(ctx, ids.From[ids.ContactKind](lead.ContactID),
		contact360.AssembleOptions{ProjectID: scope})
	if err != nil {
		return nil, err
	}
	WithCounterpart(in, view)
	return view.Scope, nil
}
