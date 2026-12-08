// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package noticekeys

// The notice kinds whose words name the contact or lead they open. Shared so
// erasing that record can take the words back.
const (
	WebsiteLeadKind     = "website_lead"
	BookingMadeKind     = "booking_made"
	BookingMovedKind    = "booking_moved"
	BookingCanceledKind = "booking_canceled"
)

// NamesItsTarget lists every kind above.
func NamesItsTarget() []string {
	return []string{WebsiteLeadKind, BookingMadeKind, BookingMovedKind, BookingCanceledKind}
}
