// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

// A field mask withholds a deal's amount on the deal list. Everything here is a
// SECOND way to the same number: an account page prints the deal's figure in
// its pipeline band and folds every won deal into a lifetime total.
//
// A unit test cannot fail any of it. The mask is rendered INTO the statement —
// a CASE that nulls the column on the rows the caller could not write — so what
// has to be true is that Postgres agrees, and that is only knowable against a
// real database.

import (
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const maskedDealAmount = int64(250_000)

// maskedRep is a seat holding everything the account page needs, with the
// amount masked outside its own write authority.
//
// RowScopeTeam and not All: auth.Unbounded reads row_scope=all as "every row"
// and skips masks outright, so a fixture on All would assert nothing about
// masking at all.
func maskedRep() principal.Permissions {
	return principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects: map[string]principal.ObjectGrant{
			"company": {Read: true}, "deal": {Read: true, Update: true},
			"pipeline": {Read: true}, "contact": {Read: true},
			"relationship": {Read: true}, "activity": {Read: true},
			"installation_settings": {Read: true},
		},
		RowScope: principal.RowScopeTeam,
		FieldMasks: []principal.FieldMask{
			{Object: "deal", Field: "amount_minor", Condition: principal.MaskOutsideWriteAuthority},
		},
	}
}

// seedTwoPricedDeals puts one deal the reader owns and one another team's on
// the same account, both priced the same, so any difference in what comes back
// is the mask and not the money.
func seedTwoPricedDeals(t *testing.T, e *recordfixture.Env, status string) (company ids.UUID, mine, theirs ids.UUID) {
	t.Helper()
	pipelineID, stage, _ := recordfixture.DealFixture(t, e)
	company = e.SeedCompany(t, "Brandt GmbH", nil)
	mine = e.SeedDeal(t, "Mine", pipelineID, stage, &e.Rep1)
	theirs = e.SeedDeal(t, "Theirs", pipelineID, stage, &e.Rep3)
	for _, id := range []ids.UUID{mine, theirs} {
		// fx_rate_to_base with the close, because deal_closed_fx refuses a
		// priced deal that closed without the rate it was converted at — the
		// frozen rate is what makes a lifetime total re-derivable later.
		e.WsExec(t, `UPDATE deal SET company_id = $2, amount_minor = $3, amount_minor_base = $3,
			currency = 'EUR', status = $4,
			closed_at = CASE WHEN $4 = 'won' THEN now() ELSE NULL END,
			fx_rate_to_base = CASE WHEN $4 = 'won' THEN 1 ELSE NULL END
			WHERE id = $1`, id, company, maskedDealAmount, status)
	}
	return company, mine, theirs
}

// The lifetime total folds every won deal on the account. A masked deal must
// contribute nothing — a total is the one place a withheld figure reappears
// whole, and it reappears without anything on screen saying it did.
func TestTheAccountsWonLifetimeExcludesAMaskedDeal(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company, _, _ := seedTwoPricedDeals(t, e, "won")

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, maskedRep())
	view, err := svc.Assemble(rep, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if view.Deals == nil {
		t.Fatalf("the deals band was withheld entirely (sections_omitted=%v) — the assertion "+
			"below would not have run", view.SectionsOmitted)
	}
	got := view.Deals.WonLifetime.AmountMinor
	if got == nil {
		t.Fatal("won_lifetime carried no figure at all; want the reader's own deal counted")
	}
	// Exactly one of the two deals: the reader's own. Asserting the VALUE and
	// not merely "less than both" is what catches a mask that zeroed the whole
	// total, which would hide the reader's own money and read as a fix.
	if *got != maskedDealAmount {
		t.Errorf("won_lifetime = %d, want %d — one masked deal and one the reader owns, so a total "+
			"of %d means the masked deal was summed and %d means the reader's own was dropped",
			*got, maskedDealAmount, 2*maskedDealAmount, 0)
	}
}

// And the band that lists the deals: the reader's own keeps its figure, the
// other team's keeps its NAME and loses the number. Withholding the deal
// entirely would say the account has no business rather than that the size is
// not this reader's to see.
func TestTheAccountsPipelineBandNullsAMaskedAmount(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company, mine, theirs := seedTwoPricedDeals(t, e, "open")

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, maskedRep())
	view, err := svc.Assemble(rep, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if view.Deals == nil {
		t.Fatalf("the deals band was withheld entirely (sections_omitted=%v)", view.SectionsOmitted)
	}
	seen := map[ids.UUID]*int64{}
	for _, d := range view.Deals.Data {
		var amount *int64
		if d.Amount != nil {
			amount = d.Amount.AmountMinor
		}
		seen[ids.UUID(d.DealId)] = amount
	}
	own, listed := seen[mine]
	if !listed {
		t.Fatal("the reader's own open deal was not listed")
	}
	if own == nil || *own != maskedDealAmount {
		t.Errorf("the reader's own deal came back worth %v, want %d — the mask swallowed money "+
			"inside its own write authority", own, maskedDealAmount)
	}
	other, listed := seen[theirs]
	if !listed {
		t.Fatal("another team's deal vanished from the band — a deal a rep may READ should still name itself")
	}
	if other != nil {
		t.Errorf("another team's amount reached the account page as %d", *other)
	}
}

