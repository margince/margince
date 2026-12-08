// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package initiativeenrolment_test

import (
	"context"
	"maps"
	"testing"

	"github.com/margince/margince/backend/internal/modules/initiatives"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A role that masks the deal's company, or may not read companies, gets no
// company on an initiative's deal members. It sees no name and no count.
func TestAnInitiativeMemberHidesTheCompanyTheDealReadMasks(t *testing.T) {
	t.Parallel()
	w := seedManufacturingDeals(t)
	draft, err := w.store.Create(w.manager(), initiatives.Definition{Name: "Portal push", Objective: "qualified_opportunities_created", Deadline: clocktest.Now(t).UTC().AddDate(0, 3, 0)})
	if err != nil {
		t.Fatalf("defining the initiative: %v", err)
	}
	id := ids.UUID(draft.Id)
	if _, err := w.store.ReplaceMembers(w.manager(), id, refs("deal", w.portal), nil); err != nil {
		t.Fatalf("picking the deal: %v", err)
	}
	bounded := managerGrants
	bounded.RowScope = principal.RowScopeOwn
	masked := bounded
	masked.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "company_id", Condition: principal.MaskAlways}}
	noCompany := managerGrants
	noCompany.Objects = maps.Clone(managerGrants.Objects)
	delete(noCompany.Objects, "company")

	for _, tc := range []struct {
		name      string
		ctx       context.Context
		companies int
	}{
		{"unmasked", w.e.As(w.e.Rep1, []ids.UUID{w.e.Team1}, bounded), 1},
		{"masked", w.e.As(w.e.Rep1, []ids.UUID{w.e.Team1}, masked), 0},
		{"no company read", w.e.As(w.e.Rep1, []ids.UUID{w.e.Team1}, noCompany), 0},
	} {
		members, err := w.store.Members(tc.ctx, id, nil)
		if err != nil {
			t.Fatalf("%s: reading members: %v", tc.name, err)
		}
		if len(members.Data) != 1 {
			t.Fatalf("%s: members %+v, want the one picked deal", tc.name, members.Data)
		}
		if members.Companies != tc.companies || (members.Data[0].CompanyLabel != nil) != (tc.companies == 1) {
			t.Errorf("%s: %d companies, company label %v; want %d companies", tc.name, members.Companies, members.Data[0].CompanyLabel, tc.companies)
		}
	}
}

// A deal member's base value answers to the currency mask as well as the
// amount's. Beside the amount the deal read leaves visible, the base value
// gives the rate away, and the rate the masked currency.
func TestAnInitiativeMemberHidesTheBaseValueOfAMaskedCurrency(t *testing.T) {
	t.Parallel()
	w := seedManufacturingDeals(t)
	w.e.WsExec(t, `UPDATE deal SET amount_minor_base = 9200 WHERE id = $1`, w.portal)
	draft, err := w.store.Create(w.manager(), initiatives.Definition{Name: "Portal push", Objective: "qualified_opportunities_created", Deadline: clocktest.Now(t).UTC().AddDate(0, 3, 0)})
	if err != nil {
		t.Fatalf("defining the initiative: %v", err)
	}
	id := ids.UUID(draft.Id)
	if _, err := w.store.ReplaceMembers(w.manager(), id, refs("deal", w.portal), nil); err != nil {
		t.Fatalf("picking the deal: %v", err)
	}
	maskedOn := func(field string) principal.Permissions {
		grants := managerGrants
		grants.RowScope = principal.RowScopeOwn
		if field != "" {
			grants.FieldMasks = []principal.FieldMask{{Object: "deal", Field: field, Condition: principal.MaskAlways}}
		}
		return grants
	}
	for _, tc := range []struct {
		field string
		shown bool
	}{{"", true}, {"currency", false}, {"amount_minor", false}} {
		members, err := w.store.Members(w.e.As(w.e.Rep1, []ids.UUID{w.e.Team1}, maskedOn(tc.field)), id, nil)
		if err != nil {
			t.Fatalf("mask on %q: reading members: %v", tc.field, err)
		}
		if len(members.Data) != 1 {
			t.Fatalf("mask on %q: members %+v, want the one picked deal", tc.field, members.Data)
		}
		if shown := members.Data[0].AmountMinorBase != nil; shown != tc.shown {
			t.Errorf("mask on %q: base value shown %v, want %v", tc.field, shown, tc.shown)
		}
	}
}
