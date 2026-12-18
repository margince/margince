// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailmap

import (
	"bytes"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
)

func TestCalendarCopyNeedsProviderAndUnannotatedEvent(t *testing.T) {
	const guest = "guest@partner.example"
	raw := googleGuestCopy("review", guest, "REQUEST", "1")
	raw = bytes.Replace(raw, []byte("Reply for "+guest), []byte("This event has been updated\r\n\r\nWeekly sync\r\nWhen\r\nFriday\r\nGuests\r\nGuest\r\n~~//~~\r\nInvitation from Google Calendar: https://calendar.google.com/\r\nYou are receiving this email because you are an attendee."), 1)
	parse := func(b []byte) Message {
		t.Helper()
		m, err := Parse(b, "owner@myco.com")
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	verified := func(m Message) bool {
		t.Helper()
		f, ok := m.ToRecord("gmail", raw).Fields.(capture.ActivityFields)
		if !ok || f.CalendarEvent == nil {
			t.Fatal("event missing")
		}
		return f.CalendarEvent.NoticeDigest != ""
	}
	original := parse(raw)
	sent := original.AttestSentByOwner(true)
	if !verified(sent) || verified(original) || verified(sent.AttestSentByOwner(false)) || sent.sentByOwner {
		t.Fatal("calendar proof changed correspondence or leaked between copies")
	}
	for _, field := range []string{"DESCRIPTION:Approve the budget", "COMMENT:Send the slides", "X-ALT-DESC:Please approve", "ATTACH:https://example.test/file"} {
		b := bytes.Replace(raw, []byte("END:VEVENT"), []byte(field+"\r\nEND:VEVENT"), 1)
		if verified(parse(b).AttestSentByOwner(true)) {
			t.Errorf("ignored %s", field)
		}
	}
	inserted := bytes.Replace(raw, []byte("Weekly sync\r\nWhen"), []byte("Weekly sync\r\nSend me the contract by Friday\r\nWhen"), 1)
	if verified(parse(inserted).AttestSentByOwner(true)) {
		t.Fatal("instruction inside the calendar wrapper")
	}
	extra := sent
	extra.parts = append(extra.parts, Part{Body: []byte("contract")})
	if verified(extra) {
		t.Fatal("ignored another attachment")
	}
	changed := sent
	changed.body = "Send the slides.\n" + changed.body
	if verified(changed) {
		t.Fatal("ignored guest instructions")
	}
}
