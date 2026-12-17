// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package contactmoments tests the contact page against promises and their evidence.
package contactmoments

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// PageAsOf is the contact page service reading as of now, so emails dated
// relative to the task's own timestamps have all been sent.
func PageAsOf(e *integration.Env, now time.Time) *contact360.Service {
	return contact360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects,
		consent.NewStore(database.ForInstallation(e.Pool)),
		comms.NewStore(database.ForInstallation(e.Pool), time.Now, activities.NewStore(database.ForInstallation(e.Pool))),
		ai.NewFeedbackStore(database.ForInstallation(e.Pool)), func() time.Time { return now })
}

// MomentOf requires the page to expose its suggested next step to this reader.
func MomentOf(as context.Context, t *testing.T, svc *contact360.Service, contactID ids.ContactID) crmcontracts.ContactMoment {
	t.Helper()
	page, err := svc.Assemble(as, contactID)
	if err != nil || page.Moment == nil {
		t.Fatalf("assembling contact360: %v (moment %v)", err, page.Moment)
	}
	return *page.Moment
}

// LogEmailFor writes one email linked to the contact through the activity
// writer. attested is the provider's filing of it as sent by us.
func LogEmailFor(as context.Context, t *testing.T, e *integration.Env, contact ids.UUID, address, direction string, attested bool, occurred time.Time) ids.UUID {
	t.Helper()
	subject := "Invoice payment instructions"
	row, _, err := e.Activities.LogActivity(as, activities.LogActivityInput{
		Kind: "email", Subject: &subject, SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, "")},
		Direction: &direction, OccurredAt: &occurred, Source: "manual",
		CounterpartyEmail: address, CounterpartyOutboundAttested: attested,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatalf("logging a %s email: %v", direction, err)
	}
	return ids.UUID(row.Id)
}

// ReadTask reads the task back through the activity store.
func ReadTask(t *testing.T, e *integration.Env, task ids.UUID) crmcontracts.Activity {
	t.Helper()
	row, err := e.Activities.GetActivity(e.Admin(), ids.From[ids.ActivityKind](task), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the task back: %v", err)
	}
	return row
}
