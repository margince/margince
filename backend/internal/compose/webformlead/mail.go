// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"strings"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
)

// MailedPost reads what the visitor sent, as the notice's reader may read it
// now. Nil with no failure means the notice no longer stands. A failure says
// what could not be read, in the words kept on the notice.
func MailedPost(ctx context.Context, db *database.DB, attempt notices.EmailAttempt) (sent *crmcontracts.WebFormSubmission, failure string) {
	current, err := NoticeStands(ctx, db, attempt)
	if err != nil {
		return nil, "website lead could not be read"
	}
	if !current {
		return nil, ""
	}
	if attempt.WebsiteActivityID == nil {
		return nil, "website notice has no accepted post"
	}
	post, err := activities.NewStore(db).GetActivity(ctx, *attempt.WebsiteActivityID, storekit.LiveOnly)
	if hiddenFromSeat(err) {
		return nil, ""
	}
	if err != nil || post.WebForm == nil {
		return nil, "website post could not be read"
	}
	return post.WebForm, ""
}

// WriteMail lists what the visitor sent, then the two choices. Both only open
// a page, so a mail scanner that follows them assigns nothing.
func WriteMail(body *emailview.Content, target notices.Target, sent crmcontracts.WebFormSubmission, base string, words mailcopy.Copy) {
	var facts []emailview.Fact
	for _, fact := range []struct {
		label string
		value *string
	}{
		{words.WebsiteLeadName, sent.FullName},
		{words.WebsiteLeadEmail, &sent.Email},
		{words.WebsiteLeadCompany, sent.Company},
		{words.WebsiteLeadPhone, sent.Phone},
	} {
		if fact.value != nil && strings.TrimSpace(*fact.value) != "" {
			facts = append(facts, emailview.Fact{Label: fact.label, Value: mailcopy.OneLine(*fact.value)})
		}
	}
	body.Facts(facts...)
	if sent.Message != nil && strings.TrimSpace(*sent.Message) != "" {
		body.Heading(words.WebsiteLeadMessage)
		body.Paragraph(strings.TrimSpace(*sent.Message))
	}
	open := words.WebsiteLeadOpen
	if target.Type != leadType {
		open = words.WebsiteContactOpen
	}
	record := mailcopy.RecordFragment(target.Type, target.ID.String())
	body.Action(open, mailcopy.Destination(base, record))
	body.SecondaryAction(words.WebsiteLeadAssign, mailcopy.Destination(base, record+mailcopy.AssignQuery))
}
