// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestCustomerWorkIsUsefulWithoutAnAIFinding(t *testing.T) {
	title := "Northstar needs the revised quote"
	detail := "Buyer asked for the two-year option."
	item := crmcontracts.WorklistItem{Title: &title, Detail: &detail}
	for _, language := range mailcopy.Languages() {
		rendered := mailWorkText(item, mailcopy.For(string(language)), nil)
		if !strings.Contains(rendered, title) || !strings.Contains(rendered, detail) {
			t.Fatalf("%s lost the customer context: %s", language, rendered)
		}
	}
}

func TestAnUnnamedWorkItemCannotBecomeACountOnlyTeaser(t *testing.T) {
	if got := mailWorkText(crmcontracts.WorklistItem{}, mailcopy.For("en"), nil); got != "" {
		t.Fatalf("unnameable item = %q", got)
	}
}

func TestMailActionsUseTheWorklistWireVocabulary(t *testing.T) {
	words := mailcopy.For("en")
	complete := crmcontracts.WorklistItemPrimaryActionComplete
	for _, test := range []struct {
		item crmcontracts.WorklistItem
		want string
	}{
		{crmcontracts.WorklistItem{PrimaryAction: &complete}, words.MailTask},
		{crmcontracts.WorklistItem{Actions: []crmcontracts.WorklistItemActions{crmcontracts.WorklistItemActionsReply}}, words.MailReply},
		{crmcontracts.WorklistItem{Source: crmcontracts.WorklistItemSourceMeeting}, words.MailPrepare},
		{crmcontracts.WorklistItem{Source: crmcontracts.WorklistItemSourceMeetingOutcome}, words.MailReview},
	} {
		if got := mailWorkAction(test.item, words); got != test.want {
			t.Errorf("action = %q, want %q", got, test.want)
		}
	}
}

func TestDateOnlyPromiseDoesNotInventOrShiftADeadlineTime(t *testing.T) {
	zone := time.FixedZone("ICT", 7*60*60)
	due := time.Date(2026, 10, 23, 23, 59, 59, 0, zone)
	title := "Agree the renewal"
	item := crmcontracts.WorklistItem{Source: crmcontracts.WorklistItemSourceWeeklyCommitment, Title: &title, DueAt: &due}
	got := mailWorkText(item, mailcopy.For("de"), time.FixedZone("PDT", -7*60*60))
	if !strings.Contains(got, "23.10.2026") || strings.Contains(got, "23:59") || strings.Contains(got, "UTC") {
		t.Fatalf("date-only commitment changed: %s", got)
	}
	item.Source = crmcontracts.WorklistItemSourceTask
	got = mailWorkText(item, mailcopy.For("de"), zone)
	if !strings.Contains(got, "23:59") || !strings.Contains(got, "UTC+07:00") {
		t.Fatalf("timed task lost its instant: %s", got)
	}
}

func TestAnApprovalWithoutADecisionActionDoesNotAskForAttentionByMail(t *testing.T) {
	item := crmcontracts.WorklistItem{Source: crmcontracts.WorklistItemSourceApproval, Title: new("Review the stage change")}
	if got := mailWorkText(item, mailcopy.For("en"), nil); got != "" {
		t.Fatalf("unactionable approval mailed: %s", got)
	}
	item.Actions = []crmcontracts.WorklistItemActions{"decide"}
	if got := mailWorkText(item, mailcopy.For("en"), nil); got == "" {
		t.Fatal("ready approval omitted")
	}
}

// mailWorkText is a work item in the plain alternative, or "" when the item
// does not belong in mail.
func mailWorkText(item crmcontracts.WorklistItem, words mailcopy.Copy, zone *time.Location) string {
	row, ok := mailWorkItem(item, words, zone)
	if !ok {
		return ""
	}
	var content emailview.Content
	content.Item(row)
	return content.String()
}

func TestAWorkItemMarksItsCauseAndDeadlineWithStatusDots(t *testing.T) {
	title, cause := "Reply to Ana Sommer", "Customer waiting"
	due := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	row, ok := mailWorkItem(crmcontracts.WorklistItem{Title: &title, CauseLabel: &cause, DueAt: &due}, mailcopy.For("en"), time.UTC)
	if !ok {
		t.Fatal("a named item was dropped")
	}
	var content emailview.Content
	content.Item(row)
	markup := emailview.Render(content.Message("Your priorities", "en", ""), emailview.Letterhead{})
	for _, want := range []string{`class="bg-warningText"`, "</span>" + cause + "</span>", `class="bg-infoText"`} {
		if !strings.Contains(markup, want) {
			t.Errorf("the row lost %q", want)
		}
	}
}

