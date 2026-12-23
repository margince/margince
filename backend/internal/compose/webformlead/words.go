// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"strings"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// noticeMessageCharacters bounds the visitor's words in a notice. The record
// keeps the whole message.
const noticeMessageCharacters = 600

// websitePost is one accepted post and the record it landed on.
type websitePost struct {
	form   string
	source ids.UUID
	target notices.Target
	// owner is the record's owner; nil offers it to the form's team.
	owner *ids.UUID
	// assignedBy names the colleague who gave the record to its owner. Empty
	// when the owner had it as the post landed.
	assignedBy string
	// reoffered says the team had the record before, and somebody gave it back.
	reoffered bool
}

// notice tells one colleague about the post, with what the visitor sent.
func (p websitePost) notice(recipient ids.UUID, sent *crmcontracts.WebFormSubmission) (notices.NewNotice, error) {
	if p.assignedBy != "" {
		headline := systemtext.Sentence("form.lead_assigned", label(p.assignedBy), label(visitor(sent)))
		return p.line(recipient, notices.WebsiteLeadNoticeKey(p.source), headline, submitted(sent))
	}
	key := notices.WebsiteLeadNoticeKey(p.source)
	if p.owner == nil {
		key = notices.WebsiteLeadClaimNoticeKey(p.source)
	}
	return p.arrival(recipient, key, sent, true)
}

// arrival says a lead came in. Only a line about this very post lists what the
// visitor sent.
func (p websitePost) arrival(recipient ids.UUID, key string, sent *crmcontracts.WebFormSubmission, thisPost bool) (notices.NewNotice, error) {
	headline := systemtext.Sentence("form.lead_arrived", label(visitor(sent)), label(p.form))
	if p.form == "" {
		headline = systemtext.Sentence("form.owner_subject", label(visitor(sent)))
	}
	if !thisPost {
		return p.line(recipient, key, headline, nil)
	}
	return p.line(recipient, key, headline, submitted(sent))
}

// taken says who has the record now, on a line that offered or gave it to the
// recipient. It names nothing the line did not already say about the visitor.
func (p websitePost) taken(recipient ids.UUID, key, holder string, sent *crmcontracts.WebFormSubmission) (notices.NewNotice, error) {
	return p.line(recipient, key, systemtext.Sentence("form.lead_taken", label(holder), label(visitor(sent))), nil)
}

func (p websitePost) line(recipient ids.UUID, key string, headline, body *systemtext.Component) (notices.NewNotice, error) {
	out := notices.NewNotice{
		Recipient: ids.From[ids.UserKind](recipient), Kind: notices.KindWebsiteLead, Target: p.target, DedupeKey: key,
		SystemText: &systemtext.Message{Version: 1, Subject: headline, Body: body},
	}
	var err error
	if out.Subject, err = headline.Render(textlang.English); err != nil || body == nil {
		return out, err
	}
	out.Body, err = body.Render(textlang.English)
	return out, err
}

// submitted lists the fields the visitor filled in, one to a line.
func submitted(sent *crmcontracts.WebFormSubmission) *systemtext.Component {
	var lines []*systemtext.Component
	for _, field := range []struct {
		code  string
		value *string
	}{
		{"lead.arrival_name", sent.FullName},
		{"lead.arrival_email", &sent.Email},
		{"lead.arrival_company", sent.Company},
		{"lead.arrival_phone", sent.Phone},
		{"form.lead_message", sent.Message},
	} {
		if value := said(field.value); value != "" {
			lines = append(lines, systemtext.Sentence(field.code, label(value)))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	out := systemtext.Sequence(lines[0], lines[1:]...)
	out.Layout = systemtext.LayoutLines
	return out
}

// visitor names who wrote in: their name, with the company behind it.
func visitor(sent *crmcontracts.WebFormSubmission) string {
	name, company := said(sent.FullName), said(sent.Company)
	switch {
	case name == "" && company == "":
		return sent.Email
	case name == "":
		return company
	case company == "":
		return name
	}
	return name + " (" + company + ")"
}

func said(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func label(value string) systemtext.Argument {
	return systemtext.Label(mailcopy.Snippet(value, noticeMessageCharacters))
}
