// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// GET /home/deals, read through the attention service from a real database.

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func homeDealsFor(t *testing.T, e *integration.Env, perms principal.Permissions) briefapi.HomeDeals {
	t.Helper()
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return clocktest.Now(t) })
	out, err := svc.HomeDeals(e.As(e.Rep1, []ids.UUID{e.Team1}, perms))
	if err != nil {
		t.Fatalf("reading Home's deals: %v", err)
	}
	return out
}

func homeRowsOf(out briefapi.HomeDeals) map[ids.UUID]commonapi.HomeDealRow {
	rows := map[ids.UUID]commonapi.HomeDealRow{}
	for _, r := range out.Deals {
		rows[ids.UUID(r.Id)] = r
	}
	return rows
}

func allRowsPerms() principal.Permissions {
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.RowScope = principal.RowScopeAll
	return perms
}

func TestHomeDealsListsEveryOwnedDealWithNothingInFocus(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	a := e.SeedDeal(t, "First", pipeline, open, &e.Rep1)
	b := e.SeedDeal(t, "Second", pipeline, open, &e.Rep1)
	e.SeedDeal(t, "Someone else's", pipeline, open, &e.Rep3)

	out := homeDealsFor(t, e, integration.AccountRepPerms)
	rows := homeRowsOf(out)
	if len(out.Deals) != 2 || len(rows) != 2 {
		t.Fatalf("%d rows, want the 2 owned deals", len(out.Deals))
	}
	for _, id := range []ids.UUID{a, b} {
		if _, ok := rows[id]; !ok {
			t.Errorf("deal %s is not in the read", id)
		}
	}
	if out.Header.OpenDeals != 2 {
		t.Errorf("header counts %d open deals, want 2", out.Header.OpenDeals)
	}
}

func TestHomeDealsGivesTheAccountOwnerADealOnceAndNoButton(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	company := e.SeedCompany(t, "Account", &e.Rep1)
	colleaguesDeal := e.SeedDeal(t, "Colleague's deal", pipeline, open, &e.Rep3)
	both := e.SeedDeal(t, "Both roles", pipeline, open, &e.Rep1)
	for _, id := range []ids.UUID{colleaguesDeal, both} {
		e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, id)
	}

	out := homeDealsFor(t, e, allRowsPerms())
	if len(out.Deals) != 2 {
		t.Fatalf("%d rows, want 2: the colleague's deal on the reader's account and the deal in both roles", len(out.Deals))
	}
	rows := homeRowsOf(out)
	theirs, ok := rows[colleaguesDeal]
	if !ok {
		t.Fatal("the account owner does not get the colleague's deal")
	}
	if theirs.CountsForToday {
		t.Error("the account owner was asked to work a colleague’s deal")
	}
	if theirs.Action != nil {
		t.Errorf("the account owner got an action on a colleague's deal: %+v", theirs.Action)
	}
	if theirs.Colleague == nil || theirs.Colleague.Answering == nil || ids.UUID(theirs.Colleague.Answering.Id) != e.Rep3 {
		t.Errorf("the row does not name the deal owner as answering: %+v", theirs.Colleague)
	}
}

func TestHomeDealsNamesNoCompanyToARoleWithoutCompanyRead(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	company := e.SeedCompany(t, "Secret Account", &e.Rep1)
	mine := e.SeedDeal(t, "Mine", pipeline, open, &e.Rep1)
	onMyAccount := e.SeedDeal(t, "On my account", pipeline, open, &e.Rep3)
	for _, id := range []ids.UUID{mine, onMyAccount} {
		e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, id)
	}
	perms := allRowsPerms()
	delete(perms.Objects, "company")

	out := homeDealsFor(t, e, perms)
	rows := homeRowsOf(out)
	row, ok := rows[mine]
	if !ok {
		t.Fatal("the reader's own deal is missing")
	}
	if row.Company != nil {
		t.Errorf("a role without company read got the company: %+v", row.Company)
	}
	if _, listed := rows[onMyAccount]; listed {
		t.Error("the account-owner arm lists a deal for a role that may not read the company")
	}
}

func TestHomeDealsLeavesAMaskedAmountOutOfTheSum(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	company := e.SeedCompany(t, "Account", &e.Rep1)
	mine := e.SeedDeal(t, "Mine", pipeline, open, &e.Rep1)
	theirs := e.SeedDeal(t, "Theirs", pipeline, open, &e.Rep2)
	for _, id := range []ids.UUID{mine, theirs} {
		e.WsExec(t, `UPDATE deal SET amount_minor = 250000, currency = 'EUR', company_id = $2 WHERE id = $1`, id, company)
	}
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskAlways}}

	out := homeDealsFor(t, e, perms)
	if !out.Header.MaskedAmountsLeftOut {
		t.Error("the header does not say a masked amount was left out")
	}
	if out.Header.AmountTotalMinor != 0 {
		t.Errorf("the sum %d includes a masked amount", out.Header.AmountTotalMinor)
	}
	row := homeRowsOf(out)[theirs]
	if row.Amount != nil && row.Amount.AmountMinor != nil {
		t.Errorf("the masked deal shows its amount: %+v", row.Amount)
	}
}

