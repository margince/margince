// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package bookingnotice

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func moved(guest connector.CalendarAttendee) activities.GuestBookingChange {
	return activities.GuestBookingChange{
		Meeting: ids.NewV7(), Change: activities.GuestMoved, Version: 4, Subject: "Intro call", Guest: guest,
	}
}

func TestTheNoticeNamesTheGuestTheMeetingAndTheReadersClock(t *testing.T) {
	t.Parallel()
	guest := connector.CalendarAttendee{Address: "ada@example.com", Basis: connector.AttendeeContact, ID: ids.NewV7(), Name: "Ada Lovelace"}
	starts := time.Date(2026, 12, 15, 10, 30, 0, 0, time.FixedZone("reader", 3600))

	line := Line(notices.KindBookingMoved, moved(guest), starts)

	if line.Subject != "Ada Lovelace asked to move “Intro call”" {
		t.Errorf("subject %q, want the guest and the meeting", line.Subject)
	}
	if !strings.Contains(line.Body, "2026-12-15 10:30") {
		t.Errorf("body %q, want the start on the reader's own clock", line.Body)
	}
	if line.Target != (notices.Target{Type: "contact", ID: guest.ID}) {
		t.Errorf("target %+v, want the guest's contact", line.Target)
	}
}

func TestEachVersionOfAMeetingIsItsOwnNotice(t *testing.T) {
	t.Parallel()
	change := moved(connector.CalendarAttendee{Address: "ada@example.com", Basis: connector.AttendeeLead, ID: ids.NewV7()})
	first := Line(notices.KindBookingMoved, change, time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
	change.Version++
	second := Line(notices.KindBookingMoved, change, time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))

	if first.DedupeKey == second.DedupeKey {
		t.Errorf("two moves share the key %q, so the second tells nobody", first.DedupeKey)
	}
	if !strings.HasPrefix(first.Subject, "ada@example.com") {
		t.Errorf("subject %q, want the address where a lead has no name", first.Subject)
	}
}

func TestEveryGuestChangeIsAMailedKind(t *testing.T) {
	t.Parallel()
	for _, change := range []string{activities.GuestBooked, activities.GuestMoved, activities.GuestCanceled} {
		if !Mailed(kindOf[change]) {
			t.Errorf("the %s notice is not sent alone, so its mail would ask for a decision", change)
		}
	}
	if Mailed(notices.KindWebsiteLead) {
		t.Error("a website lead is not a booking notice")
	}
}

func TestAGuestTheReaderMayNotOpenIsNeitherNamedNorLinked(t *testing.T) {
	t.Parallel()

	line := Line(notices.KindBookingMade, moved(connector.CalendarAttendee{}), time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))

	if line.Subject != "A guest booked a meeting with you" {
		t.Errorf("subject %q, want neither the guest nor the meeting named", line.Subject)
	}
	if line.Target != (notices.Target{}) {
		t.Errorf("target %+v, want no record to open", line.Target)
	}
}

func TestAGuestChangeWithNoNoticeIsRefusedBeforeAnyoneIsTold(t *testing.T) {
	t.Parallel()
	change := activities.GuestBookingChange{Meeting: ids.NewV7(), Change: "renamed"}
	if err := (Notice{}).GuestBookingTx(t.Context(), nil, change); err == nil {
		t.Fatal("a change with no notice kind was accepted")
	}
}
