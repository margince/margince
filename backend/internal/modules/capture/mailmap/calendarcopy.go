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
	if len([]rune(body)) > 20000 || !m.calendarTemplate(payload) {
		return m.calendarEvent
	}
	event := *m.calendarEvent
	event.NoticeDigest = calendarevent.CopyDigest(credentialmask.MaskText(m.subject), body)
	return &event
}

var reminderTrigger = regexp.MustCompile(`^-P([0-9]+D)?T([0-9]+H)?[0-9]+M([0-9]+S)?$`)

var bookingDescription = regexp.MustCompile(`^Reschedule or cancel: (https://[a-zA-Z0-9.-]+/#/book/manage-[A-Za-z0-9_-]{43})\n\n`)

func (m Message) stockEventText(link string) bool {
	text := strings.ReplaceAll(m.body, "\r\n", "\n")
	intro, footer, ok := strings.Cut(text, "~~//~~\n")
	if !ok || m.calendarEvent.Title == "" {
		return false
	}
	guests := "Guests"
	switch {
	case strings.HasPrefix(footer, "Einladung von Google Kalender: https://calendar.google.com/"):
		if !strings.Contains(footer, "Sie erhalten diese E-Mail, weil") {
			return false
		}
		guests = "Gäste"
	case strings.HasPrefix(footer, "Invitation from Google Calendar: https://calendar.google.com/"), strings.HasPrefix(footer, "Sent by Google Calendar: https://calendar.google.com/"):
		if !strings.Contains(footer, "You are receiving this email because") {
			return false
		}
	default:
		return false
	}
	pre, rest, ok := strings.Cut(intro, m.calendarEvent.Title+"\n")
	if !ok || (pre != "" && !strings.HasSuffix(pre, "\n")) || !m.scheduleOnly(rest, guests, link) {
		return false
	}
	return m.stockIntro(strings.TrimSpace(pre), link)
}

func (m Message) stockIntro(first, link string) bool {
	switch m.calendarMethod {
	case "REPLY":
		return !strings.ContainsAny(first, "\n?!") && (strings.HasSuffix(first, " has accepted this invitation.") || strings.HasSuffix(first, " has declined this invitation."))
	case "CANCEL":
		return first == "This event has been canceled"
	case "REQUEST":
		if first == "This event has been updated" {
			return true
		}
		return link != "" && (first == "" || first == "This event has been updated\nChanged: time" || first == "This event has been updated\nChanged: title")
	}
	return false
}

type eventReminder struct{ active, display, description, trigger bool }

func (r eventReminder) complete() bool {
	return r.display && r.description && r.trigger
}

func (r *eventReminder) consume(line icalLine) bool {
	switch {
	case line.is("ACTION") && line.value == "DISPLAY" && !r.display:
		r.display = true
	case line.is("DESCRIPTION") && line.value == "This is an event reminder" && !r.description:
		r.description = true
	case line.is("TRIGGER") && reminderTrigger.MatchString(line.value) && !r.trigger:
		r.trigger = true
	case line.is("END") && strings.EqualFold(line.value, "VALARM") && r.complete():
		r.active = false
	default:
		return false
	}
	return true
}

func (m Message) calendarTemplate(payload []byte) bool {
	if !bytes.HasPrefix(payload, []byte("BEGIN:VCALENDAR")) || !bytes.HasSuffix(bytes.TrimSpace(payload), []byte("END:VCALENDAR")) {
		return false
	}
	var event eventTemplate
	for _, line := range icalLines(payload) {
		if !event.consume(line, m.calendarMethod) {
			return false
		}
	}
	return !event.alarm.active && event.methods == 1 && event.starts == 1 && event.ends == 1 &&
		event.descriptions <= 1 && m.stockEventText(event.link)
}

type eventTemplate struct {
	starts, ends, methods, descriptions int
	link                                string
	alarm                               eventReminder
}

func (e eventTemplate) inEvent() bool {
	return e.starts == 1 && e.ends == 0
}

func (e *eventTemplate) consume(line icalLine, method string) bool {
	if e.alarm.active {
		return e.alarm.consume(line)
	}
	switch {
	case line.is("BEGIN") && strings.EqualFold(line.value, "VEVENT"):
		e.starts++
	case line.is("END") && strings.EqualFold(line.value, "VEVENT"):
		e.ends++
	case line.is("BEGIN") && strings.EqualFold(line.value, "VALARM"):
		e.alarm.active = true
		return !e.alarm.display && e.inEvent()
	case line.is("END") && strings.EqualFold(line.value, "VALARM"):
		return false
	case line.is("METHOD"):
		e.methods++
		return line.value == method
	case line.is("COMMENT"), line.is("X-ALT-DESC"), line.is("ATTACH"):
		return false
	case line.is("DESCRIPTION"):
		e.descriptions++
		var valid bool
		e.link, valid = eventInstructions(icalText(line.value))
		return valid && e.inEvent()
	}
	return true
}

func eventInstructions(desc string) (string, bool) {
	var link string
	if match := bookingDescription.FindStringSubmatch(desc); match != nil {
		link = match[1]
		desc = strings.TrimPrefix(desc, match[0])
		if desc == "" {
			return "", false
		}
	}
	return link, desc == "" || meetInstructions(desc)
}

