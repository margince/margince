// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/platform/emailview"
)

func (c Copy) meetingWords() (string, string, string) {
	prefix, intro, action := "Reminder: ", "Your meeting is coming up.", "Reschedule or cancel"
	switch c.Language {
	case German:
		prefix, intro, action = "Erinnerung: ", "Ihr Termin steht an.", "Termin verschieben oder absagen"
	case Vietnamese:
		prefix, intro, action = "Nhắc cuộc hẹn: ", "Sắp đến cuộc hẹn của quý khách.", "Đổi lịch hoặc hủy cuộc hẹn"
	}
	return prefix, intro, action
}

// IsMeetingReminder recognizes the generated mail even after a mailbox import has lost its headers.
func IsMeetingReminder(subject, opening string) bool {
	head, _, found := strings.CutLast(subject, " · ")
	if !found {
		return false
	}
	for _, words := range catalog {
		prefix, intro, _ := words.meetingWords()
		title, titled := strings.CutPrefix(head, prefix)
		rest, opens := strings.CutPrefix(opening, intro)
		if titled && opens && titleLineFollows(rest, title) {
			return true
		}
	}
	return false
}

// titleLineFollows holds when the meeting title is the whole line after the
// intro, as MeetingMessage writes it. A sender who reuses the subject and the
// intro writes on in the intro's line, or adds words after the title. Only an
// opening that ends inside the title line may match a part of the title.
func titleLineFollows(rest, title string) bool {
	first, _ := utf8.DecodeRuneInString(rest)
	if !LineBreak(first) {
		return false
	}
	rest, title = strings.TrimLeftFunc(rest, unicode.IsSpace), strings.TrimSpace(title)
	if end := strings.IndexFunc(rest, LineBreak); end >= 0 {
		return strings.TrimSpace(rest[:end]) == title
	}
	return rest != "" && strings.HasPrefix(title, strings.TrimSpace(rest))
}

// MeetingMessage renders the reminder sent before a booking starts.
func (c Copy) MeetingMessage(title, description, location, link string, start, end time.Time) emailview.Message {
	prefix, intro, action := c.meetingWords()
	unit := "min"
	if c.Language == German {
		unit = "Min."
	}
	if c.Language == Vietnamese {
		unit = "phút"
	}
	details := []string{OneLine(title), c.meetingInterval(start, end), fmt.Sprintf("%d %s", int(end.Sub(start)/time.Minute), unit)}
	if strings.TrimSpace(location) != "" {
		details = append(details, location)
	}
	if strings.TrimSpace(description) != "" {
		details = append(details, description)
	}
	var content emailview.Content
	content.Paragraph(intro)
	content.Paragraph(strings.Join(details, "\n"))
	content.Action(action, link)
	message := content.Message(prefix+OneLine(title)+" · "+c.Date(start), string(c.Language), intro)
	message.Text = content.String()
	return message
}
