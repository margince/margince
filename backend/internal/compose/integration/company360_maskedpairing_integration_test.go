// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A deal reads under its account through deal.company_id. A role that masks
// that reference gets no deal through the account card. A mask on another
// reference changes nothing there.

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestTheAccountCardListsADealOnlyToWhoMayReadItsCompanyReference(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	pipeline, open, _ := DealFixture(t, e)
	company := e.SeedCompany(t, "Paired Account", nil)
	companyID := companyIDOf(company)
	amount := int64(10_000)
	currency := "EUR"
	if _, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Name: "Paired deal", AmountMinor: &amount, Currency: &currency,
		PipelineID: pipeline, StageID: open, CompanyID: &companyID, Source: "manual",
	}); err != nil {
		t.Fatal(err)
	}
	read := func(maskedField string) int {
		t.Helper()
		perms := AccountRepPerms
		perms.RowScope = principal.RowScopeOwn
		if maskedField != "" {
			perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: maskedField, Condition: principal.MaskAlways}}
		}
		page, err := viewfixture.Company(&e.Env, approvals.NewService(e.DB())).Assemble(e.As(e.Rep1, []ids.UUID{e.Team1}, perms), companyID)
		if err != nil {
			t.Fatalf("assembling the account card with %q masked: %v", maskedField, err)
		}
		if page.Deals == nil {
			t.Fatalf("the account card carried no deals section with %q masked", maskedField)
		}
		return len(page.Deals.Data)
	}

	if got := read(""); got != 1 {
		t.Fatalf("an unmasked reader's card listed %d deals, want the 1 deal on the account", got)
	}
	if got := read("project_id"); got != 1 {
		t.Errorf("a mask on deal.project_id left %d deals on the card, want 1: it is not the pairing", got)
	}
	if got := read("company_id"); got != 0 {
		t.Errorf("a mask on deal.company_id left %d deals on the card, want none: the card is the pairing", got)
	}
}
