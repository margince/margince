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
