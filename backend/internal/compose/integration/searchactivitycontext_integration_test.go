// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// An activity hit says its kind, its day and one record it is filed on. Two
// tasks with one title then read as two tasks.

import (
	"context"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const followUpTitle = "Follow up with the new lead"

var followUpDay = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// logFollowUp logs a dated task under followUpTitle, filed on links, as admin.
func logFollowUp(t *testing.T, e *Env, links ...activities.ActivityLinkInput) ids.UUID {
	t.Helper()
	subject := followUpTitle
	logged, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, OccurredAt: &followUpDay, OccurredPrecision: "day",
		Source: "manual", Links: links,
	})
	if err != nil {
		t.Fatalf("logging the task: %v", err)
	}
	return ids.UUID(logged.Id)
}

func link(entityType string, id ids.UUID) activities.ActivityLinkInput {
	return activities.ActivityLinkInput{EntityType: entityType, EntityID: id}
}

// followUpContexts searches the title as reader and keys each activity hit's
// context by id.
func followUpContexts(t *testing.T, e *Env, reader context.Context) map[ids.UUID]*crmcontracts.SearchHitActivity {
	t.Helper()
	page, err := search.NewStore(e.DB()).Search(reader, search.Input{Query: "follow", Types: []string{"activity"}})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	found := map[ids.UUID]*crmcontracts.SearchHitActivity{}
	for _, hit := range page.Hits {
		found[hit.ID] = hit.Activity
	}
	return found
}

// contextReader reads activities and every record type a task can be filed on,
// within its own team's rows.
func contextReader(e *Env, objects ...string) context.Context {
	grants := map[string]principal.ObjectGrant{"activity": {Read: true}}
	for _, object := range objects {
		grants[object] = principal.ObjectGrant{Read: true}
	}
	return e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{"rep"}, Objects: grants, RowScope: principal.RowScopeTeam,
	})
}

func linkedName(found *crmcontracts.SearchHitActivity) string {
	if found == nil || found.Linked == nil {
		return ""
	}
	return found.Linked.Name
}

func TestAnActivityHitSaysItsKindDayAndRecord(t *testing.T) {
	e := Setup(t)
	pipeline, open, _ := DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt Automotive GmbH", &e.Rep1)
	contact := e.SeedContact(t, "Jonas Brandt", &e.Rep1)
	deal := e.SeedDeal(t, "Brandt fleet renewal", pipeline, open, &e.Rep1)
	onAccount := logFollowUp(t, e, link(objContact, contact), link(objCompany, company))
	onDeal := logFollowUp(t, e, link(objCompany, company), link(objDeal, deal))

	found := followUpContexts(t, e, contextReader(e, objContact, objCompany, objDeal))

	account := found[onAccount]
	if account == nil {
		t.Fatalf("the task on the account carried no context: %+v", found)
	}
	if account.Kind != "task" || !account.OccurredAt.Equal(followUpDay) ||
		account.OccurredPrecision != crmcontracts.OccurredPrecisionOccurredPrecisionDay {
		t.Errorf("context = %s %v %s, want a task on %v by its day", account.Kind, account.OccurredAt,
			account.OccurredPrecision, followUpDay)
	}
	if account.Linked == nil || account.Linked.EntityType != "company" || ids.UUID(account.Linked.Id) != company ||
		account.Linked.Name != "Brandt Automotive GmbH" {
		t.Errorf("the task filed on a contact and its company named %+v, want the company", account.Linked)
	}
	if got := linkedName(found[onDeal]); got != "Brandt fleet renewal" {
		t.Errorf("the task filed on a company and its deal named %q, want the deal", got)
	}
}

// A record the reader may not see is passed over for the next one. A deal is
// hidden from a seat with no deal grant, a capture-private company from all
// but its owner.
func TestAnActivityHitNeverNamesARecordTheReaderMayNotSee(t *testing.T) {
	e := Setup(t)
	pipeline, open, _ := DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt Automotive GmbH", &e.Rep1)
	deal := e.SeedDeal(t, "Brandt secret tender", pipeline, open, &e.Rep1)
	onDeal := logFollowUp(t, e, link(objDeal, deal), link(objCompany, company))
	private := e.SeedCompany(t, "Brandt private holding", &e.Rep3)
	contact := e.SeedContact(t, "Jonas Brandt", &e.Rep1)
	onPrivate := logFollowUp(t, e, link(objCompany, private), link(objContact, contact))
	e.MakeCapturePrivate(t, objCompany, private, e.Rep3)

	found := followUpContexts(t, e, contextReader(e, objContact, objCompany))
	if _, ok := found[onDeal]; !ok {
		t.Fatalf("the reader did not find the task on its own company: %+v", found)
	}
	if got := linkedName(found[onDeal]); got != "Brandt Automotive GmbH" {
		t.Errorf("a seat with no deal grant was shown %q, want the company and never the deal", got)
	}
	if got := linkedName(found[onPrivate]); got != "Jonas Brandt" {
		t.Errorf("a seat outside a private company was shown %q, want the contact", got)
	}

	if all := followUpContexts(t, e, contextReader(e, objContact, objCompany, objDeal)); linkedName(all[onDeal]) != "Brandt secret tender" {
		t.Fatalf("a seat with the deal grant was shown %+v, so the refusal above proves nothing", all[onDeal])
	}
	for id, found := range followUpContexts(t, e, contextReader(e)) {
		if found != nil && found.Linked != nil {
			t.Errorf("a seat that may read no record was shown %+v on %s", *found.Linked, id)
		}
	}
}
