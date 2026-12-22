// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contact360_test

// The Next card on a company and on a contact headlines only the reader's own
// work. Open work that falls to colleagues is one line naming who holds it.

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// ownWork is an account and its contact, both owned by Priya (Rep1). Sam
// (Rep2) is a colleague who may read both.
type ownWork struct {
	e         *recordfixture.Env
	company   ids.CompanyID
	contact   ids.ContactID
	now       time.Time
	accounts  *company360.Service
	pages     *contact360.Service
	priya     context.Context
	sam       context.Context
	samsAgent context.Context
}

func setupOwnWork(t *testing.T) ownWork {
	t.Helper()
	e := recordfixture.Setup(t)
	e.WsExec(t, `UPDATE app_user SET display_name = 'Priya Raman' WHERE id = $1`, e.Rep1)
	contact := ids.From[ids.ContactKind](e.SeedContact(t, "Frau Adler", &e.Rep1))
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Kunde GmbH", &e.Rep1))
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &contact, CompanyID: &company, IsCurrentPrimary: new(true), Source: "manual",
	}); err != nil {
		t.Fatalf("employing the contact: %v", err)
	}
	now := clocktest.Now(t)
	return ownWork{
		e: e, company: company, contact: contact, now: now,
		accounts:  accountPageAsOf(e, now),
		pages:     contactPageAsOf(e, now),
		priya:     e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AdminPerms),
		sam:       e.As(e.Rep2, []ids.UUID{e.Team1}, testworkspace.AdminPerms),
		samsAgent: e.AgentFor(t, e.Rep2, []ids.UUID{e.Team1}, testworkspace.AdminPerms),
	}
}

// task files a task on the contact, held by holder and due daysLate days ago.
func (f ownWork) task(t *testing.T, subject string, holder ids.UUID, daysLate int) ids.UUID {
	t.Helper()
	due := f.now.AddDate(0, 0, -daysLate)
	task, _, err := f.e.Activities.LogActivity(f.e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, "")},
		Source: "manual", AssigneeID: new(ids.From[ids.UserKind](holder)), DueAt: &due,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.contact.UUID}},
	})
	if err != nil {
		t.Fatalf("filing the task %q: %v", subject, err)
	}
	return ids.UUID(task.Id)
}

// cards reads the Next card of both pages as one reader.
func (f ownWork) cards(reader context.Context, t *testing.T) map[string]crmcontracts.ContactMoment {
	t.Helper()
	account, err := f.accounts.Assemble(reader, f.company)
	if err != nil || account.Moment == nil {
		t.Fatalf("assembling the company page: %v (moment %v)", err, account.Moment)
	}
	return map[string]crmcontracts.ContactMoment{
		"company": *account.Moment,
		"contact": contactMoment(reader, t, f.pages, f.contact),
	}
}

func cardCites(moment crmcontracts.ContactMoment, id ids.UUID) bool {
	for _, evidence := range moment.Evidence {
		if evidence.Id != nil && ids.UUID(*evidence.Id) == id {
			return true
		}
	}
	return false
}

// headlinesOwn fails unless every card the reader gets is a promise card
// citing the given record.
func (f ownWork) headlinesOwn(reader context.Context, t *testing.T, who string, cited ids.UUID) {
	t.Helper()
	for page, card := range f.cards(reader, t) {
		if card.Rule == crmcontracts.ContactMomentRuleNothingNeeded || !cardCites(card, cited) {
			t.Errorf("%s's %s card does not headline their promise %s: %+v", who, page, cited, card)
		}
	}
}

// opening is where a card's action leads: a surface and the record it opens.
type opening struct {
	surface crmcontracts.ContactMomentDestinationSurface
	record  ids.UUID
}

// taskLists is each page opening its own task list.
func (f ownWork) taskLists() map[string]opening {
	return map[string]opening{
		"company": {crmcontracts.ContactMomentDestinationSurfaceTaskList, f.company.UUID},
		"contact": {crmcontracts.ContactMomentDestinationSurfaceTaskList, f.contact.UUID},
	}
}

// saysColleaguesOwe fails unless every card the reader gets is the quiet card
// with the given line and an action opening that page's task list.
func (f ownWork) saysColleaguesOwe(reader context.Context, t *testing.T, line string) {
	t.Helper()
	f.saysColleaguesOweOpening(reader, t, line, f.taskLists())
}

// saysColleaguesOweOpening is saysColleaguesOwe with the place each page's
// action leads.
func (f ownWork) saysColleaguesOweOpening(reader context.Context, t *testing.T, line string, opens map[string]opening) {
	t.Helper()
	for page, card := range f.cards(reader, t) {
		to, want := card.RecommendedAction.Destination, opens[page]
		if card.Rule != crmcontracts.ContactMomentRuleNothingNeeded || card.Headline != line {
			t.Errorf("the %s card = %q (%s), want the quiet card saying %q", page, card.Headline, card.Rule, line)
		}
		if to == nil || to.Surface != want.surface || to.EntityId == nil || ids.UUID(*to.EntityId) != want.record {
			t.Errorf("the %s card action = %+v, want %s of %s", page, card.RecommendedAction, want.surface, want.record)
		}
	}
}

