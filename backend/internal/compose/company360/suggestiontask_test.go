// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func taskLinks(t *testing.T, task *commonapi.CreateTaskRequest) map[string]ids.UUID {
	t.Helper()
	if task == nil || task.Links == nil {
		t.Fatalf("no prepared task with links: %+v", task)
	}
	out := map[string]ids.UUID{}
	for _, link := range *task.Links {
		if _, twice := out[string(link.EntityType)]; twice {
			t.Errorf("the task links two %s records: %+v", link.EntityType, *task.Links)
		}
		out[string(link.EntityType)] = ids.UUID(link.EntityId)
	}
	return out
}

func readFinding(kind companiesapi.Company360SuggestionKind, message ids.UUID, quote *string) companiesapi.Company360Suggestion {
	return companiesapi.Company360Suggestion{
		Kind: kind, Title: new("Answer the budget question"), WrittenBy: new(commonapi.WrittenByModel),
		Evidence: []commonapi.CompanyBriefEvidence{{
			EntityType: commonapi.CompanyBriefEvidenceEntityTypeActivity, EntityId: openapi_types.UUID(message), Quote: quote,
		}},
	}
}

func TestAnUnansweredMessageBecomesAReachOutThatFollowsIt(t *testing.T) {
	company := testCompanyID(t)
	newest := sentAgo(10, commonapi.ActivityDirectionOutbound)
	newest.Subject = "Quotation"
	found := []companiesapi.Company360Suggestion{*englishSuggestions.staleThread(company, suggestNow, time.UTC, newest)}
	PrepareTasks(company, found)

	task := found[0].Task
	if links := taskLinks(t, task); links["company"] != company.UUID || len(links) != 1 {
		t.Errorf("links = %v, want the company alone", links)
	}
	if task.Subject != *found[0].Title {
		t.Errorf("subject %q, want the title %q", task.Subject, *found[0].Title)
	}
	if task.TaskType == nil || *task.TaskType != commonapi.TaskTypeReachOut {
		t.Errorf("task_type = %v, want reach_out", task.TaskType)
	}
	if task.SourceActivityId == nil || ids.UUID(*task.SourceActivityId) != newest.ID {
		t.Errorf("source_activity_id = %v, want the unanswered message", task.SourceActivityId)
	}
	if task.DueAt != nil {
		t.Errorf("due_at = %v, want none: the date is the evidence's, never a deadline", task.DueAt)
	}
}

func TestAStalledDealBecomesAReviewOnTheDealAndTheCompany(t *testing.T) {
	company, deal := testCompanyID(t), ids.NewV7()
	found := englishSuggestions.stalledDealSuggestions([]stalledDeal{{ID: deal, Name: "Renewal"}})
	PrepareTasks(company, found)

	if links := taskLinks(t, found[0].Task); links["company"] != company.UUID || links["deal"] != deal || len(links) != 2 {
		t.Errorf("links = %v, want the company and the deal", links)
	}
	if got := found[0].Task.TaskType; got == nil || *got != commonapi.TaskTypeReview {
		t.Errorf("task_type = %v, want review", got)
	}
}

func TestAnAddTaskActionAndTheSuggestionCarryOneBody(t *testing.T) {
	company := testCompanyID(t)
	found := []companiesapi.Company360Suggestion{*noNextStepSuggestion(company, suggestionInputs{
		open: pipeline{OpenCount: 1, OpenDigest: "d", Open: []openDeal{{ID: ids.NewV7(), Name: "Renewal"}}},
	})}
	PrepareTasks(company, found)

	if got, want := taskLinks(t, found[0].Task), taskLinks(t, found[0].Action.Task); len(got) != 1 || got["deal"] != want["deal"] {
		t.Errorf("the suggestion's task links %v and the action's %v", got, want)
	}
	if found[0].Task.Subject != found[0].Action.Task.Subject {
		t.Errorf("two subjects: %q and %q", found[0].Task.Subject, found[0].Action.Task.Subject)
	}
}

func TestAReadFindingWithNoActionStillBecomesATask(t *testing.T) {
	company, message := testCompanyID(t), ids.NewV7()
	question := readFinding(companiesapi.Company360SuggestionKindQuestionUnanswered, message, new("What does it cost?"))
	risk := readFinding(companiesapi.Company360SuggestionKindRiskRaised, message, new("The budget is cut."))
	answerable := readFinding(companiesapi.Company360SuggestionKindRiskRaised, message, new("The budget is cut."))
	answerable.Action = NewSuggestionAction(companiesapi.Company360SuggestionActionKindDraftReply)
	found := []companiesapi.Company360Suggestion{question, risk, answerable}
	PrepareTasks(company, found)

	for i, want := range []commonapi.TaskType{commonapi.TaskTypeReply, commonapi.TaskTypeDo, commonapi.TaskTypeReply} {
		task := found[i].Task
		if taskLinks(t, task)["company"] != company.UUID {
			t.Errorf("finding %d is not filed on the company: %+v", i, task.Links)
		}
		if task.TaskType == nil || *task.TaskType != want {
			t.Errorf("finding %d is a %v task, want %s", i, task.TaskType, want)
		}
		if task.SourceActivityId == nil || ids.UUID(*task.SourceActivityId) != message {
			t.Errorf("finding %d follows %v, want the cited message", i, task.SourceActivityId)
		}
	}
}

func TestAReadFindingWhoseMessageIsClosedToTheReaderPreparesNoTask(t *testing.T) {
	found := []companiesapi.Company360Suggestion{
		readFinding(companiesapi.Company360SuggestionKindRiskRaised, ids.NewV7(), nil),
		{Kind: suggestConflict},
	}
	PrepareTasks(testCompanyID(t), found)
	if found[0].Task != nil {
		t.Errorf("a finding about a closed message prepared %+v", found[0].Task)
	}
	if found[1].Task != nil {
		t.Errorf("a suggestion with no title prepared %+v", found[1].Task)
	}
}
