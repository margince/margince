// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"maps"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type pipelineDeal struct {
	amount   int64
	currency string
}

func seedPipelineCompany(t *testing.T, e *Env, pipeline ids.PipelineID, open ids.StageID, name string, seeds ...pipelineDeal) ids.UUID {
	t.Helper()
	company := e.SeedCompany(t, name, nil)
	for _, d := range seeds {
		if _, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
			Name: "Deal", AmountMinor: new(d.amount), Currency: new(d.currency),
			PipelineID: pipeline, StageID: open, CompanyID: new(companyIDOf(company)), Source: "manual",
		}); err != nil {
			t.Fatal(err)
		}
	}
	return company
}

func listedCompany(t *testing.T, e *Env, ctx context.Context, id ids.UUID) crmcontracts.Company {
	t.Helper()
	page, _, err := e.Contacts.ListCompanies(ctx, contacts.ListCompaniesInput{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range page {
		if ids.UUID(c.Id) == id {
			return c
		}
	}
	t.Fatalf("company %s missing from the page", id)
	return crmcontracts.Company{}
}

func TestACompanyRowCarriesTheSumTheCompanyPageShows(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	pipeline, open := pipelineFixtureFor(e.Admin(), t, e.Deals)
	complete := seedPipelineCompany(t, e, pipeline, open, "Complete Pipeline", pipelineDeal{75_000, "EUR"}, pipelineDeal{125_000, "EUR"})
	short := seedPipelineCompany(t, e, pipeline, open, "Short Pipeline", pipelineDeal{75_000, "EUR"}, pipelineDeal{5_000_000, "JPY"})
	unpriced := seedPipelineCompany(t, e, pipeline, open, "Unpriced Pipeline", pipelineDeal{5_000_000, "JPY"})
	empty := seedPipelineCompany(t, e, pipeline, open, "Empty Pipeline")

	for _, tc := range []struct {
		name        string
		id          ids.UUID
		wantMinor   *int64
		wantPartial bool
	}{
		{"complete", complete, new(int64(200_000)), false},
		{"short", short, new(int64(75_000)), true},
		{"unpriced", unpriced, nil, true},
		{"empty", empty, new(int64(0)), false},
	} {
		row := listedCompany(t, e, e.Admin(), tc.id)
		if row.OpenPipelinePartial == nil || *row.OpenPipelinePartial != tc.wantPartial {
			t.Errorf("%s: partial = %v, want %t", tc.name, row.OpenPipelinePartial, tc.wantPartial)
		}
		if (row.OpenPipelineMinorBase == nil) != (tc.wantMinor == nil) || (tc.wantMinor != nil && *row.OpenPipelineMinorBase != *tc.wantMinor) {
			t.Errorf("%s: open pipeline = %v, want %v", tc.name, row.OpenPipelineMinorBase, tc.wantMinor)
		}
		page, err := e.Contacts.GetCompany(e.Admin(), companyIDOf(tc.id), storekit.LiveOnly)
		if err != nil {
			t.Fatal(err)
		}
		figure := computedFieldByKey(*page.ComputedFields, "open_pipeline")
		if (figure.ValueMinor == nil) != (row.OpenPipelineMinorBase == nil) || (figure.ValueMinor != nil && *figure.ValueMinor != *row.OpenPipelineMinorBase) {
			t.Errorf("%s: the list says %v, the company page says %v", tc.name, row.OpenPipelineMinorBase, figure.ValueMinor)
		}
	}
}

func TestACompanyRowCarriesNoPipelineValueWithoutTheGrantsOrWithAMaskedAmount(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	pipeline, open := pipelineFixtureFor(e.Admin(), t, e.Deals)
	company := seedPipelineCompany(t, e, pipeline, open, "Guarded Pipeline", pipelineDeal{75_000, "EUR"})

	granted := rollupCompanyReadPerms(principal.RowScopeOwn)
	granted.Objects["computed_field"] = principal.ObjectGrant{Read: true}
	if row := listedCompany(t, e, e.As(e.Rep1, nil, granted), company); row.OpenPipelineMinorBase == nil || *row.OpenPipelineMinorBase != 75_000 {
		t.Fatalf("a reader with both grants sees %v, want 75000", row.OpenPipelineMinorBase)
	}

	noDeals := rollupCompanyReadPerms(principal.RowScopeOwn)
	noDeals.Objects = maps.Clone(noDeals.Objects)
	delete(noDeals.Objects, "deal")
	noDeals.Objects["computed_field"] = principal.ObjectGrant{Read: true}
	masked := rollupCompanyReadPerms(principal.RowScopeOwn)
	masked.Objects["computed_field"] = principal.ObjectGrant{Read: true}
	masked.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskAlways}}

	for name, perms := range map[string]principal.Permissions{
		"without deal:read":           noDeals,
		"without computed_field:read": rollupCompanyReadPerms(principal.RowScopeOwn),
		"with the amount masked":      masked,
	} {
		row := listedCompany(t, e, e.As(e.Rep1, nil, perms), company)
		if row.OpenPipelineMinorBase != nil || row.OpenPipelinePartial != nil {
			t.Errorf("%s: the row carries a pipeline value %v partial %v", name, row.OpenPipelineMinorBase, row.OpenPipelinePartial)
		}
	}
}
