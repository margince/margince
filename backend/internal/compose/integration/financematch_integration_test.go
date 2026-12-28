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
	"slices"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/financematch"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	financeapi "github.com/margince/margince/backend/internal/contracts/finance"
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
		{ExternalID: "SUB-5", DisplayName: "Yak Europe", Website: "https://eu.northwind.example"},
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
	return setupMatchFixtureOf(t, matchBooksSource{})
}

// setupMatchFixtureOf mirrors the directory of provider instead of the one
// that holds a customer for each way a suggestion is found.
func setupMatchFixtureOf(t *testing.T, provider finance.Provider) matchFixture {
	t.Helper()
	e := Setup(t)
	store := finance.NewStore(compose.InstallationDB(e.Pool), compose.FinanceRates()).
		WithSources(testBooksSources{source: testBooksSource{}}).
		WithCompanyMatcher(financematch.Matcher{})
	admin := financeAdmin(e)
	if _, err := store.Connect(admin, testBooks); err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := store.SyncConnection(admin, provider); err != nil {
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

func (f matchFixture) suggestions(ctx context.Context, t *testing.T) map[string]commonapi.FinanceCustomerMatch {
	t.Helper()
	page, _, err := f.store.SuggestMatches(ctx, nil, nil)
	if err != nil {
		t.Fatalf("suggestions: %v", err)
	}
	out := map[string]commonapi.FinanceCustomerMatch{}
	for _, each := range page {
		out[each.ExternalId] = each
	}
	return out
}

func confirmation(externalID string, company ids.CompanyID) financeapi.FinanceCustomerMatchConfirmation {
	return financeapi.FinanceCustomerMatchConfirmation{
		ExternalId: externalID, CompanyId: openapi_types.UUID(company.UUID),
	}
}

func liveLinks(t *testing.T, e *Env) int {
	t.Helper()
	return e.WsCount(t, `SELECT count(*) FROM finance_customer_link WHERE archived_at IS NULL`)
}

func TestACustomerIsSuggestedOntoTheCompanyHoldingItsDomainOrItsName(t *testing.T) {
	t.Parallel()
	f := setupMatchFixture(t)

	got := f.suggestions(f.admin, t)
	if len(got) != 3 {
		t.Fatalf("suggestions = %+v, want DOM-1, NAME-2 and SUB-5 alone", got)
	}
	if ids.UUID(got["SUB-5"].Company.Id) != f.northwind.UUID {
		t.Errorf("SUB-5 = %+v, want Northwind Traders by the parent of its website's host", got["SUB-5"])
	}
	byDomain := got["DOM-1"]
	if ids.UUID(byDomain.Company.Id) != f.northwind.UUID || byDomain.Reason != commonapi.FinanceCustomerMatchReasonDomain ||
		byDomain.Domain == nil || *byDomain.Domain != "northwind.example" {
		t.Errorf("DOM-1 = %+v, want Northwind Traders by the website's domain", byDomain)
	}
	byName := got["NAME-2"]
	if ids.UUID(byName.Company.Id) != f.fabrikam.UUID || byName.Reason != commonapi.FinanceCustomerMatchReasonName {
		t.Errorf("NAME-2 = %+v, want Fabrikam by name", byName)
	}

	company, err := f.store.CompanyMatches(f.admin, f.northwind)
	if err != nil || len(company) != 2 || company[0].ExternalId != "SUB-5" || company[1].ExternalId != "DOM-1" {
		t.Errorf("Northwind's suggestions = %+v, %v; want SUB-5 and DOM-1 in name order, the settings page's", company, err)
	}
	if liveLinks(t, f.e) != 0 {
		t.Error("a suggestion wrote a link")
	}
}

// A page that ends on the directory's last entry is the last page. A page
// with an entry after it offers the next one.
func TestASuggestionPageEndingTheDirectoryHasNoMore(t *testing.T) {
	t.Parallel()
	f := setupMatchFixture(t)

	pageOf := func(limit int) commonapi.PageInfo {
		t.Helper()
		_, page, err := f.store.SuggestMatches(f.admin, nil, &limit)
		if err != nil {
			t.Fatalf("suggestions of %d: %v", limit, err)
		}
		return page
	}
	if page := pageOf(3); page.HasMore || page.NextCursor != nil {
		t.Errorf("a page ending on the last customer = %+v, want no more", page)
	}
	if page := pageOf(2); !page.HasMore || page.NextCursor == nil {
		t.Errorf("a page with a customer after it = %+v, want more", page)
	}
}

// spelledDomainBooksSource holds two customers whose names spell a company's
// domain: one with no web domain, one with a domain nobody holds.
type spelledDomainBooksSource struct{ testBooksSource }

func (spelledDomainBooksSource) Customers(context.Context) ([]finance.SourceCustomer, error) {
	return []finance.SourceCustomer{
		{ExternalID: "SPELL-1", DisplayName: "northwind.example"},
		{ExternalID: "SPELL-2", DisplayName: "northwind.example", Website: "https://beta.example"},
	}, nil
}

// A customer matches by its name when that name spells the company's domain,
// whether or not it has a domain of its own. A domain reason would show the
// wrong domain.
func TestACustomerWhoseNameSpellsADomainMatchesByItsName(t *testing.T) {
	t.Parallel()
	f := setupMatchFixtureOf(t, spelledDomainBooksSource{})

	got := f.suggestions(f.admin, t)
	for _, id := range []string{"SPELL-1", "SPELL-2"} {
		if ids.UUID(got[id].Company.Id) != f.northwind.UUID || got[id].Reason != commonapi.FinanceCustomerMatchReasonName {
			t.Errorf("%s = %+v, want Northwind Traders by name", id, got[id])
		}
	}
}

func TestConfirmingSuggestionsLinksEveryCustomerWithAnAuditRowOrNone(t *testing.T) {
	t.Parallel()
	f := setupMatchFixture(t)
	audits := func() int {
		return f.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'finance_customer_link' AND action = 'create'`)
	}

	_, err := f.store.ConfirmMatches(f.admin, []financeapi.FinanceCustomerMatchConfirmation{
		confirmation("DOM-1", f.northwind), confirmation("NOPE-9", f.fabrikam),
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a batch naming an unlisted customer = %v, want ErrNotFound", err)
	}
	if n := liveLinks(t, f.e); n != 0 {
		t.Fatalf("a refused batch left %d links", n)
	}

	linked, err := f.store.ConfirmMatches(f.admin, []financeapi.FinanceCustomerMatchConfirmation{
		confirmation("NAME-2", f.fabrikam), confirmation("DOM-1", f.northwind), confirmation("SUB-5", f.northwind),
	})
	if err != nil || len(linked) != 3 {
		t.Fatalf("confirm = %+v, %v; want three links", linked, err)
	}
	if n := liveLinks(t, f.e); n != 3 {
		t.Errorf("%d live links, want 3", n)
	}
	if n := audits(); n != 3 {
		t.Errorf("%d link audit rows, want one per link", n)
	}
	if got := f.suggestions(f.admin, t); len(got) != 0 {
		t.Errorf("linked customers are still suggested: %+v", got)
	}
}

func TestOnlyAnAdministratorWhoMayWriteTheCompanyMatchesIt(t *testing.T) {
	t.Parallel()
	f := setupMatchFixture(t)
	f.e.WsExec(t, `UPDATE company SET owner_id = $1 WHERE id = $2`, f.e.Rep1, f.northwind)

	reader := f.e.As(f.e.AdminUser, nil, principal.Permissions{Objects: map[string]principal.ObjectGrant{
		"integrations": {Read: true}, "company": {Read: true},
	}, RowScope: principal.RowScopeAll})
	if _, err := f.store.ConfirmMatches(reader, []financeapi.FinanceCustomerMatchConfirmation{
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
	if _, err := f.store.ConfirmMatches(rep2, []financeapi.FinanceCustomerMatchConfirmation{
		confirmation("DOM-1", f.northwind),
	}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a seat that may not write Northwind linked onto it: %v", err)
	}
	if n := liveLinks(t, f.e); n != 0 {
		t.Errorf("refused confirmations left %d links", n)
	}
}

func TestAWorkspaceWithNoSourceSuggestsNothing(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	e.SeedCompany(t, "Fabrikam", nil)
	store := finance.NewStore(compose.InstallationDB(e.Pool), compose.FinanceRates()).
		WithCompanyMatcher(financematch.Matcher{})
	admin := financeAdmin(e)
	page, info, err := store.SuggestMatches(admin, nil, nil)
	if err != nil || len(page) != 0 || info.HasMore {
		t.Errorf("suggestions without a source = %+v, %+v, %v; want none", page, info, err)
	}
	if _, err := store.ConfirmMatches(admin, []financeapi.FinanceCustomerMatchConfirmation{
		confirmation("NAME-2", companyIDOf(e.SeedCompany(t, "Other", nil))),
	}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("confirm without a source = %v, want ErrNotFound", err)
	}
}

// A suggestion read before another administrator linked the customer elsewhere
// is refused whole. The other link stays where it was put.
func TestAStaleConfirmationNeverMovesACustomerLinkedMeanwhile(t *testing.T) {
	t.Parallel()
	f := setupMatchFixture(t)
	if _, err := f.store.LinkCustomer(f.admin, "DOM-1", f.fabrikam); err != nil {
		t.Fatal(err)
	}
	_, err := f.store.ConfirmMatches(f.admin, []financeapi.FinanceCustomerMatchConfirmation{
		confirmation("NAME-2", f.fabrikam), confirmation("DOM-1", f.northwind),
	})
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("a stale confirmation = %v, want ErrConflict", err)
	}
	if n := f.e.WsCount(t, `SELECT count(*) FROM finance_customer_link
		WHERE external_customer_id = 'DOM-1' AND company_id = $1 AND archived_at IS NULL`, f.fabrikam); n != 1 {
		t.Errorf("DOM-1 has %d live links on the company it was linked to, want 1", n)
	}
	if n := liveLinks(t, f.e); n != 1 {
		t.Errorf("%d live links after the refused batch, want the one made meanwhile", n)
	}
	if _, err := f.store.ConfirmMatches(f.admin, []financeapi.FinanceCustomerMatchConfirmation{
		confirmation("DOM-1", f.fabrikam),
	}); err != nil {
		t.Errorf("confirming the company the customer is already on = %v, want no change and no error", err)
	}
}

// Two companies of one name: the customer is offered on the tab of the company
// the settings page suggests, and on no other.
func TestOnlyTheSelectedCompanysTabOffersTheCustomer(t *testing.T) {
	t.Parallel()
	f := setupMatchFixture(t)
	twin := companyIDOf(f.e.SeedCompany(t, "Fabrikam", nil))
	chosen := ids.UUID(f.suggestions(f.admin, t)["NAME-2"].Company.Id)
	other := f.fabrikam
	if chosen == f.fabrikam.UUID {
		other = twin
	}
	offers := func(company ids.CompanyID) bool {
		matches, err := f.store.CompanyMatches(f.admin, company)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(matches, func(m commonapi.FinanceCustomerMatch) bool { return m.ExternalId == "NAME-2" })
	}
	if !offers(companyIDOf(chosen)) {
		t.Error("the suggested company's tab does not offer NAME-2")
	}
	if offers(other) {
		t.Error("the other company of the same name offers NAME-2 too")
	}
}
