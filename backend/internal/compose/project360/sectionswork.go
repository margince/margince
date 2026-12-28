// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package project360

// The work-shaped sections: contracts, documents, the open commitments, the
// timeline, the filing coverage and the header roll-ups.

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// entityTypeProject is the vocabulary word the activities module files a
// project under, spelled from the datasource kind so the two cannot drift.
var entityTypeProject = string(datasource.RecordProject)

func (a *assembly) readContracts() error {
	limit := sectionLimit
	section, err := a.svc.contracts.ListProjectContractsTx(a.ctx, a.tx, a.projectID, &limit)
	if err != nil {
		return err
	}
	a.out.Contracts = &section
	return nil
}

// readDocuments lists the project's own uploads and the files of the
// activities filed under it. Its gate is the project grant, which the anchor
// read already held, so the section has no omission case. Each activity file
// is gated on its own activity.
func (a *assembly) readDocuments() error {
	limit := sectionLimit
	rows, page, err := a.svc.activities.ListAttachmentsTx(a.ctx, a.tx, entityTypeProject, a.projectID.UUID, nil, &limit)
	if err != nil {
		return err
	}
	a.out.Documents = &struct {
		Data []commonapi.Attachment `json:"data"`
		Page commonapi.PageInfo     `json:"page"`
	}{Data: rows, Page: pageInfo(page)}
	return nil
}

// readCommitments is the open-task sweep narrowed to the project, in the
// order a reviewer works it: soonest due first, undated last.
func (a *assembly) readCommitments() error {
	tasks, truncated, err := a.svc.activities.ListOpenTasksTx(a.ctx, a.tx, activities.ListOpenTasksInput{
		AsOf:       a.now,
		EntityType: &entityTypeProject, EntityID: &a.projectID.UUID, Limit: sectionLimit,
		ExcludeSystemMinted: a.reading.ExcludeSystemMinted,
	})
	if err != nil {
		return err
	}
	a.tasks = tasks
	data := make([]projectsapi.Project360Commitment, 0, len(tasks))
	for _, t := range tasks {
		item := projectsapi.Project360Commitment{
			ActivityId: openapi_types.UUID(t.ID),
			Subject:    t.Subject,
			DueAt:      t.DueAt,
			DueHasTime: t.DueHasTime,
			DueIntent:  t.DueIntent,
			AssigneeId: uuidPtr(t.AssigneeID),
			Overdue:    t.Overdue,
			Version:    t.Version,
		}
		if t.AssigneeID != nil {
			name := t.AssigneeName
			item.AssigneeName = &name
		}
		data = append(data, item)
	}
	a.out.Commitments = &struct {
		Data []projectsapi.Project360Commitment `json:"data"`
		Page commonapi.PageInfo                 `json:"page"`
	}{Data: data, Page: commonapi.PageInfo{HasMore: truncated}}
	return nil
}

// readTimeline reads the first page of the project's timeline through the
// activities module's own list, so the section and GET /activities can never
// disagree about ordering or row scope.
func (a *assembly) readTimeline() error {
	limit := sectionLimit
	rows, page, err := activities.ListActivitiesTx(a.ctx, a.tx, activities.ListActivitiesInput{
		EntityType: &entityTypeProject, EntityID: &a.projectID.UUID, Limit: &limit,
		AsOf: &a.now, Columns: a.cats.activity, CollapseSeatCopies: true,
	})
	if err != nil {
		return err
	}
	a.out.Activities = &commonapi.ActivityListResponse{Data: rows, Page: pageInfo(page)}
	return nil
}

func (a *assembly) readCoverage() error {
	facts, err := a.activityFacts()
	if err != nil {
		return err
	}
	a.out.Coverage = &projectsapi.Project360Coverage{
		Attributed:         facts.Attributed,
		UnattributedNearby: facts.UnattributedNearby,
	}
	return nil
}

// readRollups needs both the deal and the activity grant: the header shows
// money beside work, and a header with one half withheld would read as a
// project with no deals or with no work.
func (a *assembly) readRollups() error {
	totals, err := a.svc.deals.ProjectDealTotalsTx(a.ctx, a.tx, a.projectID)
	if err != nil {
		return err
	}
	facts, err := a.activityFacts()
	if err != nil {
		return err
	}
	open, won := totals.OpenMinor, totals.WonMinor
	openCurrency, wonCurrency := totals.Currency, totals.Currency
	a.out.Rollups = &projectsapi.Project360Rollups{
		OpenDealValue:         commonapi.Money{AmountMinor: open, Currency: &openCurrency},
		WonDealValue:          commonapi.Money{AmountMinor: won, Currency: &wonCurrency},
		OpenDealsUnpriced:     &totals.OpenUnpriced,
		WonDealsUnpriced:      &totals.WonUnpriced,
		OpenCommitments:       facts.OpenCommitments,
		LastActivityAt:        facts.LastActivityAt,
		LastActivityPrecision: facts.LastActivityPrecision,
		ActivityCount:         facts.Attributed,
	}
	return nil
}

func uuidPtr(id *ids.UUID) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	v := openapi_types.UUID(*id)
	return &v
}
