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
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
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

	if line.Subject != "Ada Lovelace rescheduled “Intro call”" {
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
		if !notices.IsBooking(kindOf[change]) {
			t.Errorf("the %s notice is not sent alone, so its mail would ask for a decision", change)
		}
	}
	if notices.IsBooking(notices.KindWebsiteLead) {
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

func TestBookingTimesAndApprovalAreClearInEveryLanguage(t *testing.T) {
	t.Parallel()
	zone := time.FixedZone("reader", 7*3600)
	start := time.Date(2027, 1, 15, 16, 0, 0, 0, zone)
	change := moved(connector.CalendarAttendee{Name: "Ada", Basis: connector.AttendeeContact, ID: ids.NewV7()})
	change.PreviousStart = start.Add(-17 * time.Hour).UTC()
	change.PreviousEnd = change.PreviousStart.Add(90 * time.Minute)
	change.End = start.Add(30 * time.Minute).UTC()
	for _, kind := range []string{notices.KindBookingMade, notices.KindBookingMoved, notices.KindBookingCanceled} {
		line := Line(kind, change, start)
		for lang, words := range map[textlang.Lang][]string{
			textlang.English:    {"rescheduled", "No approval needed", "No action needed", "your time"},
			textlang.German:     {"verschoben", "nichts bestätigen", "nichts tun", "deine Zeitzone"},
			textlang.Vietnamese: {"đổi lịch", "không cần xác nhận", "không cần làm gì", "theo giờ của bạn"},
		} {
			notice := notices.Notice{Subject: line.Subject, Body: line.Body, SystemText: systemtext.ForWrite(t.Context(), line.SystemText, line.Subject, line.Body)}.InLanguage(lang)
			action := words[1]
			if kind == notices.KindBookingCanceled {
				action = words[2]
			}
			if !strings.Contains(notice.Body, words[3]) || !strings.Contains(notice.Body, action) || !strings.Contains(notice.Body, "2027-01-15 16:00–16:30 +07:00") {
				t.Errorf("%s %s: %q", lang, kind, notice.Body)
			}
			previous := "2027-01-14 23:00 +07:00 – 2027-01-15 00:30 +07:00"
			if strings.Contains(notice.Body, previous) != (kind == notices.KindBookingMoved) || kind == notices.KindBookingMoved && !strings.Contains(notice.Subject, words[0]) {
				t.Errorf("%s %s: %q %q", lang, kind, notice.Subject, notice.Body)
			}
		}
	}
}

func TestBookingTimesKeepTheirZone(t *testing.T) {
	start := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	if got := bookingTime(start, start.Add(time.Hour)); got != "2027-01-01 10:00–11:00 +00:00" {
		t.Fatal(got)
	}
	for _, code := range []string{"booking.made.body", "booking.moved.body", "booking.canceled.body"} {
		legacy := systemtext.Sentence(code, systemtext.Text("2027-01-01 10:00"))
		for lang, cue := range map[textlang.Lang]string{textlang.English: "your time", textlang.German: "deine Zeitzone", textlang.Vietnamese: "theo giờ của bạn"} {
			if got := systemtext.Canonical(legacy, lang); !strings.Contains(got, cue) {
				t.Errorf("%s %s: %q", code, lang, got)
			}
		}
	}
}