func TestEveryMailedWorkItemLinksIntoMargince(t *testing.T) {
	const base = "https://crm.example.test"
	activity := ids.NewV7()
	deal := ids.NewV7()
	subject := func(kind crmcontracts.AttentionSubjectType, id ids.UUID) *crmcontracts.AttentionSubject {
		return &crmcontracts.AttentionSubject{Type: kind, Id: openapi_types.UUID(id)}
	}
	for _, test := range []struct {
		name string
		item crmcontracts.WorklistItem
		want string
	}{
		{"a meeting outcome opens beside Home", crmcontracts.WorklistItem{Id: activity.String(), Source: crmcontracts.WorklistItemSourceMeetingOutcome, Subject: subject(crmcontracts.AttentionSubjectTypeActivity, activity)}, base + "/#/home?focus=meeting_outcome-" + activity.String()},
		{"a meeting opens beside Home", crmcontracts.WorklistItem{Id: activity.String(), Source: crmcontracts.WorklistItemSourceMeeting, Subject: subject(crmcontracts.AttentionSubjectTypeDeal, deal)}, base + "/#/home?focus=meeting-" + activity.String()},
		{"a task opens its own read", crmcontracts.WorklistItem{Id: activity.String(), Source: crmcontracts.WorklistItemSourceTask, Subject: subject(crmcontracts.AttentionSubjectTypeDeal, deal)}, base + "/#/home?task=" + activity.String()},
		{"a deal row opens the deal", crmcontracts.WorklistItem{Id: "row", Source: crmcontracts.WorklistItemSourceDealAtRisk, Subject: subject(crmcontracts.AttentionSubjectTypeDeal, deal)}, base + "/#/deals/" + deal.String()},
		{"a row without a record opens beside Home", crmcontracts.WorklistItem{Id: "row", Source: crmcontracts.WorklistItemSourceBounce}, base + "/#/home?focus=bounce-row"},
		{"an approval without a record opens the approval", crmcontracts.WorklistItem{Id: activity.String(), Source: crmcontracts.WorklistItemSourceApproval}, base + "/#/home?approval=" + activity.String()},
	} {
		var body emailview.Content
		body.Item(emailview.Item{Title: "Quickfix"})
		writeMailItemLink(&body, test.item, base, mailcopy.For("en"))
		if got := body.Blocks[len(body.Blocks)-1]; !got.ItemLink || got.ActionURL != test.want {
			t.Errorf("%s: link = %q, want %q", test.name, got.ActionURL, test.want)
		}
	}
}

func TestACompanyQuestionInMailAsksItsQuestionAndNamesTheSuggestion(t *testing.T) {
	reason := "Their website was read, but it does not name a company."
	item := crmcontracts.WorklistItem{
		Id: "teamtool.example", Source: crmcontracts.WorklistItemSourceDomainQuestion,
		Title: new("teamtool.example"), Detail: &reason,
		DomainContext: &crmcontracts.DomainQuestionContext{
			Contacts:         []crmcontracts.DomainQuestionContact{{Name: "Alex Example"}},
			ContactCount:     1,
			SuggestedCompany: &crmcontracts.DomainQuestionSuggestion{Name: "Example Agency GmbH"},
		},
	}
	got := mailWorkText(item, mailcopy.For("en"), nil)
	for _, want := range []string{"Which company does Alex Example work for?", reason, "Suggested company: Example Agency GmbH"} {
		if !strings.Contains(got, want) {
			t.Fatalf("mail lacks %q:\n%s", want, got)
		}
	}
	item.DomainContext = &crmcontracts.DomainQuestionContext{ContactCount: 1, HiddenSenders: true}
	got = mailWorkText(item, mailcopy.For("de"), nil)
	if !strings.Contains(got, "Zu welchem Unternehmen gehört teamtool.example?") || strings.Contains(got, "Vorgeschlagenes") {
		t.Fatalf("a question with a hidden sender must ask about the domain and suggest nothing:\n%s", got)
	}
}
