// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import "github.com/margince/margince/backend/internal/shared/kernel/noticekeys"

// ClassMeetingBooking holds what a guest did on a booking page: booked, moved
// or canceled a meeting with the reader.
const ClassMeetingBooking = "meeting_booking"

// The three changes a guest makes on a booking page. Each is told to the host
// and to every colleague the meeting holds time for.
const (
	KindBookingMade     = noticekeys.BookingMadeKind
	KindBookingMoved    = noticekeys.BookingMovedKind
	KindBookingCanceled = noticekeys.BookingCanceledKind
)

// mailedAsTheyLand is the classes a seat may have mailed one notice at a time.
var mailedAsTheyLand = []string{ClassApprovalPending, ClassWebsiteLead, ClassMeetingBooking}
