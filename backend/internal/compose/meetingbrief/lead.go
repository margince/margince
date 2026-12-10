// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The lead attendee: the one the brief is about, a contact or else a lead
// record. Three readers take it through lead(): the buyer's side, the contact
// page the brief reuses and the account a question names. So they cannot name
// different people.

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/contact360"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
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

// withLead adds what a lead attendee's own record says: their company, and
// the room's own history as recent conversations, since a lead has no page.
func withLead(in *Input, lead attendeeRow) {
	in.Company = lead.Employer
	leadRecent(in)
}

// withContact adds the contact attendee's page, read under the brief's scope.
// A meeting on one engagement must not take the account's other engagement as
// this room's recent history.
func (s *Service) withContact(ctx context.Context, in *Input, lead attendeeRow, scope *ids.ProjectID) (*crmcontracts.ProjectScope, error) {
	view, err := s.view.AssembleScoped(ctx, ids.From[ids.ContactKind](lead.ContactID),
		contact360.AssembleOptions{ProjectID: scope})
	if err != nil {
		return nil, err
	}
	WithCounterpart(in, view)
	return view.Scope, nil
}

// roomScope resolves the project the brief is narrowed by, and reports it
// when no contact leads the room: the contact page reports it otherwise. Both
// are nil when the read is unscoped.
func roomScope(
	ctx context.Context, tx pgx.Tx, room meeting, requested *ids.ProjectID,
) (*ids.ProjectID, *crmcontracts.ProjectScope, error) {
	chosen, err := resolveScope(room, requested)
	if err != nil || chosen.project == nil {
		return nil, nil, err
	}
	if lead, ok := room.lead(); ok && !lead.ContactID.IsZero() {
		return chosen.project, nil, nil
	}
	report, err := scopeWithoutContact(ctx, tx, room, *chosen.project)
	if err != nil {
		return nil, nil, err
	}
	return chosen.project, &report, nil
}

// scopeWithoutContact reports the scope for a room no contact leads, which the
// contact page cannot report. It counts the lead record's conversations, or
// the meeting alone when nobody in the room may be seen.
func scopeWithoutContact(ctx context.Context, tx pgx.Tx, room meeting, scope ids.ProjectID) (crmcontracts.ProjectScope, error) {
	// The contact page gates a filed project the same way before it reports it.
	if err := activities.RequireProjectScope(ctx, tx, scope); err != nil {
		return crmcontracts.ProjectScope{}, err
	}
	anchor := func(arg func(any) int) string { return fmt.Sprintf("a.id = $%d", arg(room.ID)) }
	if lead, ok := room.lead(); ok && !lead.LeadID.IsZero() {
		anchor = func(arg func(any) int) string { return leadLinkedSQL("a", arg([]ids.UUID{lead.LeadID})) }
	}
	report, err := activities.ReadProjectScope(ctx, tx, scope, anchor)
	if err != nil {
		return crmcontracts.ProjectScope{}, err
	}
	return report.Wire(), nil
}
