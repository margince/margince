// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// One task list, two pages. A rep opens the same two promises from the
// contact and from the account, and they must be in the same order: a list
// that reorders itself depending on which record you came in through teaches
// the reader that neither order means anything.

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func TestBothPagesRankTwoPromisesTheSameWay(t *testing.T) {
	e := Setup(t)
	contact := e.SeedContact(t, "Beide Kunde", nil)
	company := employContactAtNewAccount(t, e, contact)
	due := time.Now().Add(24 * time.Hour).Truncate(time.Microsecond)

	// Both due the same day, so only the tie-break separates them. The one
	// filed FIRST has waited longest and leads on both pages.
	older := taskDueAt(t, e, contact, "Send the signed contract", due, time.Now().Add(-48*time.Hour))
	taskDueAt(t, e, contact, "Book the workshop room", due, time.Now().Add(-2*time.Hour))

	contactSvc := contact360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects,
		consent.NewStore(e.DB()),
		comms.NewStore(e.DB(), time.Now, activities.NewStore(e.DB())),
		ai.NewFeedbackStore(e.DB()), time.Now)
	companySvc := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects,
		approvals.NewService(e.DB()), time.Now)

	contactPage, err := contactSvc.Assemble(e.Admin(), ids.From[ids.ContactKind](contact))
	if err != nil {
		t.Fatalf("assembling the contact: %v", err)
	}
	companyPage, err := companySvc.Assemble(e.Admin(), ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assembling the account: %v", err)
	}
	if contactPage.NextSteps == nil || len(contactPage.NextSteps.Data) != 2 {
		t.Fatalf("the contact carries %v tasks, want the two just written", contactPage.NextSteps)
	}
	if companyPage.NextSteps == nil || len(companyPage.NextSteps.Data) != 2 {
		t.Fatalf("the account carries %v tasks, want the two just written", companyPage.NextSteps)
	}

	if got := contactPage.NextSteps.Data[0].Id; ids.UUID(got) != older {
		t.Errorf("the contact leads with %v, want the promise filed first %v", got, older)
	}
	if got := companyPage.NextSteps.Data[0].ActivityId; ids.UUID(got) != older {
		t.Errorf("the account leads with %v, want the same promise the contact leads with (%v) — "+
			"two lists of one task set that disagree teach the reader that neither order means anything",
			got, older)
	}
	// Both pages name the same kind of work for one task. Otherwise one task
	// reads as two kinds of work.
	contactType, companyType := contactPage.NextSteps.Data[0].TaskType, companyPage.NextSteps.Data[0].TaskType
	if contactType == nil || companyType == nil || *contactType != *companyType {
		t.Errorf("the account reads the task as %v and the contact as %v, want one type on both", companyType, contactType)
	}
}

// employContactAtNewAccount gives a contact an employer, so the account's any-link task read
// reaches the tasks filed against them.
func employContactAtNewAccount(t *testing.T, e *Env, contact ids.UUID) ids.UUID {
	t.Helper()
	company := e.SeedCompany(t, "Kunde GmbH", nil)
	companyID := ids.From[ids.CompanyKind](company)
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: new(ids.From[ids.ContactKind](contact)), CompanyID: &companyID, Source: provenance.RecordSourceManual,
	}); err != nil {
		t.Fatalf("employing the contact at the account: %v", err)
	}
	return company
}

// taskDueAt writes one open task through the real writer, filed against a
// contact, with both dates the ordering reads.
func taskDueAt(t *testing.T, e *Env, contact ids.UUID, subject string, due, occurred time.Time) ids.UUID {
	t.Helper()
	row, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, OccurredAt: &occurred, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: objContact, EntityID: contact}},
	})
	if err != nil {
		t.Fatalf("logging task %q: %v", subject, err)
	}
	return ids.UUID(row.Id)
}
