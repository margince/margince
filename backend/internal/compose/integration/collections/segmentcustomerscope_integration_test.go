// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package collections

// A deal or lead filter on a company attribute answers only for companies the
// reader may open. A capture-private company is one the filter cannot find.
// A reader whose role masks the deal's company reference learns nothing through it.

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	collectionsmod "github.com/margince/margince/backend/internal/modules/collections"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (f fixture) industryList(t *testing.T, industry string) ids.ListID {
	t.Helper()
	list, err := f.lists.CreateList(f.ctx, collectionsmod.CreateListInput{
		Name: "customers in " + industry, EntityType: "deal", ListType: "dynamic",
		Definition: map[string]any{"field": "company_industry", "op": "eq", "value": industry},
	})
	if err != nil {
		t.Fatalf("create list: %v", err)
	}
	return list.ID
}

func TestADealFilterOnCompanyIndustryDoesNotFindACapturePrivateCompany(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	pipeline, open, _ := integration.DealFixture(t, f.e)
	pharma := "pharma_biotech"

	visible := f.dealForCustomer(t, "Open account", pipeline, open, new(f.customerCompany(t, "Open Pharma", &pharma)))
	own := f.customerCompany(t, "Own Private Pharma", &pharma)
	ownDeal := f.dealForCustomer(t, "Own private account", pipeline, open, &own)
	f.e.MakeCapturePrivate(t, "company", own.UUID, f.e.Rep1)
	colleagues := f.customerCompany(t, "Quiet Pharma", &pharma)
	f.dealForCustomer(t, "Colleague's private account", pipeline, open, &colleagues)
	f.e.MakeCapturePrivate(t, "company", colleagues.UUID, f.e.Rep3)
	list := f.industryList(t, pharma)

	reader := f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, integration.AccountRepPerms)
	rows, _, err := f.lists.ListMembers(reader, list, 50, "")
	if err != nil {
		t.Fatalf("list members as the reader: %v", err)
	}
	got := make(map[ids.UUID]bool, len(rows))
	for _, row := range rows {
		got[row.EntityID] = true
	}
	if len(got) != 2 || !got[visible] || !got[ownDeal] {
		t.Errorf("reader's members = %v, want the open company's deal and their own private one, not the colleague's", got)
	}
}

func TestADealFilterOnCompanyIndustryIsWithheldFromAReaderWhoseRoleMasksTheDealsCompany(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	pipeline, open, _ := integration.DealFixture(t, f.e)
	pharma := "pharma_biotech"
	f.dealForCustomer(t, "Open account", pipeline, open, new(f.customerCompany(t, "Open Pharma", &pharma)))
	list := f.industryList(t, pharma)

	perms := integration.AccountRepPerms
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "company_id", Condition: principal.MaskAlways}}
	rows, _, err := f.lists.ListMembers(f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, perms), list, 50, "")
	if err != nil {
		t.Fatalf("list members as the masked reader: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("masked reader's members = %v, want none: the deal read withholds the company", rows)
	}
	if got := memberIDs(t, f, list); len(got) != 1 {
		t.Errorf("the unmasked reader's members = %v, want the one deal", got)
	}
}

func TestANegatedCompanyFilterDoesNotAnswerForACapturePrivateCompany(t *testing.T) {
	t.Parallel()
	f := setupFixture(t)
	pipeline, open, _ := integration.DealFixture(t, f.e)
	pharma, software := "pharma_biotech", "software"

	visible := f.dealForCustomer(t, "Open account", pipeline, open, new(f.customerCompany(t, "Open Pharma", &pharma)))
	colleagues := f.customerCompany(t, "Quiet Pharma", &pharma)
	f.dealForCustomer(t, "Colleague's private account", pipeline, open, &colleagues)
	f.e.MakeCapturePrivate(t, "company", colleagues.UUID, f.e.Rep3)
	f.dealForCustomer(t, "No company", pipeline, open, nil)

	reader := f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, integration.AccountRepPerms)
	for name, want := range map[string]int{"is not software": 2, "has no industry": 1} {
		definition := map[string]any{"field": "company_industry", "op": "neq", "value": software}
		if name == "has no industry" {
			definition = map[string]any{"field": "company_industry", "op": "exists", "value": false}
		}
		list, err := f.lists.CreateList(f.ctx, collectionsmod.CreateListInput{
			Name: name, EntityType: "deal", ListType: "dynamic", Definition: definition,
		})
		if err != nil {
			t.Fatalf("create list %q: %v", name, err)
		}
		rows, _, err := f.lists.ListMembers(reader, list.ID, 50, "")
		if err != nil {
			t.Fatalf("list members of %q: %v", name, err)
		}
		got := make(map[ids.UUID]bool, len(rows))
		for _, row := range rows {
			got[row.EntityID] = true
		}
		if name == "is not software" && !got[visible] {
			t.Errorf("%q members = %v, want the deal on the open company", name, got)
		}
		if len(rows) != want {
			t.Errorf("%q members = %v, want %d: the colleague's private company's deal is left out", name, got, want)
		}
	}
}
