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

func TestMeetInstructionsRejectFreeTextBetweenLinks(t *testing.T) {
	const start = "-::~\nJoin with Google Meet: https://meet.google.com/abc-defg-hij\n"
	const end = "Learn more about Meet at: https://support.google.com/a/users/answer/1234\nPlease do not edit this section.\n-::~"
	if !meetInstructions(start + "Or dial: (US) +1 555-0100 PIN: 123#\n" + end) {
		t.Fatal("lost the dial-in block")
	}
	for _, note := range []string{"Please approve today.\n", "More joining options: https://example.org/\n", "Join using SIP and sign the contract\n",
		"More phone numbers: https://tel.meet/Approve_this_quote\n",
		"Learn more about Meet at: https://support.google.com/a/users/answer/1234?note=approve\n"} {
		if meetInstructions(start + note + end) {
			t.Fatalf("accepted extra instructions %q", note)
		}
	}
}

func TestCalendarReviewRequiresAllTheWords(t *testing.T) {
	const start = "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\n"
	const end = "END:VEVENT\r\nEND:VCALENDAR\r\n"
	plain := []byte(start + "COMMENT:Compen\r\n sation\r\n" + end)
	if got, ok := CalendarReviewText(plain, len(plain)); !ok || !bytes.Contains([]byte(got), []byte("COMMENT:Compensation")) {
		t.Fatalf("lost a folded note %q", got)
	}
	if _, ok := CalendarReviewText(plain, len(plain)-1); ok {
		t.Fatal("approved a partial calendar")
	}
	for _, field := range []string{"ATTACH:plan.pdf", "IMAGE:dAtA:image/png;base64,aA==", "X-ALT-DESC:<img src=data:image/png;base64,aA==>", "X-NOTE;ENCODING=BASE64:abc", "X-NOTE;VALUE=BINARY:abc", "END:VALARM", "BEGIN:VEVENT", "not a field"} {
		if _, ok := CalendarReviewText([]byte(start+field+"\r\n"+end), 1024); ok {
			t.Errorf("read %q as plain text", field)
		}
	}
}
