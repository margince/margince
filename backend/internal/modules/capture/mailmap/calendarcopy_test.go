// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailmap

import (
	"bytes"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
)

func TestCalendarCopyNeedsProviderAndUnannotatedEvent(t *testing.T) {
	const guest = "guest@partner.example"
	raw := googleGuestCopy("review", guest, "REQUEST", "1")
	raw = bytes.Replace(raw, []byte("Reply for "+guest), []byte("This event has been updated\r\n\r\nWeekly sync\r\nWhen\r\nFriday\r\nGuests\r\nana@partner.example\r\n~~//~~\r\nInvitation from Google Calendar: https://calendar.google.com/\r\nYou are receiving this email because you are an attendee."), 1)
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
	guestNote := bytes.Replace(raw, []byte("~~//~~"), []byte("Call me today\r\n~~//~~"), 1)
	if verified(parse(guestNote).AttestSentByOwner(true)) {
		t.Fatal("note after guest list")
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
	for _, note := range []string{
		"Please approve today.\n", "More joining options: https://example.org/\n", "Join using SIP and sign the contract\n",
		"More phone numbers: https://tel.meet/Approve_this_quote\n",
		"Learn more about Meet at: https://support.google.com/a/users/answer/1234?note=approve\n",
	} {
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

func TestBookingCalendarCopyRequiresMatchingLinkAndNoNotes(t *testing.T) {
	const guest = "ana@partner.example"
	link := "https://app.example/#/book/manage-" + strings.Repeat("a", 43)
	for _, language := range []string{"en", "de"} {
		t.Run(language, func(t *testing.T) {
			meet, stop := "Join with Google Meet", "Please do not edit this section."
			guests, footer := "Guests", "Sent by Google Calendar: https://calendar.google.com/calendar/\r\nYou are receiving this email because you are an attendee."
			day := "Friday Nov 6, 2026 ⋅ 1pm – 2:30pm"
			intro := "This event has been updated\r\nChanged: title\r\n\r\n"
			if language == "de" {
				meet, stop = "Über Google Meet teilnehmen", "Bitte bearbeite diesen Abschnitt nicht."
				guests, footer = "Gäste", "Einladung von Google Kalender: https://calendar.google.com/calendar/\r\nSie erhalten diese E-Mail, weil Sie teilnehmen."
				intro = ""
				day = "Freitag 6. Nov. 2026 ⋅ 13:00 – 14:30"
			}
			raw := googleGuestCopy("booking", guest, "REQUEST", "1")
			text := intro + "Weekly sync\r\n" + day + "\r\nReschedule or cancel:  \r\n" + link + "\r\n\r\n" + guests + "\r\n" + guest + "\r\n~~//~~\r\n" + footer
			raw = bytes.Replace(raw, []byte("Reply for "+guest), []byte(text), 1)
			desc := "DESCRIPTION:Reschedule or cancel: " + link + `\n\n-::~\n` + meet + `: https://meet.google.com/abc-defg-hij\n` + stop + `\n-::~`
			raw = bytes.Replace(raw, []byte("END:VEVENT"), []byte(desc+"\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT10M\r\nDESCRIPTION:This is an event reminder\r\nEND:VALARM\r\nEND:VEVENT"), 1)
			recognized := func(b []byte) bool {
				t.Helper()
				m, err := Parse(b, "owner@myco.com")
				if err != nil {
					t.Fatal(err)
				}
				f, ok := m.AttestSentByOwner(true).ToRecord("gmail", b).Fields.(capture.ActivityFields)
				if !ok || f.CalendarEvent == nil {
					t.Fatal("no event")
				}
				return f.CalendarEvent.NoticeDigest != ""
			}
			if !recognized(raw) {
				t.Fatal("missed matching booking")
			}
			for old, next := range map[string]string{link: link + "x", "This is an event reminder": "Approve the quote", "~~//~~": "Call me today\r\n~~//~~", day: day + "\r\nFriday please approve the quote by 5pm", "ACTION:DISPLAY": "ACTION:EMAIL\r\nSUMMARY:Approve this", "DESCRIPTION:Reschedule": "DESCRIPTION:Call me. Reschedule"} {
				changed := bytes.Replace(raw, []byte(old), []byte(next), 1)
				if bytes.Equal(raw, changed) || recognized(changed) {
					t.Errorf("accepted altered %q", old)
				}
			}
		})
	}
}

func TestCalendarReviewMasksBookingControlAfterUnfolding(t *testing.T) {
	raw := []byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDESCRIPTION:https://app.example/#/book/manage-example\r\n _second_half\r\nEND:VEVENT\r\nEND:VCALENDAR")
	text, ok := CalendarReviewText(raw, 500)
	if !ok || !strings.Contains(text, "manage-[masked]") || strings.Contains(text, "second_half") {
		t.Fatal("booking control survived review")
	}
}
