// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailmap

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/calendarevent"
	"github.com/margince/margince/backend/internal/shared/kernel/credentialmask"
)

// Filing an invitation in Sent proves a calendar copy, never a human relationship.
func (m Message) eventForRecord(body string, stored capture.BodyCompleteness) *calendarevent.Event {
	if !m.providerFiledCalendar || m.calendarEvent == nil || stored != capture.BodyComplete || len(m.partDrops) > 0 || len(m.parts) == 0 || len(m.parts) > 2 {
		return m.calendarEvent
	}
	payload := m.parts[0].Body
	if len(m.parts) == 2 && !bytes.Equal(payload, m.parts[1].Body) {
		return m.calendarEvent
	}
	if len([]rune(body)) > 20000 || !calendarTemplate(payload, m.calendarMethod) || !m.stockEventText() {
		return m.calendarEvent
	}
	event := *m.calendarEvent
	event.NoticeDigest = calendarevent.CopyDigest(credentialmask.MaskText(m.subject), body)
	return &event
}

func (m Message) stockEventText() bool {
	text := strings.ReplaceAll(m.body, "\r\n", "\n")
	intro, footer, ok := strings.Cut(text, "~~//~~\nInvitation from Google Calendar:")
	if !ok || !strings.Contains(footer, "You are receiving this email because") || !strings.Contains(intro, "\nGuests\n") {
		return false
	}
	first, rest, ok := strings.Cut(strings.TrimSpace(intro), "\n\n")
	if !ok || strings.ContainsAny(first, "\n?!") || !strings.HasPrefix(strings.TrimSpace(rest), m.calendarEvent.Title+"\n") || m.calendarEvent.Title == "" {
		return false
	}
	if !m.scheduleOnly(rest) {
		return false
	}
	switch m.calendarMethod {
	case "REPLY":
		return strings.HasSuffix(first, " has accepted this invitation.") || strings.HasSuffix(first, " has declined this invitation.")
	case "CANCEL":
		return first == "This event has been canceled"
	case "REQUEST":
		return first == "This event has been updated"
	}
	return false
}

func calendarTemplate(payload []byte, method string) bool {
	if !bytes.HasPrefix(payload, []byte("BEGIN:VCALENDAR")) || !bytes.HasSuffix(bytes.TrimSpace(payload), []byte("END:VCALENDAR")) {
		return false
	}
	var events, ends, methods, descriptions int
	for _, line := range icalLines(payload) {
		switch {
		case line.is("BEGIN") && strings.EqualFold(line.value, "VEVENT"):
			events++
		case line.is("END") && strings.EqualFold(line.value, "VEVENT"):
			ends++
		case line.is("METHOD"):
			methods++
			if line.value != method {
				return false
			}
		case line.is("COMMENT"), line.is("X-ALT-DESC"), line.is("ATTACH"):
			return false
		case line.is("DESCRIPTION"):
			descriptions++
			if desc := icalText(line.value); desc != "" && !meetInstructions(desc) {
				return false
			}
		}
	}
	return methods == 1 && events == 1 && ends == 1 && descriptions <= 1
}

// Only known lines can rule out a note between meeting links.
var meetLine = regexp.MustCompile(`^(Join with Google Meet: https://meet\.google\.com/[a-z]{3}-[a-z]{4}-[a-z]{3}|` +
	`Or dial: \([A-Z]{2}\) [+()0-9 .-]+ PIN: [0-9 ]+#|Join using SIP|[0-9]+@[a-zA-Z0-9.-]+ \(ID: [0-9]+\)|` +
	`More (joining options|phone numbers): https://tel\.meet/[a-z]{3}-[a-z]{4}-[a-z]{3}(\?pin=[0-9]+(&hs=[0-9]+)?)?|Learn more about Meet at: https://support\.google\.com/a/users/answer/[0-9]+)$`)

func meetInstructions(desc string) bool {
	first, rest, ok := strings.Cut(desc, "\n")
	if !ok || !strings.HasPrefix(first, "-::~") || strings.Trim(first, "-:~") != "" {
		return false
	}
	body, ok := strings.CutSuffix(rest, "Please do not edit this section.\n"+first)
	if !ok || !strings.HasPrefix(body, "Join with Google Meet: ") || !strings.HasSuffix(body, "\n") {
		return false
	}
	for line := range strings.SplitSeq(body, "\n") {
		if line != "" && !meetLine.MatchString(line) {
			return false
		}
	}
	return true
}

// Refuse unrecognized lines between the meeting title and the guest list. A
// provider wrapper can otherwise conceal instructions in the meeting description.
var scheduleLine = regexp.MustCompile(`^(When|Location|Organizer|Join with Google Meet|Join by phone|More joining options|Join by SIP|Join using SIP|` +
	`(ID|PIN):?[ #0-9]*|(\([A-Z]{2}\) )?[()+0-9 #.-]+|(Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday)( [[:alpha:] ]*[0-9][[:alpha:] 0-9,:.()–⋅+-]+)?|` +
	`[[:alpha:] ]+ Time - [[:alpha:] /]+|https://(tel\.meet|(meet|calendar|support)\.google\.com)/[^[:space:]]+|[^[:space:]@]+@[^[:space:]@]+)$`)

func (m Message) scheduleOnly(rest string) bool {
	_, schedule, ok := strings.Cut(strings.TrimSpace(rest), "\n")
	schedule, _, found := strings.Cut(schedule, "\nGuests\n")
	if !ok || !found {
		return false
	}
	lines := strings.Split(schedule, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line == m.calendarEvent.Location || scheduleLine.MatchString(line) {
			continue
		}
		if i > 0 && i+1 < len(lines) && lines[i-1] == "Organizer" && strings.EqualFold(strings.TrimSpace(lines[i+1]), m.calendarEvent.Organizer) && m.calendarEvent.Organizer != "" {
			continue
		}
		if !m.eventParticipant(line) {
			return false
		}
	}
	return true
}

func (m Message) eventParticipant(line string) bool {
	for _, person := range m.calendarEvent.Attendees {
		if person.Name == line || person.Email == line {
			return true
		}
	}
	return false
}

// CalendarReviewText keeps notes and attendee fields that a schedule view omits.
// Encoded payloads and nested files need a separate reader before disclosure.
func CalendarReviewText(raw []byte, limit int) (string, bool) {
	if limit <= 0 || !utf8.Valid(raw) || utf8.RuneCount(raw) > limit {
		return "", false
	}
	lines := unfoldICalendar(bytes.TrimSpace(raw))
	if len(lines) < 3 || !strings.EqualFold(lines[0], "BEGIN:VCALENDAR") || !strings.EqualFold(lines[len(lines)-1], "END:VCALENDAR") {
		return "", false
	}
	var stack []string
	for i, text := range lines {
		if text == "" {
			continue
		}
		line, ok := parseICalLine(text)
		if !ok || line.name == "" || line.is("ATTACH") || strings.Contains(strings.ToLower(text), "data:") ||
			line.param("ENCODING") != "" || strings.EqualFold(strings.TrimSpace(line.param("VALUE")), "BINARY") {
			return "", false
		}
		switch {
		case line.is("BEGIN"):
			if i > 0 && strings.EqualFold(line.value, "VCALENDAR") {
				return "", false
			}
			stack = append(stack, line.value)
		case line.is("END"):
			if len(stack) == 0 || !strings.EqualFold(stack[len(stack)-1], line.value) {
				return "", false
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 && i != len(lines)-1 {
				return "", false
			}
		}
	}
	if len(stack) != 0 {
		return "", false
	}
	return strings.Join(lines, "\n"), true
}
