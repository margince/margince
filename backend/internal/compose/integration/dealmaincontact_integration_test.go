// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// seatAs seats a new contact owned by owner on deal in the given buying role.
func seatAs(t *testing.T, e *Env, deal ids.DealID, name string, owner ids.UUID, role string) ids.ContactID {
	t.Helper()
	contact := ids.From[ids.ContactKind](e.SeedContact(t, name, &owner))
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "deal_stakeholder", ContactID: &contact, DealID: &deal, Role: &role, Source: "manual",
	}); err != nil {
		t.Fatalf("seating %s: %v", name, err)
	}
	return contact
}

func readMainContact(t *testing.T, e *Env, ctx context.Context, deal ids.DealID) *crmcontracts.DealMainContact {
	t.Helper()
	read, err := e.Deals.GetDeal(ctx, deal, storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the deal: %v", err)
	}
	return read.MainContact
}

// A deal card names one stakeholder: the champion before the economic buyer,
// counting only the others still on the committee. A reader without the
// contact grant is told no name at all.
func TestADealNamesItsMainContactToItsReader(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	pipeline, open, _ := DealFixture(t, e)
	deal := ids.From[ids.DealKind](e.SeedDeal(t, "Committee", pipeline, open, &e.Rep1))
	seatAs(t, e, deal, "Erika Buyer", e.Rep1, "economic_buyer")
	champion := seatAs(t, e, deal, "Chris Champion", e.Rep2, "champion")
	seatAs(t, e, deal, "Other Team", e.Rep3, "influencer")
	yesterday := installationToday(t, e).AddDate(0, 0, -1)
	seatWithEnd(t, e, deal, "Left Yesterday", &yesterday)

	main := readMainContact(t, e, e.Admin(), deal)
	if main == nil || ids.UUID(main.ContactId) != champion.UUID || main.Name != "Chris Champion" {
		t.Fatalf("admin main contact = %+v, want Chris Champion", main)
	}
	if main.Role == nil || *main.Role != "champion" || main.Others != 2 {
		t.Errorf("admin main contact role %v others %d, want champion and 2 others", main.Role, main.Others)
	}

	grants := seededRoleGrants(t)[roleRep]
	delete(grants, "contact")
	noContacts := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{roleRep}, Objects: grants, RowScope: principal.RowScopeTeam,
	})
	if main := readMainContact(t, e, noContacts, deal); main != nil {
		t.Errorf("a reader without the contact grant is told %+v, want no main contact", main)
	}
}