func TestAColleaguesLateTaskIsOneLineOnTheReadersCard(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	late := f.task(t, "Send the revised quote", f.e.Rep1, 1)

	f.headlinesOwn(f.priya, t, "Priya", late)
	f.saysColleaguesOwe(f.sam, t, "Priya Raman has 1 open task here")

	f.task(t, "Book the site visit", f.e.AdminUser, 2)
	f.saysColleaguesOwe(f.sam, t, "2 colleagues have 2 open tasks here")
}

// A task nobody holds falls to the record's owner. Automatic work leaves such a
// task. The writer gives a human's task a holder, so the test clears it.
func TestAnUnheldTaskFallsToTheRecordOwner(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	unheld := f.task(t, "Call back about the invoice", f.e.Rep2, 1)
	f.e.WsExec(t, `UPDATE activity SET assignee_id = NULL WHERE id = $1`, unheld)

	f.headlinesOwn(f.priya, t, "Priya", unheld)
	f.saysColleaguesOwe(f.sam, t, "Priya Raman has 1 open task here")
}

// A promise read out of a conversation that nobody took over is the record
// owner's. Taking one over files a task held by the taker, which the task
// cases above cover.
func TestAnUntakenPromiseIsTheRecordOwners(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	subject, body := "Questions about the offer", "Send the signed contract by Friday"
	message, _, err := f.e.Activities.LogActivity(f.e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: &subject, Body: &body, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.contact.UUID}},
	})
	if err != nil {
		t.Fatalf("logging the message the promise was made in: %v", err)
	}
	due := f.now.Add(time.Hour)
	f.e.RecordClaim(f.e.Admin(), t, contacts.ClaimInput{
		ContactID: f.contact, Kind: "commitment_ours", Body: body, ActivityID: ids.UUID(message.Id),
		Quote: body, DueAt: &due, Source: "manual",
	})

	for page, card := range f.cards(f.priya, t) {
		if card.Rule != crmcontracts.ContactMomentRuleOpenPromise {
			t.Errorf("the owner's %s card does not headline the untaken promise: %+v", page, card)
		}
	}
	// The company's Tasks tab lists no commitment, so its line opens the contact.
	opens := f.taskLists()
	opens["company"] = opening{crmcontracts.ContactMomentDestinationSurfaceRecord, f.contact.UUID}
	f.saysColleaguesOweOpening(f.sam, t, "Priya Raman has 1 open task here", opens)
}

// The reader's own promise leads even when a colleague's slipped more recently,
// and an agent acting for the reader is given the same card.
func TestTheReadersOwnPromiseLeadsOverAColleaguesLaterSlip(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.task(t, "Send the revised quote", f.e.Rep1, 1)
	sams := f.task(t, "Confirm the delivery date", f.e.Rep2, 5)

	f.headlinesOwn(f.sam, t, "Sam", sams)
	f.headlinesOwn(f.samsAgent, t, "Sam's agent", sams)
}

// A promise filed as a colleague's task stays theirs when the task sorts past
// the next_steps cap. It does not fall back to the record's owner.
func TestAPromiseTaskPastTheCapFallsToItsAssignee(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	for range 30 {
		f.task(t, "Prepare the site visit", f.e.AdminUser, 3)
	}
	subject, body := "Floor plan", "Send the floor plan"
	message, _, err := f.e.Activities.LogActivity(f.e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: &subject, Body: &body, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.contact.UUID}},
	})
	if err != nil {
		t.Fatalf("logging the message the promise was made in: %v", err)
	}
	due := f.now.AddDate(0, 0, 2)
	claim := f.e.RecordClaim(f.e.Admin(), t, contacts.ClaimInput{
		ContactID: f.contact, Kind: "commitment_ours", Body: body, ActivityID: ids.UUID(message.Id),
		Quote: body, DueAt: &due, Source: "manual",
	})
	samsTask := f.task(t, body, f.e.Rep2, -2)
	f.e.LinkClaimTask(f.e.Admin(), t, ids.UUID(claim.Id), samsTask)

	page, err := f.pages.Assemble(f.sam, f.contact)
	if err != nil || page.Moment == nil {
		t.Fatalf("assembling Sam's page: %v (moment %v)", err, page.Moment)
	}
	if page.NextSteps == nil || !page.NextSteps.Page.HasMore {
		t.Fatal("the fixture did not fill next_steps past its cap, so it proves nothing about a task beyond it")
	}
	for _, task := range page.NextSteps.Data {
		if ids.UUID(task.Id) == samsTask {
			t.Fatal("Sam's task is on the capped page, so the fixture does not put it past the cap")
		}
	}
	if card := *page.Moment; card.Rule != crmcontracts.ContactMomentRuleOpenPromise || !cardCites(card, ids.UUID(message.Id)) {
		t.Errorf("Sam's card does not headline the promise his task holds: %+v", card)
	}

	owners := contactMoment(f.priya, t, f.pages, f.contact)
	if owners.Rule != crmcontracts.ContactMomentRuleNothingNeeded || cardCites(owners, ids.UUID(message.Id)) {
		t.Errorf("the owner's card headlines Sam's promise as her own: %+v", owners)
	}
	if want := "2 colleagues have 26 open tasks here"; owners.Headline != want {
		t.Errorf("the owner's card = %q, want %q", owners.Headline, want)
	}
}
