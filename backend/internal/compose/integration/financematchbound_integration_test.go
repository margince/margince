// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"fmt"
	"slices"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/finance"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// paddedBooksSource holds a customer for each way a suggestion is found, and
// after them padding customers that no company is suggested for.
type paddedBooksSource struct {
	testBooksSource
	padding int
}

func (p paddedBooksSource) Customers(ctx context.Context) ([]finance.SourceCustomer, error) {
	found, err := matchBooksSource{}.Customers(ctx)
	if err != nil {
		return nil, err
	}
	spelled, err := spelledDomainBooksSource{}.Customers(ctx)
	if err != nil {
		return nil, err
	}
	out := append(slices.Concat(found, spelled), finance.SourceCustomer{ExternalID: "KANA-6", DisplayName: "ｶﾞﾅﾃｯｸ株式会社"})
	for i := range p.padding {
		out = append(out, finance.SourceCustomer{
			ExternalID:  fmt.Sprintf("PAD-%03d", i),
			DisplayName: fmt.Sprintf("Padding Customer %03d", i),
			Website:     fmt.Sprintf("https://pad%03d.example", i),
		})
	}
	return out, nil
}

// A company's suggestions read only the customers that carry one of its keys.
// So customers that match nothing cost no statement more.
func TestACompanysSuggestionsCostTheSameWhateverTheDirectorySize(t *testing.T) {
	t.Parallel()
	f := setupMatchFixtureOf(t, paddedBooksSource{})
	statements := func() int64 {
		t.Helper()
		ctx, meter := database.WithStatementMeter(f.admin)
		if _, err := f.store.CompanyMatches(ctx, f.northwind); err != nil {
			t.Fatalf("Northwind's suggestions: %v", err)
		}
		return meter.Cost().Statements
	}
	small := statements()
	if _, err := f.store.SyncConnection(f.admin, paddedBooksSource{padding: 150}); err != nil {
		t.Fatalf("sync the padded directory: %v", err)
	}
	if large := statements(); large != small {
		t.Errorf("Northwind's suggestions cost %d statements over 150 more customers, %d before; want the same", large, small)
	}
}

// Each company's suggestions are the settings page's suggestions onto it, by
// every way a suggestion is found, among customers that match nothing. A
// half-width kana name selects the company of its full-width spelling.
func TestACompanysSuggestionsAreTheSettingsPagesOntoIt(t *testing.T) {
	t.Parallel()
	f := setupMatchFixtureOf(t, paddedBooksSource{padding: 40})
	gana := companyIDOf(f.e.SeedCompany(t, "株式会社ガナテック", nil))
	settings := allSuggestions(t, f)
	for name, company := range map[string]ids.CompanyID{"Northwind": f.northwind, "Fabrikam": f.fabrikam, "Gana": gana} {
		var want []string
		for _, each := range settings {
			if ids.UUID(each.Company.Id) == company.UUID {
				want = append(want, each.ExternalId)
			}
		}
		matches, err := f.store.CompanyMatches(f.admin, company)
		if err != nil {
			t.Fatalf("%s's suggestions: %v", name, err)
		}
		got := map[string]bool{}
		for _, each := range matches {
			got[each.ExternalId] = true
		}
		if len(want) == 0 || len(got) != len(want) {
			t.Errorf("%s's suggestions = %v, want the settings page's %v", name, got, want)
		}
		for _, id := range want {
			if !got[id] {
				t.Errorf("%s's suggestions miss %s, which the settings page suggests onto it", name, id)
			}
		}
	}
}

// allSuggestions reads every page of the settings page's suggestions.
func allSuggestions(t *testing.T, f matchFixture) []crmcontracts.FinanceCustomerMatch {
	t.Helper()
	var out []crmcontracts.FinanceCustomerMatch
	var cursor *string
	for {
		page, info, err := f.store.SuggestMatches(f.admin, cursor, nil)
		if err != nil {
			t.Fatalf("suggestions: %v", err)
		}
		out = append(out, page...)
		if !info.HasMore {
			return out
		}
		cursor = info.NextCursor
	}
}