func TestHomeDealsCountsADealItCannotPriceAndLeavesItOutOfTheSum(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	priced := e.SeedDeal(t, "Priced", pipeline, open, &e.Rep1)
	unpriced := e.SeedDeal(t, "No rate", pipeline, open, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET amount_minor = 250000, currency = 'EUR' WHERE id = $1`, priced)
	e.WsExec(t, `UPDATE deal SET amount_minor = 900000, currency = 'ZAR' WHERE id = $1`, unpriced)

	out := homeDealsFor(t, e, integration.AccountRepPerms)
	if out.Header.UnpricedDeals != 1 {
		t.Errorf("the header counts %d unpriced deals, want 1", out.Header.UnpricedDeals)
	}
	if out.Header.AmountTotalMinor != 250000 {
		t.Errorf("the sum is %d, want only the priced deal's 250000", out.Header.AmountTotalMinor)
	}
}

// A decision about the reader's own deal stays in Other work and counts today.
// It expires later, and the deal row has no place for it. A colleague's
// decision on the same deal is not the reader's.
func TestHomeDealsKeepsADecisionAboutTheReadersDealInOtherWork(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	deal := e.SeedDeal(t, "Mine", pipeline, open, &e.Rep1)
	for decider, summary := range map[ids.UUID]string{e.Rep1: "Send the reply", e.Rep3: "A colleague's reply"} {
		e.WsExec(t, `
			INSERT INTO approval (kind, status, proposed_by, on_behalf_of, summary, proposed_change, diff_hash,
			                      expires_at, target_entity_type, target_entity_id, requested_decider_id, requested_decider_source)
			VALUES ('send_email', 'pending', 'human:'||$1::text, $1::uuid, $2, '{}', $2,
			        $4, 'deal', $3::uuid, $1::uuid, 'on_behalf_of')`, decider, summary, deal,
			clocktest.Now(t).Add(48*time.Hour))
	}

	out := homeDealsFor(t, e, integration.AccountRepPerms)
	var titles []string
	for _, item := range out.OtherWork {
		if item.Source == briefapi.WorklistItemSourceApproval && item.Title != nil {
			titles = append(titles, *item.Title)
		}
	}
	if len(titles) != 1 || titles[0] != "Send the reply" {
		t.Fatalf("approvals in Other work = %q, want only the reader's own decision", titles)
	}
	if out.Counts.OtherThings < 1 {
		t.Errorf("other things = %d, want the decision counted today", out.Counts.OtherThings)
	}
}

func TestHomeForecastUsesTheDealOwnersDay(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	account := e.SeedCompany(t, "Account", &e.Rep1)
	deal := e.SeedDeal(t, "Proposal", pipeline, open, &e.Rep3)
	now := time.Date(2026, 6, 15, 20, 0, 0, 0, time.UTC)
	e.WsExec(t, `UPDATE deal SET company_id = $1, expected_close_date = $2, close_date_provisional = false WHERE id = $3`, account, now, deal)
	for _, tc := range []struct {
		reader, owner string
		past          bool
	}{
		{"Asia/Tokyo", "America/New_York", false},
		{"America/New_York", "Asia/Tokyo", true},
	} {
		e.WsExec(t, `UPDATE app_user SET timezone = $1 WHERE id = $2`, tc.reader, e.Rep1)
		e.WsExec(t, `UPDATE app_user SET timezone = $1 WHERE id = $2`, tc.owner, e.Rep3)
		row := homeRowsOf(homeDealsAt(t, e, allRowsPerms(), now))[deal]
		if row.ExpectedCloseDate == nil {
			t.Fatal("missing forecast on the colleague's deal")
		}
		if row.ExpectedClosePast == nil || *row.ExpectedClosePast != tc.past {
			t.Errorf("reader %s, owner %s: want close label past %t", tc.reader, tc.owner, tc.past)
		}
		if got := strings.Contains(row.Sentence.Text, "has passed"); got != tc.past {
			t.Errorf("reader %s, owner %s: %q, want past %t", tc.reader, tc.owner, row.Sentence.Text, tc.past)
		}
	}
}
