// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contactlinks

// Relationship strength (B-E13.16, formulas-and-rules §4) over real
// rows: fixed seed + fixed clock → the spec's worked example exactly;
// leads contribute nothing (ADR-0008); the company roll-up is the max over
// current employees.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestRelationshipStrengthOverSeededRows(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	store := contacts.NewStore(e.DB())
	now := time.Date(2026, 6, 4, 12, 0, 0, 0, time.UTC)
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AdminPerms)

	contact := testworkspace.SeedIDRow(t, owner, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Warm Contact', 'manual', 'human:x')`)
	company := testworkspace.SeedIDRow(t, owner, `INSERT INTO company (id, display_name, source, captured_by) VALUES ($1, 'Warm GmbH', 'manual', 'human:x')`)
	if _, err := owner.Exec(context.Background(),
		`INSERT INTO relationship (kind, contact_id, company_id, source, captured_by) VALUES ('employment', $1, $2, 'manual', 'human:x')`, contact, company); err != nil {
		t.Fatal(err)
	}

	// The §4.1 worked example: 12 directed interactions inside 90 days
	// (7 inbound, 5 outbound), the most recent 5 days ago.
	for i := range 12 {
		direction := "inbound"
		if i >= 7 {
			direction = "outbound"
		}
		occurred := now.AddDate(0, 0, -(5 + i*3))
		activity := testworkspace.SeedIDRow(t, owner, fmt.Sprintf(
			`INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
			 VALUES ($1, 'email', 'touch', '%s', '%s', 'manual', 'human:x')`,
			occurred.Format(time.RFC3339), direction,
		))
		if _, err := owner.Exec(context.Background(),
			`INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`,
			activity, contact); err != nil {
			t.Fatal(err)
		}
		if direction == "inbound" {
			recordfixture.LinkActivitySender(t, owner, activity, contact)
		}
	}

	// A lead with its own linked activity: never an input (ADR-0008).
	lead := testworkspace.SeedIDRow(t, owner, `INSERT INTO lead (id, full_name, email, source, captured_by) VALUES ($1, 'Cold Lead', 'cold@lead.test', 'import', 'human:x')`)
	leadTouch := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by) VALUES ($1, 'email', 'lead touch', now(), 'inbound', 'manual', 'human:x')`)
	if _, err := owner.Exec(context.Background(),
		`INSERT INTO activity_link (activity_id, entity_type, lead_id) VALUES ($1, 'lead', $2)`,
		leadTouch, lead); err != nil {
		t.Fatal(err)
	}

	got, err := store.ContactStrength(ctx, ids.From[ids.ContactKind](contact), now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Strength != 47 || got.Bucket != "moderate" {
		t.Fatalf("worked example over real rows → %d (%s), want 47 (moderate)", got.Strength, got.Bucket)
	}
	if got.InteractionCount90d != 12 || got.Inbound90d != 7 || got.Outbound90d != 5 {
		t.Fatalf("inputs wrong: %+v", got)
	}
	if len(got.ContributingIDs) != 12 {
		t.Fatalf("contributing ids = %d, want the 12 qualifying touches", len(got.ContributingIDs))
	}
	for _, id := range got.ContributingIDs {
		if id.UUID == leadTouch {
			t.Fatal("a lead-linked activity leaked into the contact computation (ADR-0008)")
		}
	}

	// Determinism: the same seed + clock reproduces the same value.
	again, err := store.ContactStrength(ctx, ids.From[ids.ContactKind](contact), now)
	if err != nil {
		t.Fatal(err)
	}
	if again.Strength != got.Strength {
		t.Fatalf("same seed + clock → %d then %d", got.Strength, again.Strength)
	}

	// Company roll-up: max over current employees — here, the one contact.
	companyStrength, err := store.CompanyStrength(ctx, ids.From[ids.CompanyKind](company), now)
	if err != nil {
		t.Fatal(err)
	}
	if companyStrength.Strength != got.Strength {
		t.Fatalf("company roll-up → %d, want the max employee strength %d", companyStrength.Strength, got.Strength)
	}
}
