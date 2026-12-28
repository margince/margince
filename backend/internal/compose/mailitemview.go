// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"fmt"
	"slices"
	"strings"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
)

func mailWorkItem(item briefapi.WorklistItem, words mailcopy.Copy, zone *time.Location) (emailview.Item, bool) {
	if item.Source == briefapi.WorklistItemSourceApproval && !slices.Contains(item.Actions, briefapi.WorklistItemActions("decide")) {
		return emailview.Item{}, false
	}
	row := emailview.Item{Title: mailcopy.OneLine(mailWorkLabel(item)), Verb: mailWorkAction(item, words)}
	if strings.TrimSpace(row.Title) == "" {
		return emailview.Item{}, false
	}
	question := mailDomainQuestion(item, words)
	if question != "" {
		row.Lines = append(row.Lines, emailview.Line{Text: mailcopy.OneLine(question)})
	}
	if item.Detail != nil && *item.Detail != "" {
		row.Lines = append(row.Lines, emailview.Line{Text: mailcopy.OneLine(*item.Detail)})
	}
	if suggested := mailDomainSuggestion(item, words); suggested != "" {
		row.Lines = append(row.Lines, emailview.Line{Text: mailcopy.OneLine(suggested)})
	}
	if item.CauseLabel != nil && *item.CauseLabel != "" {
		row.Lines = append(row.Lines, emailview.Line{Text: mailcopy.OneLine(*item.CauseLabel), Tone: emailview.Warning})
	}
	if item.Owner != nil && item.Owner.Label != nil {
		row.Lines = append(row.Lines, emailview.Line{Text: words.MailOwner + ": " + mailcopy.OneLine(*item.Owner.Label)})
	}
	if item.DueAt != nil {
		row.Lines = append(row.Lines, emailview.Line{Text: words.MailDue + ": " + mailWorkDue(item, *item.DueAt, words, zone), Tone: emailview.Info})
	}
	return row, true
}

// mailWorkLabel prefers the item's own title over its subject's label.
func mailWorkLabel(item briefapi.WorklistItem) string {
	if item.Title != nil && *item.Title != "" {
		return *item.Title
	}
	if item.Subject != nil && item.Subject.Label != nil {
		return *item.Subject.Label
	}
	return ""
}

// mailWorkDue names a weekly commitment's day, which has no clock time.
func mailWorkDue(item briefapi.WorklistItem, dueAt time.Time, words mailcopy.Copy, zone *time.Location) string {
	if item.Source == briefapi.WorklistItemSourceWeeklyCommitment {
		return words.Date(dueAt)
	}
	if zone != nil {
		dueAt = dueAt.In(zone)
	}
	return words.Instant(dueAt)
}

func routineFooterContent(base string, words mailcopy.Copy) emailview.Content {
	var content emailview.Content
	content.Footnote(words.MailWhy)
	content.FootnoteAction(words.ManagePreferencesLabel, mailcopy.Destination(base, mailcopy.PreferencesFragment))
	return content
}

// writeMailItemLink links every row. A task, a meeting or its outcome opens
// on Home; any other row opens its record page, or Home when it has none. An
// approval with no record opens itself: Home's focus finds only the day's rows.
func writeMailItemLink(body *emailview.Content, item briefapi.WorklistItem, base string, words mailcopy.Copy) {
	fragment := ""
	if item.Subject != nil && !opensOnHome(item.Source) {
		fragment = mailcopy.RecordFragment(string(item.Subject.Type), item.Subject.Id.String())
	}
	if item.Subject == nil && item.Source == briefapi.WorklistItemSourceApproval {
		fragment = mailcopy.RecordFragment("approval", item.Id)
	}
	if fragment == "" {
		fragment = mailcopy.WorkItemFragment(string(item.Source), item.Id)
	}
	body.ItemAction(words.MailReview, mailcopy.Destination(base, fragment))
}

// opensOnHome names the rows whose id is an activity with no page of its own.
func opensOnHome(source briefapi.WorklistItemSource) bool {
	switch source {
	case briefapi.WorklistItemSourceTask, briefapi.WorklistItemSourceMeeting, briefapi.WorklistItemSourceMeetingOutcome:
		return true
	default:
		return false
	}
}

func mailWorkAction(item briefapi.WorklistItem, words mailcopy.Copy) string {
	if item.PrimaryAction != nil && *item.PrimaryAction == briefapi.WorklistItemPrimaryActionComplete {
		return words.MailTask
	}
	if slices.Contains(item.Actions, briefapi.WorklistItemActionsReply) {
		return words.MailReply
	}
	if item.Source == briefapi.WorklistItemSourceMeeting {
		return words.MailPrepare
	}
	return words.MailReview
}

// mailDomainQuestion is the question a company-question row asks, which its
// reason alone never states. It names a sender the reader may see, else the
// sender's address, else the domain, as the app's row does.
func mailDomainQuestion(item briefapi.WorklistItem, words mailcopy.Copy) string {
	if item.Source != briefapi.WorklistItemSourceDomainQuestion {
		return ""
	}
	asked := item.DomainContext
	switch {
	case asked != nil && len(asked.Contacts) > 0:
		return fmt.Sprintf(words.MailDomainQuestion, asked.Contacts[0].Name)
	case asked != nil && asked.SenderAddress != nil && !asked.HiddenSenders:
		return fmt.Sprintf(words.MailDomainQuestion, *asked.SenderAddress)
	default:
		return fmt.Sprintf(words.MailDomainQuestionDomain, item.Id)
	}
}

// mailDomainSuggestion names the company a confirm would link, so the mail
// says what Review will ask the reader to approve.
func mailDomainSuggestion(item briefapi.WorklistItem, words mailcopy.Copy) string {
	if item.Source != briefapi.WorklistItemSourceDomainQuestion || item.DomainContext == nil || item.DomainContext.SuggestedCompany == nil {
		return ""
	}
	return fmt.Sprintf(words.MailDomainSuggested, item.DomainContext.SuggestedCompany.Name)
}
