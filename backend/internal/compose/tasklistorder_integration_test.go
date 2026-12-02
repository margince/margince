// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// Seeds the root package's task tests share: an account that employs a
// contact, and an open task filed against that contact.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// seedEmployerOf gives a contact an employer, so the account's any-link task
// read reaches the tasks filed against them.
func seedEmployerOf(t *testing.T, e *integration.Env, contact ids.UUID, name string) ids.UUID {
	t.Helper()
	companyID := ids.NewV7()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(), `
			INSERT INTO company (id, owner_id, display_name, name_source, source, captured_by)
			VALUES ($1, $2, $3, 'domain', 'connector:gmail', 'connector:gmail')`,
			companyID, e.Rep1, name); err != nil {
			return err
		}
		// An employment is a relationship row, which is the arm the account's
		// task read walks (activities.CompanyLinkedActivityExists).
		_, err := tx.Exec(context.Background(), `
			INSERT INTO relationship (id, kind, contact_id, company_id, is_current_primary, source, captured_by)
			VALUES ($1, 'employment', $2, $3, true, 'connector:gmail', 'connector:gmail')`,
			ids.NewV7(), contact, companyID)
		return err
	}); err != nil {
		t.Fatalf("seeding an employer: %v", err)
	}
	return companyID
}

// logTaskDueAt writes one open task through the real writer, filed against a
// contact, with both dates the ordering reads.
func logTaskDueAt(t *testing.T, e *integration.Env, contact ids.UUID, subject string, due, occurred time.Time) ids.UUID {
	t.Helper()
	row, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, OccurredAt: &occurred, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatalf("logging task %q: %v", subject, err)
	}
	return ids.UUID(row.Id)
}
