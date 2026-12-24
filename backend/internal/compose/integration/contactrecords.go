// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// MergeContentPair creates a source and survivor of the same record kind.
func MergeContentPair(t *testing.T, e *Env, kind string) (ids.UUID, ids.UUID) {
	t.Helper()
	var records []ids.UUID
	for _, name := range []string{"Original record", "Surviving record"} {
		if kind == objContact {
			record, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: name, Source: provenance.RecordSourceManual})
			if err != nil {
				t.Fatal(err)
			}
			records = append(records, ids.UUID(record.Id))
		} else {
			record, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{DisplayName: name, Source: provenance.RecordSourceManual})
			if err != nil {
				t.Fatal(err)
			}
			records = append(records, ids.UUID(record.Id))
		}
	}
	return records[0], records[1]
}

// SeedHistoricalLeadAtContactEmail recreates an address collision that new lead creation prevents.
func SeedHistoricalLeadAtContactEmail(ctx context.Context, t *testing.T, e *Env, in contacts.CreateLeadInput, email string) ids.LeadID {
	t.Helper()
	in.Email = nil
	lead, _, err := e.Contacts.CreateLead(ctx, in)
	if err != nil {
		t.Fatalf("creating historical lead: %v", err)
	}
	id := ids.From[ids.LeadKind](ids.UUID(lead.Id))
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE lead SET email = lower(@email), email_domain_folded = @domain WHERE id = @id`,
			pgx.StrictNamedArgs{"id": id, "email": email, "domain": owndomain.StoredOfAddress(email)})
		return err
	}); err != nil {
		t.Fatalf("restoring the historical lead address: %v", err)
	}
	return id
}

// EmployedAt gives a contact a primary employer so account activity includes their messages.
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

// SeedLinkedContact creates a workspace-visible contact that captured mail can match by address.
func SeedLinkedContact(t *testing.T, e *Env, email string) ids.UUID {
	t.Helper()
	const source = "gmail"
	contact, err := e.Contacts.CreateContact(e.ConnectorOwnerCtx(e.AdminUser, source), contacts.CreateContactInput{
		FullName: "Test Contact", Source: source,
		Emails: []contacts.ContactEmailInput{{Email: email, EmailType: string(contactsapi.ContactEmailInputEmailTypeWork), IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("seeding a contact: %v", err)
	}
	return ids.UUID(contact.Id)
}
