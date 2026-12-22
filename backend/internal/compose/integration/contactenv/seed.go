// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contactenv

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// UserIDPtr types an optional harness user id (Env keeps its fixture ids
// untyped so every module's suite can use them) for contacts's typed inputs.
func UserIDPtr(owner *ids.UUID) *ids.UserID {
	if owner == nil {
		return nil
	}
	id := ids.From[ids.UserKind](*owner)
	return &id
}

// SeedContact creates a contact owned by the given user (nil = ownerless),
// acting as admin.
func (e *Env) SeedContact(t *testing.T, name string, owner *ids.UUID) ids.UUID {
	t.Helper()
	p, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{FullName: name, OwnerID: UserIDPtr(owner), Source: provenance.RecordSourceManual})
	if err != nil {
		t.Fatalf("seeding %s: %v", name, err)
	}
	return ids.UUID(p.Id)
}

// SeedCompany creates a company owned by the given user, acting as admin.
func (e *Env) SeedCompany(t *testing.T, name string, owner *ids.UUID) ids.UUID {
	t.Helper()
	company, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{
		DisplayName: name, OwnerID: UserIDPtr(owner),
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(company.Id)
}
