// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

import (
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/platform/emailview"
)

// AccountMessage builds the complete account message from its actual context.
func (c Copy) AccountMessage(invitation bool, inviter, company, link string) emailview.Message {
	var content emailview.Content
	title, intro, action, closing := c.ResetSubject, c.ResetIntro, c.ResetAction, c.ResetIgnore
	if invitation {
		title, intro, action, closing = c.InviteSubject, c.InviteIntro, c.InviteAction, c.InviteIgnore
		if inviter != "" && company != "" {
			content.Lead(fmt.Sprintf(c.InviteBy, OneLine(inviter), OneLine(company)))
		}
	}
	if !invitation || inviter == "" || company == "" {
		content.Lead(intro)
	}
	content.Action(action, link)
	content.Footnote(closing)
	return content.Message(title, string(c.Language), c.Preview(title))
}

// ReturnMessage asks an erased subject to confirm that they may be stored again.
func (c Copy) ReturnMessage(link string) emailview.Message {
	var content emailview.Content
	content.Lead(c.ReturnIntro)
	content.Action(c.ReturnAction, link)
	content.Footnote(c.ReturnIgnore)
	return content.Message(c.ReturnSubject, string(c.Language), c.Preview(c.ReturnSubject))
}

// RoomMessage identifies the shared material and discloses personal access and activity recording.
func (c Copy) RoomMessage(title, inviter, company, link string, expires time.Time) emailview.Message {
	var content emailview.Content
	if inviter != "" && company != "" {
		content.Lead(fmt.Sprintf(c.RoomSharedBy, OneLine(inviter), OneLine(company)))
	} else if company != "" {
		content.Lead(OneLine(company))
	}
	content.Paragraph(c.RoomIntro)
	content.Heading(OneLine(title))
	content.Action(c.RoomAction, link)
	content.Note(fmt.Sprintf(c.RoomPersonal, c.Instant(expires)), emailview.Info)
	content.Note(c.RoomDisclosure, emailview.Neutral)
	content.Footnote(c.RoomIgnore)
	return content.Message(c.RoomSubject+" · "+OneLine(title), string(c.Language), c.RoomPreview)
}

// RoomChangeLine names the author without copying private comments into email.
func (c Copy) RoomChangeLine(author string, document bool) string {
	var comment, added string
	switch c.Language {
	case "de":
		comment, added = "Kommentar", "Dokument hinzugefügt"
	case "vi":
		comment, added = "Bình luận", "Đã thêm tài liệu"
	default:
		comment, added = "Comment", "Document added"
	}
	if document {
		comment = added
	}
	if author == "" {
		return comment
	}
	return OneLine(author) + " · " + comment
}

// RoomChanges keeps the opt-out separate from room access.
func (c Copy) RoomChanges(title string, lines []string, base, token string) (string, emailview.Message) {
	var body emailview.Content
	subject := OneLine(title)
	body.Heading(subject)
	for _, line := range lines {
		body.Paragraph(OneLine(line))
	}
	body.Action(c.RoomAction, Destination(base, "/#/room"))
	stop := "Stop update emails"
	switch c.Language {
	case "de":
		stop = "E-Mail-Updates abbestellen"
	case "vi":
		stop = "Ngừng nhận email cập nhật"
	}
	body.Action(stop, Destination(base, "/#/room?stop="+token))
	return subject, body.Message(subject, string(c.Language), subject)
}
