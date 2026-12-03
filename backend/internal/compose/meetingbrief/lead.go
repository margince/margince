// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The lead attendee: the contact the brief is about. Three readers take it
// through lead(): the buyer's side, the contact page the brief reuses and the
// account a question names. So they cannot name different people.

import "slices"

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
