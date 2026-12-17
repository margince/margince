// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package recordfixture

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const objContact = "contact"

// DealFixture provisions the workspace with the seeded default pipeline
// and returns the pipeline plus the open + won stage ids.
func DealFixture(t *testing.T, e *Env) (pipeline ids.PipelineID, open, won ids.StageID) {
	t.Helper()
	return PipelineStages(e.Admin(), t, e.Deals)
}

// PipelineStages uses the caller's authority when a test reads the pipeline as a representative.
func PipelineStages(admin context.Context, t *testing.T, store *deals.Store) (pipeline ids.PipelineID, open, won ids.StageID) {
	t.Helper()
	if err := store.SeedDefaults(admin); err != nil {
		t.Fatal(err)
	}
	p, err := store.DefaultPipeline(admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range *p.Stages {
		switch st.Semantic {
		case "open":
			if open.IsZero() {
				open = ids.From[ids.StageKind](ids.UUID(st.Id))
			}
		case "won":
			won = ids.From[ids.StageKind](ids.UUID(st.Id))
		}
	}
	return ids.From[ids.PipelineKind](ids.UUID(p.Id)), open, won
}

// stakeholderTouchedAt is the instant SeedStakeholder's emails carry, three
// days before the 2026-06-04T12:00Z clock the consuming suites pin.
var stakeholderTouchedAt = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

// SeedStakeholder creates a contact, ties them to the deal as a
// deal_stakeholder, and gives them one email in each named direction at
// stakeholderTouchedAt.
func SeedStakeholder(t *testing.T, e *Env, owner *pgx.Conn, deal ids.UUID, directions ...string) ids.UUID {
	t.Helper()
	contact := testworkspace.SeedIDRow(t, owner, `INSERT INTO contact (id, full_name, source, captured_by)
		VALUES ($1, 'Stakeholder', 'manual', 'human:x')`)
	if _, err := owner.Exec(context.Background(),
		`INSERT INTO relationship (kind, contact_id, deal_id, source, captured_by)
		 VALUES ('deal_stakeholder', $1, $2, 'manual', 'human:x')`, contact, deal); err != nil {
		t.Fatal(err)
	}
	for _, direction := range directions {
		// Readers see both timestamps. Neither should vary with the wall clock.
		touch := ids.NewV7()
		if _, err := owner.Exec(context.Background(), `INSERT INTO activity
			(id, kind, subject, occurred_at, created_at, direction, source, captured_by)
			VALUES ($1, 'email', 'touch', $2, $2, $3, 'manual', 'human:x')`,
			touch, stakeholderTouchedAt, direction); err != nil {
			t.Fatalf("seeding %q touch: %v", direction, err)
		}
		LinkActivity(t, owner, touch, objContact, contact)
		if direction == "inbound" {
			// Strength counts an inbound touch only when the contact wrote it.
			LinkActivitySender(t, owner, touch, contact)
		}
	}
	return contact
}

// LinkActivity attaches an activity to a contact or deal through the
// polymorphic link table.
func LinkActivity(t *testing.T, owner *pgx.Conn, activity ids.UUID, entityType string, entity ids.UUID) {
	t.Helper()
	column := "deal_id"
	switch entityType {
	case objContact:
		column = "contact_id"
	case "company":
		column = "company_id"
	}
	if _, err := owner.Exec(context.Background(),
		`INSERT INTO activity_link (activity_id, entity_type, `+column+`) VALUES ($1, $2, $3)`,
		activity, entityType, entity); err != nil {
		t.Fatal(err)
	}
}

// LinkActivitySender names who sent an activity. LinkActivity only says the
// activity concerns somebody. relstrength.SenderSQL reads this row for "they
// wrote last" answers, and a thread linked to everybody says nothing about its
// author.
func LinkActivitySender(t *testing.T, owner *pgx.Conn, activity, contact ids.UUID) {
	t.Helper()
	if _, err := owner.Exec(context.Background(),
		`INSERT INTO activity_participant (activity_id, contact_id, role) VALUES ($1, $2, 'from')`,
		activity, contact); err != nil {
		t.Fatal(err)
	}
}

// SeedRow reserves the first two arguments for the ID and workspace.
// Pass fixture times after them so the database clock cannot change the result.
func SeedRow(t *testing.T, owner *pgx.Conn, sql string, ws ids.UUID, args ...any) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	params := append([]any{id, ws}, args...)
	if _, err := owner.Exec(context.Background(), sql, params...); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	return id
}

// LinkToCompany attaches an activity directly to an account (LinkActivity above
// covers only the contact and deal columns).
func LinkToCompany(t *testing.T, e *Env, activity, company ids.UUID) {
	t.Helper()
	e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, company_id)
		VALUES ($1, 'company', $2)`, activity, company)
}

// AccountMailDirectedAt distinguishes who wrote the message for last-touch assertions.
func AccountMailDirectedAt(t *testing.T, owner *pgx.Conn, ws ids.UUID, subject, direction string, at time.Time) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	if _, err := owner.Exec(context.Background(), `INSERT INTO activity
		(id, kind, direction, subject, occurred_at, created_at, source, captured_by)
		VALUES ($1, 'email', $2, $3, $4, $4, 'manual', 'human:x')`,
		id, direction, subject, at); err != nil {
		t.Fatalf("seeding %q: %v", subject, err)
	}
	return id
}

// WonByImport explains why a seeded win has no signed agreement in this database.
func WonByImport() *string {
	reason := "imported"
	return &reason
}
