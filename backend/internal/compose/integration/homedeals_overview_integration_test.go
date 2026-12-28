// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The deal overview heads with the row Home shows for the same deal.

import (
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestTheDealOverviewRecommendationEqualsTheHomeRowOfTheSameDeal(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)
	asked := e.SeedDeal(t, "Asked for a quote", pipeline, open, &e.Rep1)
	ownerTask(t, e, asked, e.Rep1, "Send the reference list", now.Add(24*time.Hour))
	mail.ask(asked, "Could you send me the quote? Thanks.", sent)
	quiet := e.SeedDeal(t, "Nothing new", pipeline, open, &e.Rep1)
	mail.classify(now)
	x.recompute(t, []ids.UUID{asked, quiet})
	home := homeRowsOf(homeDealsAt(t, e, x.perms, now))
	card := compose.DealStatusForHomeReadCost(e.Pool, func() time.Time { return now })

	for name, deal := range map[string]ids.UUID{"a deal in Act now": asked, "a waiting deal": quiet} {
		overview := card.HomeRow(e.As(e.Rep1, []ids.UUID{e.Team1}, x.perms), ids.From[ids.DealKind](deal))
		if overview == nil {
			t.Fatalf("%s: the overview has no Home row", name)
		}
		want := home[deal]
		got := *overview
		want.Rank, got.Rank = 0, 0
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the overview row differs from the Home row\n overview: %+v\n home:     %+v", name, got, want)
		}
	}
	if got := home[asked]; got.State != commonapi.HomeDealRowStateActNow || got.Sentence.Text == "" {
		t.Fatalf("the fixture deal is %q with sentence %q, so the comparison proves nothing", got.State, got.Sentence.Text)
	}
}

func TestTheDealOverviewShowsAColleaguesRowWithoutAnAction(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)
	deal := e.SeedDeal(t, "Asked for a quote", pipeline, open, &e.Rep1)
	mail.ask(deal, "Could you send me the quote? Thanks.", sent)
	mail.classify(now)
	x.recompute(t, []ids.UUID{deal})
	own := homeRowsOf(homeDealsAt(t, e, x.perms, now))[deal]
	card := compose.DealStatusForHomeReadCost(e.Pool, func() time.Time { return now })

	row := card.HomeRow(e.As(e.Rep2, []ids.UUID{e.Team1}, allRowsPerms()), ids.From[ids.DealKind](deal))
	if row == nil {
		t.Fatal("a colleague who may read the deal got no Home row")
	}
	if row.State != own.State || row.Sentence.Text != own.Sentence.Text || !reflect.DeepEqual(row.Due, own.Due) {
		t.Errorf("the colleague's row says %q %q, the owner's says %q %q", row.State, row.Sentence.Text, own.State, own.Sentence.Text)
	}
	if row.Action != nil {
		t.Errorf("a colleague who does not own the deal got the action %+v", row.Action)
	}
	if row.Colleague == nil || row.Colleague.Answering == nil || ids.UUID(row.Colleague.Answering.Id) != e.Rep1 {
		t.Errorf("the colleague's row does not name the deal owner as answering: %+v", row.Colleague)
	}
}

func TestTheDealOverviewRowOfAViewerWithAMaskAndNoContactOrActivityGrants(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)
	deal := e.SeedDeal(t, "Asked for a quote", pipeline, open, &e.Rep1)
	company := e.SeedCompany(t, "Account", &e.Rep2)
	e.WsExec(t, `UPDATE deal SET amount_minor = 250000, currency = 'EUR', company_id = $2 WHERE id = $1`, deal, company)
	mail.ask(deal, "Could you send me the quote? Thanks.", sent)
	mail.classify(now)
	x.recompute(t, []ids.UUID{deal})
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	delete(perms.Objects, "contact")
	delete(perms.Objects, "activity")
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskAlways}}
	card := compose.DealStatusForHomeReadCost(e.Pool, func() time.Time { return now })

	row := card.HomeRow(e.As(e.Rep2, []ids.UUID{e.Team1}, perms), ids.From[ids.DealKind](deal))
	if row == nil {
		t.Fatal("a viewer with a mask and no contact or activity grants got no Home row")
	}
	if row.Amount != nil && row.Amount.AmountMinor != nil {
		t.Errorf("the masked amount is on the row: %+v", row.Amount)
	}
	if row.AmountMasked == nil || !*row.AmountMasked {
		t.Error("the row does not say the amount is masked")
	}
	if row.Contact != nil || row.Action != nil {
		t.Errorf("the viewer got a contact %+v or an action %+v without the grants", row.Contact, row.Action)
	}
	if row.Source.Ref != nil {
		t.Errorf("the row cites an activity the viewer may not read: %+v", row.Source.Ref)
	}
}
