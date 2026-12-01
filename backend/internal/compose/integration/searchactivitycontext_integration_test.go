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
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const followUpTitle = "Follow up with the new lead"

// followUpDay is noon UTC three days back, where a date-only activity is
// stored. A writer never refuses it as a day to come.
func followUpDay(t *testing.T) time.Time {
	t.Helper()
	now := clocktest.Now(t)
	return time.Date(now.Year(), now.Month(), now.Day()-3, 12, 0, 0, 0, time.UTC)
}

// logFollowUp logs a dated task under followUpTitle, filed on links, as admin.
func logFollowUp(t *testing.T, e *Env, day time.Time, links ...activities.ActivityLinkInput) ids.UUID {
	t.Helper()
	return logFollowUpAs(t, e, day, activities.LogActivityInput{Kind: "task", Links: links})
}

// logFollowUpAs logs in under followUpTitle on day, as admin.
func logFollowUpAs(t *testing.T, e *Env, day time.Time, in activities.LogActivityInput) ids.UUID {
	t.Helper()
	subject := followUpTitle
	in.Subject, in.OccurredAt, in.OccurredPrecision, in.Source = &subject, &day, "day", "manual"
	logged, _, err := e.Activities.LogActivity(e.Admin(), in)
	if err != nil {
		t.Fatalf("logging the %s: %v", in.Kind, err)
	}
	return ids.UUID(logged.Id)
}

func link(entityType string, id ids.UUID) activities.ActivityLinkInput {
	return activities.ActivityLinkInput{EntityType: entityType, EntityID: id}
}

