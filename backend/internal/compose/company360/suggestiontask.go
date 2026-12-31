// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

import (
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// PrepareTasks runs after quoted words are withheld, because a task follows only
// a message this reader may open.
func PrepareTasks(companyID ids.CompanyID, found []companiesapi.Company360Suggestion) {
	for i := range found {
		found[i].Task = suggestionTask(companyID, found[i])
	}
}

func suggestionTask(companyID ids.CompanyID, from companiesapi.Company360Suggestion) *commonapi.CreateTaskRequest {
	if from.Action != nil && from.Action.Task != nil {
		prepared := *from.Action.Task
		return &prepared
	}
	if from.Title == nil || strings.TrimSpace(*from.Title) == "" {
		return nil
	}
	body := taskBody(strings.TrimSpace(*from.Title), commonapi.CreateTaskRequestLinksEntityTypeCompany, companyID.UUID)
	body.TaskType = new(suggestedWork(from))
	linkNamedRecords(&body, from)
	fromModel := from.WrittenBy != nil && *from.WrittenBy == commonapi.WrittenByModel
	if fromModel || from.Kind == suggestNoReply {
		body.SourceActivityId = citedMessage(from.Evidence)
	}
	if fromModel && body.SourceActivityId == nil {
		// The title says what the message said, and without its source the task
		// would show that to everyone who can read the company.
		return nil
	}
	return &body
}

func suggestedWork(from companiesapi.Company360Suggestion) commonapi.TaskType {
	switch from.Kind {
	case suggestNoReply:
		return commonapi.TaskTypeReachOut
	case companiesapi.Company360SuggestionKindQuestionUnanswered:
		return commonapi.TaskTypeReply
	case suggestStalledDeal, suggestConflict:
		return commonapi.TaskTypeReview
	}
	if from.Action != nil && from.Action.Kind == companiesapi.Company360SuggestionActionKindDraftReply {
		return commonapi.TaskTypeReply
	}
	return commonapi.TaskTypeDo
}

// A cited message with neither name nor quote is one this reader may not open.
func citedMessage(evidence []commonapi.CompanyBriefEvidence) *openapi_types.UUID {
	for _, cited := range evidence {
		if cited.EntityType == commonapi.CompanyBriefEvidenceEntityTypeActivity && (cited.Name != nil || cited.Quote != nil) {
			return new(cited.EntityId)
		}
	}
	return nil
}

func linkNamedRecords(body *commonapi.CreateTaskRequest, from companiesapi.Company360Suggestion) {
	if from.SubjectType != nil && from.SubjectId != nil {
		linkRecord(body, string(*from.SubjectType), *from.SubjectId)
	}
	for _, cited := range from.Evidence {
		linkRecord(body, string(cited.EntityType), cited.EntityId)
	}
}

func linkRecord(body *commonapi.CreateTaskRequest, entityType string, id openapi_types.UUID) {
	kind := commonapi.CreateTaskRequestLinksEntityType(entityType)
	if kind != commonapi.CreateTaskRequestLinksEntityTypeContact && kind != commonapi.CreateTaskRequestLinksEntityTypeDeal {
		return
	}
	links := *body.Links
	for _, linked := range links {
		if linked.EntityType == kind && linked.EntityId == id {
			return
		}
	}
	next := links[0]
	next.EntityType, next.EntityId = kind, id
	*body.Links = append(links, next)
}
