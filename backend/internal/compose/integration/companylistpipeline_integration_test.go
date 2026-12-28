// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"maps"
	"testing"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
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

func listedCompany(ctx context.Context, t *testing.T, e *Env, id ids.UUID) companiesapi.Company {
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
	return companiesapi.Company{}
}

// wireKeys is the keys the row has once marshalled, which is what a client receives.
func wireKeys(t *testing.T, row companiesapi.Company) map[string]any {
	t.Helper()
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	return wire
}

func TestACompanyRowCarriesTheSumTheCompanyPageShows(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	pipeline, open := PipelineFixtureFor(e.Admin(), t, e.Deals)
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
		row := listedCompany(e.Admin(), t, e, tc.id)
		if row.OpenPipelinePartial == nil || *row.OpenPipelinePartial != tc.wantPartial {
			t.Errorf("%s: partial = %v, want %t", tc.name, row.OpenPipelinePartial, tc.wantPartial)
		}
		if (row.OpenPipelineMinorBase == nil) != (tc.wantMinor == nil) || (tc.wantMinor != nil && *row.OpenPipelineMinorBase != *tc.wantMinor) {
			t.Errorf("%s: open pipeline = %v, want %v", tc.name, row.OpenPipelineMinorBase, tc.wantMinor)
		}
		wire := wireKeys(t, row)
		if _, sent := wire["open_pipeline_minor_base"]; sent != (tc.wantMinor != nil) {
			t.Errorf("%s: open_pipeline_minor_base on the wire = %t, want %t", tc.name, sent, tc.wantMinor != nil)
		}
		if wire["open_pipeline_partial"] != tc.wantPartial {
			t.Errorf("%s: open_pipeline_partial on the wire = %v, want %t", tc.name, wire["open_pipeline_partial"], tc.wantPartial)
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
	pipeline, open := PipelineFixtureFor(e.Admin(), t, e.Deals)
	company := seedPipelineCompany(t, e, pipeline, open, "Guarded Pipeline", pipelineDeal{75_000, "EUR"})

	granted := rollupCompanyReadPerms(principal.RowScopeOwn)
	granted.Objects["computed_field"] = principal.ObjectGrant{Read: true}
	if row := listedCompany(e.As(e.Rep1, nil, granted), t, e, company); row.OpenPipelineMinorBase == nil || *row.OpenPipelineMinorBase != 75_000 {
		t.Fatalf("a reader with both grants sees %v, want 75000", row.OpenPipelineMinorBase)
	}

	noDeals := rollupCompanyReadPerms(principal.RowScopeOwn)
	noDeals.Objects = maps.Clone(noDeals.Objects)
	delete(noDeals.Objects, "deal")
	noDeals.Objects["computed_field"] = principal.ObjectGrant{Read: true}
	masked := rollupCompanyReadPerms(principal.RowScopeOwn)
	masked.Objects["computed_field"] = principal.ObjectGrant{Read: true}
	masked.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskAlways}}

	currencyMasked := rollupCompanyReadPerms(principal.RowScopeOwn)
	currencyMasked.Objects["computed_field"] = principal.ObjectGrant{Read: true}
	currencyMasked.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "currency", Condition: principal.MaskAlways}}

	for name, perms := range map[string]principal.Permissions{
		"with the currency masked":    currencyMasked,
		"without deal:read":           noDeals,
		"without computed_field:read": rollupCompanyReadPerms(principal.RowScopeOwn),
		"with the amount masked":      masked,
	} {
		row := listedCompany(e.As(e.Rep1, nil, perms), t, e, company)
		if row.OpenPipelineMinorBase != nil || row.OpenPipelinePartial != nil {
			t.Errorf("%s: the row carries a pipeline value %v partial %v", name, row.OpenPipelineMinorBase, row.OpenPipelinePartial)
		}
		wire := wireKeys(t, row)
		if _, sent := wire["open_pipeline_minor_base"]; sent {
			t.Errorf("%s: the wire carries open_pipeline_minor_base", name)
		}
		if _, sent := wire["open_pipeline_partial"]; sent {
			t.Errorf("%s: the wire carries open_pipeline_partial", name)
		}
	}
}