// followUpContexts searches the title as reader and keys each activity hit's
// context by id.
func followUpContexts(reader context.Context, t *testing.T, e *Env) map[ids.UUID]*crmcontracts.SearchHitActivity {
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
	day := followUpDay(t)
	pipeline, open, _ := DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt Automotive GmbH", &e.Rep1)
	contact := e.SeedContact(t, "Jonas Brandt", &e.Rep1)
	deal := e.SeedDeal(t, "Brandt fleet renewal", pipeline, open, &e.Rep1)
	onAccount := logFollowUp(t, e, day, link(objContact, contact), link(objCompany, company))
	onDeal := logFollowUp(t, e, day, link(objCompany, company), link(objDeal, deal))

	found := followUpContexts(contextReader(e, objContact, objCompany, objDeal), t, e)

	account := found[onAccount]
	if account == nil {
		t.Fatalf("the task on the account carried no context: %+v", found)
	}
	if account.Kind != "task" || !account.OccurredAt.Equal(day) ||
		account.OccurredPrecision != crmcontracts.OccurredPrecisionOccurredPrecisionDay {
		t.Errorf("context = %s %v %s, want a task on %v by its day", account.Kind, account.OccurredAt,
			account.OccurredPrecision, day)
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
	day := followUpDay(t)
	pipeline, open, _ := DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt Automotive GmbH", &e.Rep1)
	deal := e.SeedDeal(t, "Brandt secret tender", pipeline, open, &e.Rep1)
	onDeal := logFollowUp(t, e, day, link(objDeal, deal), link(objCompany, company))
	private := e.SeedCompany(t, "Brandt private holding", &e.Rep3)
	contact := e.SeedContact(t, "Jonas Brandt", &e.Rep1)
	onPrivate := logFollowUp(t, e, day, link(objCompany, private), link(objContact, contact))
	e.MakeCapturePrivate(t, objCompany, private, e.Rep3)

	found := followUpContexts(contextReader(e, objContact, objCompany), t, e)
	if _, ok := found[onDeal]; !ok {
		t.Fatalf("the reader did not find the task on its own company: %+v", found)
	}
	if got := linkedName(found[onDeal]); got != "Brandt Automotive GmbH" {
		t.Errorf("a seat with no deal grant was shown %q, want the company and never the deal", got)
	}
	if got := linkedName(found[onPrivate]); got != "Jonas Brandt" {
		t.Errorf("a seat outside a private company was shown %q, want the contact", got)
	}

	if all := followUpContexts(contextReader(e, objContact, objCompany, objDeal), t, e); linkedName(all[onDeal]) != "Brandt secret tender" {
		t.Fatalf("a seat with the deal grant was shown %+v, so the refusal above proves nothing", all[onDeal])
	}
	for id, found := range followUpContexts(contextReader(e), t, e) {
		if found != nil && found.Linked != nil {
			t.Errorf("a seat that may read no record was shown %+v on %s", *found.Linked, id)
		}
	}
}

// A task carries its stored due time and whether it is done. A task with no due
// date carries no due time, and other kinds carry neither.
func TestATaskHitCarriesItsDueDayAndWhetherItIsDone(t *testing.T) {
	e := Setup(t)
	day := followUpDay(t)
	company := e.SeedCompany(t, "Brandt Automotive GmbH", &e.Rep1)
	on := []activities.ActivityLinkInput{link(objCompany, company)}
	due := day.AddDate(0, 0, 8).Add(4 * time.Hour)
	open := logFollowUpAs(t, e, day, activities.LogActivityInput{Kind: "task", DueAt: &due, DueHasTime: true, Links: on})
	done := logFollowUpAs(t, e, day, activities.LogActivityInput{Kind: "task", DueAt: &due, Links: on})
	if _, err := e.Activities.UpdateActivity(e.Admin(), ids.From[ids.ActivityKind](done), activities.UpdateActivityInput{IsDone: new(true)}); err != nil {
		t.Fatalf("completing the task: %v", err)
	}
	undated := logFollowUp(t, e, day, on...)
	note := logFollowUpAs(t, e, day, activities.LogActivityInput{Kind: "note", Links: on})

	found := followUpContexts(contextReader(e, objCompany), t, e)

	stored, err := e.Activities.GetActivity(e.Admin(), ids.From[ids.ActivityKind](open), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the open task: %v", err)
	}
	if got := found[open]; got == nil || got.DueAt == nil || stored.DueAt == nil || !got.DueAt.Equal(*stored.DueAt) ||
		got.DueHasTime == nil || !*got.DueHasTime || got.IsDone == nil || *got.IsDone {
		t.Errorf("the open task carried %+v, want its stored due time %v, a time of day and not done", got, stored.DueAt)
	}
	if got := found[done]; got == nil || got.IsDone == nil || !*got.IsDone || got.DueAt == nil {
		t.Errorf("the done task carried %+v, want done with its due date", got)
	}
	if got := found[undated]; got == nil || got.DueAt != nil || got.DueHasTime != nil || got.IsDone == nil || *got.IsDone {
		t.Errorf("the undated task carried %+v, want no due date and not done", got)
	}
	if got := found[note]; got == nil || got.DueAt != nil || got.DueHasTime != nil || got.IsDone != nil {
		t.Errorf("the note carried %+v, want no task fields", got)
	}
}

// A date-only due day chosen in one zone travels with that zone, so a reader
// elsewhere can draw the day that was chosen.
func TestATaskHitCarriesTheZoneItsDueDayWasChosenIn(t *testing.T) {
	e := Setup(t)
	day := followUpDay(t)
	company := e.SeedCompany(t, "Brandt Automotive GmbH", &e.Rep1)
	chosen := crmcontracts.IntentTime{
		WallClock: day.AddDate(0, 0, 8).Format("2006-01-02") + "T23:59:59", Timezone: "Europe/Berlin",
	}
	task := logFollowUpAs(t, e, day, activities.LogActivityInput{
		Kind: "task", DueIntent: &chosen, Links: []activities.ActivityLinkInput{link(objCompany, company)},
	})

	got := followUpContexts(contextReader(e, objCompany), t, e)[task]

	stored, err := e.Activities.GetActivity(e.Admin(), ids.From[ids.ActivityKind](task), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the task: %v", err)
	}
	if got == nil || got.DueIntent == nil || stored.DueIntent == nil || *got.DueIntent != *stored.DueIntent {
		t.Fatalf("the task carried %+v, want the intent its record holds, %+v", got, stored.DueIntent)
	}
	if got.DueAt == nil || stored.DueAt == nil || !got.DueAt.Equal(*stored.DueAt) {
		t.Errorf("the task is due %v, want its record's %v", got.DueAt, stored.DueAt)
	}
}