// And the connections card, which shows no figure at all and ranks by one.
// Size decides which of the account's deals are drawn and in what order, so a
// reader whose role withholds an amount would read the biggest deal off the
// layout of a card that prints none of them.
//
// The reader's own deal is the SMALLER of the two here: ordered by the real
// figures, the other team's would lead, and any implementation that ranks by
// what this reader may price puts theirs behind — which is what makes the
// order an assertion rather than a coincidence.
func TestTheConnectionsCardDoesNotRankByAMaskedAmount(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company, mine, theirs := seedTwoPricedDeals(t, e, "open")
	e.WsExec(t, `UPDATE deal SET amount_minor = $2, amount_minor_base = $2 WHERE id = $1`,
		theirs, 10*maskedDealAmount)

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, maskedRep())
	graph, err := svc.Graph(rep, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("graph: %v", err)
	}
	var drawn []ids.UUID
	for _, node := range graph.Nodes {
		if node.Kind == companiesapi.CompanyGraphNodeKindDeal {
			drawn = append(drawn, ids.UUID(node.Id))
		}
	}
	ownAt, theirsAt := slices.Index(drawn, mine), slices.Index(drawn, theirs)
	if ownAt < 0 || theirsAt < 0 {
		t.Fatalf("the card drew %d of the two open deals (own at %d, the other team's at %d) — "+
			"a masked figure must cost a deal its PLACE, never its node", len(drawn), ownAt, theirsAt)
	}
	if ownAt > theirsAt {
		t.Errorf("the card drew another team's deal first, ahead of this reader's own worth a " +
			"tenth of it — the order ranks by the amount the mask withholds, which hands back " +
			"through the layout what the deals band nulls")
	}
}

// currencyMaskedRep is maskedRep with the mask on the deal's currency alone,
// which leaves the amount readable on every row.
func currencyMaskedRep() principal.Permissions {
	grants := maskedRep()
	grants.FieldMasks = []principal.FieldMask{
		{Object: "deal", Field: "currency", Condition: principal.MaskOutsideWriteAuthority},
	}
	return grants
}

// A currency mask withholds another team's currency from the band, and the
// amount beside it stays readable.
func TestTheAccountsPipelineBandNullsAMaskedCurrency(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company, mine, theirs := seedTwoPricedDeals(t, e, "open")

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, currencyMaskedRep())
	view, err := svc.Assemble(rep, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if view.Deals == nil {
		t.Fatalf("the deals band was withheld entirely (sections_omitted=%v)", view.SectionsOmitted)
	}
	currencies := map[ids.UUID]*string{}
	for _, d := range view.Deals.Data {
		if d.Amount == nil || d.Amount.AmountMinor == nil {
			t.Fatalf("deal %v lost its amount; a currency mask leaves the amount readable", d.DealId)
		}
		currencies[ids.UUID(d.DealId)] = d.Amount.Currency
	}
	if own := currencies[mine]; own == nil || *own != "EUR" {
		t.Errorf("the reader's own deal currency is missing or not EUR (present: %v)", own != nil)
	}
	other, listed := currencies[theirs]
	if !listed {
		t.Fatal("another team's deal vanished from the band")
	}
	if other != nil {
		t.Errorf("another team's deal currency reached the account page as %q", *other)
	}
}

// The lifetime total sums base values, and a currency mask withholds those.
// Beside the visible amount, a base value gives the rate away, and the rate
// the currency.
func TestTheAccountsWonLifetimeExcludesADealWhoseCurrencyIsMasked(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company, _, _ := seedTwoPricedDeals(t, e, "won")

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, currencyMaskedRep())
	view, err := svc.Assemble(rep, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if view.Deals == nil {
		t.Fatalf("the deals band was withheld entirely (sections_omitted=%v)", view.SectionsOmitted)
	}
	got := view.Deals.WonLifetime.AmountMinor
	if got == nil {
		t.Fatal("won_lifetime carried no figure at all; want the reader's own deal counted")
	}
	if *got != maskedDealAmount {
		t.Errorf("won_lifetime = %d, want %d: the reader's own deal alone", *got, maskedDealAmount)
	}
}
