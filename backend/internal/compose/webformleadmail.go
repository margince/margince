// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// webFormVisitor is who sent a post, as the record's owner may read them now.
type webFormVisitor struct {
	name, company, email string
}

// refreshWebFormLead reads the record a post landed on as its owner. A record
// gone, or one they can no longer read, is no longer theirs to hear about.
func refreshWebFormLead(ctx context.Context, pool *pgxpool.Pool, attempt notices.EmailAttempt) (notices.EmailAttempt, approvalMailFacts, bool, error) {
	visitor, readable, err := readWebFormVisitor(ctx, pool, attempt.Notice.Target)
	if err != nil || !readable {
		return attempt, approvalMailFacts{}, false, err
	}
	words := recipientMailCopy(ctx, pool).WebLead
	facts := approvalMailFacts{Rich: true, Heading: visitor.name}
	if facts.Heading == "" {
		facts.Heading = visitor.email
	}
	for _, line := range []approvalMailLine{
		{Label: words.Name, Value: visitor.name},
		{Label: words.Company, Value: visitor.company},
		{Label: words.Email, Value: visitor.email},
	} {
		if line.Value != "" {
			facts.Lines = append(facts.Lines, line)
		}
	}
	return attempt, facts, true, nil
}

func readWebFormVisitor(ctx context.Context, pool *pgxpool.Pool, target notices.Target) (webFormVisitor, bool, error) {
	store := newContactsStore(InstallationDB(pool))
	var visitor webFormVisitor
	var err error
	switch target.Type {
	case (ids.LeadID{}).EntityType():
		lead, readErr := store.GetLead(ctx, ids.From[ids.LeadKind](target.ID), storekit.LiveOnly)
		visitor, err = webFormVisitor{name: visitorText(lead.FullName), company: visitorText(lead.CompanyName), email: visitorAddress(lead.Email)}, readErr
	case (ids.ContactID{}).EntityType():
		contact, readErr := store.GetContact(ctx, ids.From[ids.ContactKind](target.ID), storekit.LiveOnly)
		visitor, err = webFormVisitor{name: contact.FullName, email: visitorAddress(contact.PrimaryEmail)}, readErr
	default:
		return visitor, false, nil
	}
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied) {
		return visitor, false, nil
	}
	return visitor, err == nil, err
}

// webFormLeadMessage is the mail for one post: who sent it, on which form, and
// a link to the record.
func webFormLeadMessage(item approvalMailItem, base string, words mailcopy.Copy) (string, emailview.Message) {
	notice := item.attempt.Notice.InLanguage(textlang.Lang(words.Language))
	lead := words.WebLead
	room := notificationSubjectLimit - utf8.RuneCountInString(lead.Subject)
	subject := lead.Subject + mailcopy.WordSnippet(mailcopy.OneLine(item.facts.Heading), room)
	var body emailview.Content
	body.Paragraph(lead.Intro)
	body.Heading(mailcopy.OneLine(notice.Subject))
	facts := make([]emailview.Fact, 0, len(item.facts.Lines))
	for _, line := range item.facts.Lines {
		facts = append(facts, emailview.Fact{Label: line.Label, Value: mailcopy.Snippet(line.Value, 600)})
	}
	body.Facts(facts...)
	body.Action(lead.Open, mailcopy.Destination(base, mailcopy.RecordFragment(notice.Target.Type, notice.Target.ID.String())))
	return subject, body.Message(subject, string(words.Language), lead.Preview)
}

func visitorText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func visitorAddress(value *openapi_types.Email) string {
	if value == nil {
		return ""
	}
	return string(*value)
}
