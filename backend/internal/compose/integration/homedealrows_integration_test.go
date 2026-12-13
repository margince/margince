// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The pipeline board draws each card from the row Home shows for the deal.

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestTheBoardRowsEqualTheHomeRowsOfTheSameDeals(t *testing.T) {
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

	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
	got, err := svc.HomeDealRows(e.As(e.Rep1, []ids.UUID{e.Team1}, x.perms), []ids.UUID{quiet, asked})
	if err != nil {
		t.Fatal(err)
	}
	board := homeRowsOf(crmcontracts.HomeDeals{Deals: got.Deals})
	if len(board) != 2 {
		t.Fatalf("the board read %d rows for two deals", len(board))
	}
	for name, deal := range map[string]ids.UUID{"a deal in Act now": asked, "a waiting deal": quiet} {
		want, have := home[deal], board[deal]
		want.Rank, have.Rank = 0, 0
		if !reflect.DeepEqual(have, want) {
			t.Errorf("%s: the board row differs from the Home row\n board: %+v\n home:  %+v", name, have, want)
		}
	}
	if home[asked].State != crmcontracts.HomeDealRowStateActNow {
		t.Fatalf("the fixture deal is %q, so the comparison proves nothing", home[asked].State)
	}
}

func TestTheBoardRowOfAColleaguesDealHasNoActionAndKeepsTheMask(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	x := newStoredEnv(t, e, now)
	deal := e.SeedDeal(t, "Rep one's deal", pipeline, open, &e.Rep1)
	archived := e.SeedDeal(t, "Archived", pipeline, open, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET amount_minor = 250000, currency = 'EUR' WHERE id = $1`, deal)
	e.WsExec(t, `UPDATE deal SET archived_at = now() WHERE id = $1`, archived)
	x.recompute(t, []ids.UUID{deal})
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskAlways}}
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })

	got, err := svc.HomeDealRows(e.As(e.Rep2, []ids.UUID{e.Team1}, perms), []ids.UUID{deal, archived, ids.NewV7()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Deals) != 1 || ids.UUID(got.Deals[0].Id) != deal {
		t.Fatalf("the colleague got %d rows, want the one open deal: %+v", len(got.Deals), got.Deals)
	}
	row := got.Deals[0]
	if row.Action != nil {
		t.Errorf("a colleague who does not own the deal got the action %+v", row.Action)
	}
	if row.ReaderRole != crmcontracts.HomeDealRowReaderRoleViewer {
		t.Errorf("the colleague's role is %q, want viewer", row.ReaderRole)
	}
	if row.Amount != nil && row.Amount.AmountMinor != nil {
		t.Errorf("the masked amount is on the row: %+v", row.Amount)
	}
	if row.AmountMasked == nil || !*row.AmountMasked {
		t.Error("the row does not say the amount is masked")
	}
}

func TestTheBoardRowsAreRefusedWithoutTheDealReadGrant(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	deal := e.SeedDeal(t, "Rep one's deal", pipeline, open, &e.Rep1)
	perms := allRowsPerms()
	delete(perms.Objects, "deal")
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC) })

	got, err := svc.HomeDealRows(e.As(e.Rep2, []ids.UUID{e.Team1}, perms), []ids.UUID{deal})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a reader without deal:read got %+v and error %v, want a refusal", got, err)
	}
}

func TestTheBoardRowsCostTheSameStatementsForTwoDealsAndForThirty(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	var all []ids.UUID
	for i := range 30 {
		all = append(all, e.SeedDeal(t, fmt.Sprintf("Board %d", i), pipeline, open, &e.Rep1))
	}
	x := newStoredEnv(t, e, now)
	x.recompute(t, all)
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, x.perms)
	cost := func(dealIDs []ids.UUID) (int64, int) {
		if _, err := svc.HomeDealRows(ctx, dealIDs); err != nil {
			t.Fatal(err)
		}
		database.ForgetInstallationProofs()
		metered, meter := database.WithStatementMeter(ctx)
		got, err := svc.HomeDealRows(metered, dealIDs)
		if err != nil {
			t.Fatal(err)
		}
		return meter.Cost().Statements, len(got.Deals)
	}
	small, smallRows := cost(all[:2])
	large, largeRows := cost(slices.Clone(all))
	t.Logf("two deals: %d statements for %d rows; thirty deals: %d statements for %d rows", small, smallRows, large, largeRows)
	if smallRows != 2 || largeRows != 30 {
		t.Fatalf("the rows read were %d and %d, want 2 and 30", smallRows, largeRows)
	}
	if small != large {
		t.Errorf("the read cost %d statements for two deals and %d for thirty", small, large)
	}
}