// Only known lines can rule out a note between meeting links.
var meetLine = regexp.MustCompile(`^((Join with Google Meet|Über Google Meet teilnehmen): https://meet\.google\.com/[a-z]{3}-[a-z]{4}-[a-z]{3}|` +
	`(Or dial|Oder telefonisch): \([A-Z]{2}\) [+()0-9 .-]+ PIN: [0-9 ]+#|Join using SIP|[0-9]+@[a-zA-Z0-9.-]+ \(ID: [0-9]+\)|` +
	`(More joining options|More phone numbers|Weitere Telefonnummern): https://tel\.meet/[a-z]{3}-[a-z]{4}-[a-z]{3}(\?pin=[0-9]+(&hs=[0-9]+)?)?|(Learn more about Meet at|Weitere Informationen zu Meet): https://support\.google\.com/a/users/answer/[0-9]+)$`)

func meetInstructions(desc string) bool {
	first, rest, ok := strings.Cut(desc, "\n")
	if !ok || !strings.HasPrefix(first, "-::~") || strings.Trim(first, "-:~") != "" {
		return false
	}
	end := "Please do not edit this section."
	start := "Join with Google Meet: "
	if strings.HasPrefix(rest, "Über Google Meet teilnehmen: ") {
		start = "Über Google Meet teilnehmen: "
		end = "Bitte bearbeite diesen Abschnitt nicht."
	}
	body, ok := strings.CutSuffix(rest, end+"\n"+first)
	if !ok || !strings.HasPrefix(body, start) || !strings.HasSuffix(body, "\n") {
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
const clockRange = `[0-9]{1,2}(:[0-9]{2})?([AaPp][Mm])? – [0-9]{1,2}(:[0-9]{2})?([AaPp][Mm])?`

var scheduleLine = regexp.MustCompile(`^(When|Location|Organizer|Organisator|Mit Google Meet teilnehmen|Per Telefon teilnehmen|Weitere Telefonnummern|More phone numbers|Join with Google Meet|Join by phone|More joining options|Join by SIP|Join using SIP|` +
	`(ID|PIN):?[ #0-9]*|(\([A-Z]{2}\) )?[()+0-9 #.-]+|(Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday)( [A-Z][a-z]{2} [0-9]{1,2}, [0-9]{4} ⋅ ` + clockRange + `)?|` +
	`(Montag|Dienstag|Mittwoch|Donnerstag|Freitag|Samstag|Sonntag),? [0-9]{1,2}\. [[:alpha:]äÄ]{3,10}\.? [0-9]{4} ⋅ ` + clockRange + `|` +
	`((Central European|Indochina|Eastern|Central|Mountain|Pacific|Western European|Eastern European|British Summer|India Standard|Japan Standard) Time|Mitteleuropäische Zeit) - [[:alpha:] /]+|` +
	`https://(tel\.meet|(meet|calendar|support)\.google\.com)/[^[:space:]]+|[^[:space:]@]+@[^[:space:]@]+)$`)

func (m Message) scheduleOnly(rest, guests, link string) bool {
	schedule, attendees, found := strings.Cut(rest, "\n"+guests+"\n")
	if !found || !m.calendarGuests(attendees) {
		return false
	}
	lines := strings.Split(schedule, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "Reschedule or cancel:" && link != "" && i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == link {
			lines[i+1] = ""
			link = ""
			continue
		}
		if line == "" || line == m.calendarEvent.Location || scheduleLine.MatchString(line) {
			continue
		}
		if m.organizerLine(lines, i) {
			continue
		}
		if !m.eventParticipant(line) {
			return false
		}
	}
	return link == ""
}

func (m Message) organizerLine(lines []string, i int) bool {
	return i > 0 && i+1 < len(lines) && (lines[i-1] == "Organizer" || lines[i-1] == "Organisator") && strings.EqualFold(strings.TrimSpace(lines[i+1]), m.calendarEvent.Organizer) && m.calendarEvent.Organizer != ""
}

var guestReply = regexp.MustCompile(`^(Reply for [^[:space:]@]+@[^[:space:]@]+ and view more details|Für [^[:space:]@]+@[^[:space:]@]+ antworten und weitere Details ansehen|https://calendar\.google\.com/[^[:space:]]+)$`)

func (m Message) calendarGuests(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case "", "View all guest info", "Alle Gästeinformationen ansehen", "Your attendance is optional.", "Ihre Anwesenheit ist optional.":
			continue
		}
		name := strings.TrimSuffix(strings.TrimSuffix(line, " - organizer"), " - Organisator")
		if !guestReply.MatchString(line) && !m.eventParticipant(name) && !strings.EqualFold(name, m.calendarEvent.Organizer) {
			return false
		}
	}
	return true
}

func (m Message) eventParticipant(line string) bool {
	for _, attendee := range m.calendarEvent.Attendees {
		if attendee.Name == line || attendee.Email == line {
			return true
		}
	}
	return false
}

func reviewableCalendarLine(text string) (icalLine, bool) {
	line, ok := parseICalLine(text)
	return line, ok && line.name != "" && !line.is("ATTACH") && !strings.Contains(strings.ToLower(text), "data:") &&
		line.param("ENCODING") == "" && !strings.EqualFold(strings.TrimSpace(line.param("VALUE")), "BINARY")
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
	if !reviewableCalendar(lines) {
		return "", false
	}
	return credentialmask.MaskText(strings.Join(lines, "\n")), true
}

func reviewableCalendar(lines []string) bool {
	var stack []string
	for i, text := range lines {
		if text == "" {
			continue
		}
		line, ok := reviewableCalendarLine(text)
		if !ok {
			return false
		}
		switch {
		case line.is("BEGIN"):
			if i > 0 && strings.EqualFold(line.value, "VCALENDAR") {
				return false
			}
			stack = append(stack, line.value)
		case line.is("END"):
			if len(stack) == 0 || !strings.EqualFold(stack[len(stack)-1], line.value) {
				return false
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 && i != len(lines)-1 {
				return false
			}
		}
	}
	return len(stack) == 0
}
