// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Match suggestions between an accounting source's customers and companies,
// and the bulk confirmation that turns them into links. The company dedupe
// engine that compose binds makes the suggestions. The source is a test double
// at the accounting boundary; the matcher, the store and the SQL are real.

import (
	"context"
	"errors"
	"maps"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/financematch"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/finance"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// matchBooksSource is testBooks with a directory that holds one customer for
// each way a suggestion is found or refused.
type matchBooksSource struct{ testBooksSource }

func (matchBooksSource) Customers(context.Context) ([]finance.SourceCustomer, error) {
	return []finance.SourceCustomer{
		{ExternalID: "DOM-1", DisplayName: "Zebra Holdings", Website: "https://www.northwind.example/about"},
		{ExternalID: "NAME-2", DisplayName: "Fabrikam GmbH"},
		{ExternalID: "NONE-3", DisplayName: "Quietly Unrelated"},
		{ExternalID: "MAIL-4", DisplayName: "Solo Trader", Email: "solo@gmail.com"},
	}, nil
}

// matchFixture is a connected source with its directory mirrored, and the two
// companies its customers should be suggested onto.
type matchFixture struct {
	e                   *Env
	store               *finance.Store
	admin               context.Context
	northwind, fabrikam ids.CompanyID
}

func setupMatchFixture(t *testing.T) matchFixture {
	t.Helper()
	e := Setup(t)
	store := finance.NewStore(compose.InstallationDB(e.Pool), compose.FinanceRates()).
		WithSources(testBooksSources{source: testBooksSource{}}).
		WithCompanyMatcher(financematch.Matcher{})
	admin := financeAdmin(e)
	if _, err := store.Connect(admin, testBooks); err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := store.SyncConnection(admin, matchBooksSource{}); err != nil {
		t.Fatalf("sync: %v", err)
	}
	northwind, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{
		DisplayName: "Northwind Traders",
		Domains:     []contacts.CompanyDomainInput{{Domain: "northwind.example", IsPrimary: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return matchFixture{
		e: e, store: store, admin: admin,
		northwind: companyIDOf(ids.UUID(northwind.Id)),
		fabrikam:  companyIDOf(e.SeedCompany(t, "Fabrikam", nil)),
	}
}

func (f matchFixture) suggestions(ctx context.Context, t *testing.T) map[string]crmcontracts.FinanceCustomerMatch {
	t.Helper()
	page, _, err := f.store.SuggestMatches(ctx, nil, nil)
	if err != nil {
		t.Fatalf("suggestions: %v", err)
	}
	out := map[string]crmcontracts.FinanceCustomerMatch{}
	for _, each := range page {
		out[each.ExternalId] = each
	}
	return out
}

func confirmation(externalID string, company ids.CompanyID) crmcontracts.FinanceCustomerMatchConfirmation {
	return crmcontracts.FinanceCustomerMatchConfirmation{
		ExternalId: externalID, CompanyId: openapi_types.UUID(company.UUID),
	}
}

func liveLinks(t *testing.T, e *Env) int {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM finance_customer_link WHERE archived_at IS NULL`)
}

func TestACustomerIsSuggestedOntoTheCompanyHoldingItsDomainOrItsName(t *testing.T) {
	f := setupMatchFixture(t)

	got := f.suggestions(f.admin, t)
	if len(got) != 2 {
		t.Fatalf("suggestions = %+v, want DOM-1 and NAME-2 alone", got)
	}
	byDomain := got["DOM-1"]
	if ids.UUID(byDomain.Company.Id) != f.northwind.UUID || byDomain.Reason != crmcontracts.FinanceCustomerMatchReasonDomain ||
		byDomain.Domain == nil || *byDomain.Domain != "northwind.example" {
		t.Errorf("DOM-1 = %+v, want Northwind Traders by the website's domain", byDomain)
	}
	byName := got["NAME-2"]
	if ids.UUID(byName.Company.Id) != f.fabrikam.UUID || byName.Reason != crmcontracts.FinanceCustomerMatchReasonName {
		t.Errorf("NAME-2 = %+v, want Fabrikam by name", byName)
	}

	company, err := f.store.CompanyMatches(f.admin, f.northwind)
	if err != nil || len(company) != 1 || company[0].ExternalId != "DOM-1" {
		t.Errorf("Northwind's suggestions = %+v, %v; want DOM-1 alone", company, err)
	}
	if liveLinks(t, f.e) != 0 {
		t.Error("a suggestion wrote a link")
	}
}

func TestConfirmingSuggestionsLinksEveryCustomerWithAnAuditRowOrNone(t *testing.T) {
	f := setupMatchFixture(t)
	audits := func() int {
		return f.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'finance_customer_link' AND action = 'create'`)
	}

	_, err := f.store.ConfirmMatches(f.admin, []crmcontracts.FinanceCustomerMatchConfirmation{
		confirmation("DOM-1", f.northwind), confirmation("NOPE-9", f.fabrikam),
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a batch naming an unlisted customer = %v, want ErrNotFound", err)
	}
	if n := liveLinks(t, f.e); n != 0 {
		t.Fatalf("a refused batch left %d links", n)
	}

	linked, err := f.store.ConfirmMatches(f.admin, []crmcontracts.FinanceCustomerMatchConfirmation{
		confirmation("NAME-2", f.fabrikam), confirmation("DOM-1", f.northwind),
	})
	if err != nil || len(linked) != 2 {
		t.Fatalf("confirm = %+v, %v; want two links", linked, err)
	}
	if n := liveLinks(t, f.e); n != 2 {
		t.Errorf("%d live links, want 2", n)
	}
	if n := audits(); n != 2 {
		t.Errorf("%d link audit rows, want one per link", n)
	}
	if got := f.suggestions(f.admin, t); len(got) != 0 {
		t.Errorf("linked customers are still suggested: %+v", got)
	}
}

func TestOnlyAnAdministratorWhoMayWriteTheCompanyMatchesIt(t *testing.T) {
	f := setupMatchFixture(t)
	f.e.WsExec(t, `UPDATE company SET owner_id = $1 WHERE id = $2`, f.e.Rep1, f.northwind)

	reader := f.e.As(f.e.AdminUser, nil, principal.Permissions{Objects: map[string]principal.ObjectGrant{
		"integrations": {Read: true}, "company": {Read: true},
	}, RowScope: principal.RowScopeAll})
	if _, err := f.store.ConfirmMatches(reader, []crmcontracts.FinanceCustomerMatchConfirmation{
		confirmation("DOM-1", f.northwind),
	}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("confirm without the integrations update grant = %v, want ErrPermissionDenied", err)
	}
	noCompany := f.e.As(f.e.AdminUser, nil, principal.Permissions{Objects: map[string]principal.ObjectGrant{
		"integrations": {Read: true},
	}, RowScope: principal.RowScopeAll})
	if _, _, err := f.store.SuggestMatches(noCompany, nil, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("suggestions without the company grant = %v, want ErrPermissionDenied", err)
	}

	// Rep2 sees every company but writes only its own, and Northwind is Rep1's.
	objects := maps.Clone(AdminPerms.Objects)
	objects["integrations"] = principal.ObjectGrant{Read: true, Update: true}
	rep2 := f.e.As(f.e.Rep2, nil, principal.Permissions{Objects: objects, RowScope: principal.RowScopeOwn})
	rep1 := f.e.As(f.e.Rep1, nil, principal.Permissions{Objects: objects, RowScope: principal.RowScopeOwn})
	if got := f.suggestions(rep1, t); ids.UUID(got["DOM-1"].Company.Id) != f.northwind.UUID {
		t.Errorf("Northwind's owner was not suggested it: %+v", got["DOM-1"])
	}
	if got := f.suggestions(rep2, t); got["DOM-1"].ExternalId != "" {
		t.Errorf("a seat that may not write Northwind was suggested it: %+v", got["DOM-1"])
	}
	if got, err := f.store.CompanyMatches(rep2, f.northwind); err != nil || len(got) != 0 {
		t.Errorf("Northwind's suggestions for a seat that may not write it = %+v, %v; want none", got, err)
	}
	if _, err := f.store.ConfirmMatches(rep2, []crmcontracts.FinanceCustomerMatchConfirmation{
		confirmation("DOM-1", f.northwind),
	}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a seat that may not write Northwind linked onto it: %v", err)
	}
	if n := liveLinks(t, f.e); n != 0 {
		t.Errorf("refused confirmations left %d links", n)
	}
}

func TestAWorkspaceWithNoSourceSuggestsNothing(t *testing.T) {
	e := Setup(t)
	e.SeedCompany(t, "Fabrikam", nil)
	store := finance.NewStore(compose.InstallationDB(e.Pool), compose.FinanceRates()).
		WithCompanyMatcher(financematch.Matcher{})
	admin := financeAdmin(e)
	page, info, err := store.SuggestMatches(admin, nil, nil)
	if err != nil || len(page) != 0 || info.HasMore {
		t.Errorf("suggestions without a source = %+v, %+v, %v; want none", page, info, err)
	}
	if _, err := store.ConfirmMatches(admin, []crmcontracts.FinanceCustomerMatchConfirmation{
		confirmation("NAME-2", companyIDOf(e.SeedCompany(t, "Other", nil))),
	}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("confirm without a source = %v, want ErrNotFound", err)
	}
}
