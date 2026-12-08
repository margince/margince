// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

// ClassMeetingBooking holds what a guest did on a booking page: booked, moved
// or canceled a meeting with the reader.
const ClassMeetingBooking = "meeting_booking"

// The three changes a guest makes on a booking page. Each is told to the host
// and to every colleague the meeting holds time for.
const (
	KindBookingMade     = "booking_made"
	KindBookingMoved    = "booking_moved"
	KindBookingCanceled = "booking_canceled"
)

// mailedAsTheyLand is the classes a seat may have mailed one notice at a time.
var mailedAsTheyLand = []string{ClassApprovalPending, ClassWebsiteLead, ClassMeetingBooking}
