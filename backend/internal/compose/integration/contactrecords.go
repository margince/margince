// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func MergeContentPair(t *testing.T, e *Env, kind string) (ids.UUID, ids.UUID) {
	t.Helper()
	var records []ids.UUID
	for _, name := range []string{"Original record", "Surviving record"} {
		if kind == "contact" {
			record, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: name, Source: "manual"})
			if err != nil {
				t.Fatal(err)
			}
			records = append(records, ids.UUID(record.Id))
		} else {
			record, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{DisplayName: name, Source: "manual"})
			if err != nil {
				t.Fatal(err)
			}
			records = append(records, ids.UUID(record.Id))
		}
	}
	return records[0], records[1]
}

func SeedHistoricalLeadAtContactEmail(t *testing.T, e *Env, ctx context.Context, in contacts.CreateLeadInput, email string) ids.LeadID {
	t.Helper()
	in.Email = nil
	lead, _, err := e.Contacts.CreateLead(ctx, in)
	if err != nil {
		t.Fatalf("creating historical lead: %v", err)
	}
	id := ids.From[ids.LeadKind](ids.UUID(lead.Id))
	e.WsExec(t, `UPDATE lead SET email = lower($2) WHERE id = $1`, id, email)
	return id
}

func EmployedAt(t *testing.T, e *Env, company ids.UUID, name string) ids.UUID {
	t.Helper()
	contact := e.SeedContact(t, name, nil)
	contactID, companyID, primary := ids.From[ids.ContactKind](contact), ids.From[ids.CompanyKind](company), true
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &contactID, CompanyID: &companyID, IsCurrentPrimary: &primary,
	}); err != nil {
		t.Fatalf("employing %s: %v", name, err)
	}
	return contact
}

func SeedLinkedContact(t *testing.T, e *Env, email string) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(), `
			INSERT INTO contact (id, full_name, source, captured_by, visibility)
			VALUES ($1, 'Test Contact', 'gmail', 'connector:gmail', 'workspace')`, id); err != nil {
			return err
		}
		_, err := tx.Exec(context.Background(), `
			INSERT INTO contact_email (contact_id, email, source, captured_by)
			VALUES ($1, $2, 'gmail', 'connector:gmail')`, id, email)
		return err
	}); err != nil {
		t.Fatalf("seeding a contact: %v", err)
	}
	return id
}
