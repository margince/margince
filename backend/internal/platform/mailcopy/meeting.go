// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

import (
	"fmt"
	"strings"
	"time"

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
	if !strings.Contains(subject, " · ") {
		return false
	}
	for _, words := range catalog {
		prefix, intro, _ := words.meetingWords()
		if strings.HasPrefix(subject, prefix) && strings.HasPrefix(opening, intro) {
			return true
		}
	}
	return false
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
