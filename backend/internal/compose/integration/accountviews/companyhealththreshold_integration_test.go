// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package accountviews

// The company page's single-threaded verdict follows the threshold an admin
// publishes for Account coverage, the rule the deal page reads too.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestTheCompanyPageFollowsThePublishedThreadingThreshold(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	employAtAccount(t, e, f)
	companyID := ids.From[ids.CompanyKind](f.Company)
	// A meeting already held with a second contact gives the account two active contacts.
	held, subject := viewfixture.FixedNow.AddDate(0, 0, -6), "Kick-off"
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "meeting", MeetingStatus: new("booked"), Subject: &subject, OccurredAt: &held,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.Contact}, {EntityType: "contact", EntityID: f.Attendee}},
	}); err != nil {
		t.Fatalf("log the held meeting: %v", err)
	}
	health := func() *companiesapi.Company360Health {
		t.Helper()
		page, err := viewfixture.Company(&e.Env, approvals.NewService(e.DB())).AssembleScoped(e.Admin(), companyID, company360.AssembleOptions{})
		if err != nil || page.Health == nil || page.Health.ActiveContacts == nil || page.Health.SingleThreaded == nil {
			t.Fatalf("assembling the company page: %v, health %+v", err, page.Health)
		}
		return page.Health
	}
	if got := health(); *got.ActiveContacts != 2 || *got.SingleThreaded {
		t.Fatalf("at the default threshold of one, %d active contacts read single-threaded %v, want 2 and false",
			*got.ActiveContacts, *got.SingleThreaded)
	}
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO reporting_framework_revision (revision, definition, effective_at, created_by)
			VALUES (1, '{"template":"sales","qualification":[],"capture_contexts":[],"reason":"test","account_coverage":{"max_engaged_seats":2}}', now(), $1)`, e.AdminUser)
		if err != nil {
			return err
		}
		_, err = tx.Exec(context.Background(), `INSERT INTO reporting_framework (revision, version) VALUES (1, 1)`)
		return err
	}); err != nil {
		t.Fatalf("publishing a threshold of two: %v", err)
	}
	if got := health(); !*got.SingleThreaded {
		t.Fatalf("at a threshold of two, %d active contacts read single-threaded false, want true", *got.ActiveContacts)
	}
}
