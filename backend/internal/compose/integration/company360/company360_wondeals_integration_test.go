// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

// The company page lists won deals after open ones. A won row answers to the
// open list's row scope and amount masks, so it never shows what the total hides.

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// accountDeal creates a deal on the company through the deals store, so every
// later close runs the product's own stage transition.
func accountDeal(t *testing.T, e *recordfixture.Env, name string, company ids.UUID, owner ids.UUID) ids.DealID {
	t.Helper()
	pipeline, open := pipelineOf(t, e)
	companyID := ids.From[ids.CompanyKind](company)
	amount, currency := int64(100000), "EUR"
	ownerID := ids.From[ids.UserKind](owner)
	d, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Source: "manual", Name: name, PipelineID: pipeline, StageID: open,
		CompanyID: &companyID, AmountMinor: &amount, Currency: &currency, OwnerID: &ownerID,
	})
	if err != nil {
		t.Fatalf("creating %s: %v", name, err)
	}
	return ids.From[ids.DealKind](ids.UUID(d.Id))
}

// stageOf reads a stage of the default pipeline a test already seeded with
// DealFixture, which refuses to seed it a second time.
func stageOf(t *testing.T, e *recordfixture.Env, semantic string) ids.StageID {
	t.Helper()
	pipeline, err := e.Deals.DefaultPipeline(e.Admin())
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range *pipeline.Stages {
		if string(st.Semantic) == semantic {
			return ids.From[ids.StageKind](ids.UUID(st.Id))
		}
	}
	t.Fatalf("the default pipeline has no %s stage", semantic)
	return ids.StageID{}
}

func pipelineOf(t *testing.T, e *recordfixture.Env) (ids.PipelineID, ids.StageID) {
	t.Helper()
	pipeline, err := e.Deals.DefaultPipeline(e.Admin())
	if err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.PipelineKind](ids.UUID(pipeline.Id)), stageOf(t, e, "open")
}

func winDeal(t *testing.T, e *recordfixture.Env, id ids.DealID, closedOn time.Time) {
	t.Helper()
	won := stageOf(t, e, "won")
	if _, err := e.Deals.AdvanceDeal(e.Admin(), id, deals.AdvanceDealInput{
		ToStageID: won, WonWithoutContractReason: recordfixture.WonByImport(),
	}); err != nil {
		t.Fatalf("winning the deal: %v", err)
	}
	if _, err := e.Deals.CorrectCloseDay(e.Admin(), id, deals.CorrectCloseDayInput{ClosedOn: closedOn}); err != nil {
		t.Fatalf("setting the close day: %v", err)
	}
}

func loseDeal(t *testing.T, e *recordfixture.Env, id ids.DealID) {
	t.Helper()
	reason := "went with a rival"
	if _, err := e.Deals.AdvanceDeal(e.Admin(), id, deals.AdvanceDealInput{
		ToStageID: stageOf(t, e, "lost"), LostReason: &reason, LostReasonCode: new("other"),
	}); err != nil {
		t.Fatalf("losing the deal: %v", err)
	}
}

func wonRows(ctx context.Context, t *testing.T, e *recordfixture.Env, company ids.UUID) companiesapi.Company360Deals {
	t.Helper()
	view, err := company360Service(e).Assemble(ctx, ids.From[ids.CompanyKind](company))
	if err != nil || view.Deals == nil || view.Deals.Won == nil || view.Deals.WonPage == nil {
		t.Fatalf("assemble: %v, deals %+v", err, view.Deals)
	}
	return *view.Deals
}

func day(n int) time.Time {
	return time.Date(2026, 3, n, 0, 0, 0, 0, time.UTC)
}

// pairMaskedRep reads a deal through its company only where it could write
// the deal, so another team's deal is withheld from the company page.
func pairMaskedRep() principal.Permissions {
	grants := maskedRep()
	grants.FieldMasks = []principal.FieldMask{
		{Object: "deal", Field: "company_id", Condition: principal.MaskOutsideWriteAuthority},
	}
	return grants
}

func TestTheAccountListsWonDealsBesideOpenOnesAndCountsLost(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	recordfixture.DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt GmbH", nil)
	open := accountDeal(t, e, "Open", company, e.Rep1)
	won := accountDeal(t, e, "Won", company, e.Rep1)
	lost := accountDeal(t, e, "Lost", company, e.Rep1)
	archived := accountDeal(t, e, "Archived won", company, e.Rep1)
	winDeal(t, e, won, day(10))
	loseDeal(t, e, lost)
	winDeal(t, e, archived, day(11))
	if _, err := e.Deals.ArchiveDeal(e.Admin(), archived, nil); err != nil {
		t.Fatalf("archiving: %v", err)
	}

	section := wonRows(e.Admin(), t, e, company)
	if len(section.Data) != 1 || ids.UUID(section.Data[0].DealId) != open.UUID {
		t.Errorf("open list = %+v, want only the open deal", section.Data)
	}
	if len(*section.Won) != 1 || ids.UUID((*section.Won)[0].DealId) != won.UUID {
		t.Fatalf("won list = %+v, want only the live won deal", *section.Won)
	}
	if got := (*section.Won)[0].ClosedAt; got == nil || !got.Equal(day(10).Add(12*time.Hour)) {
		t.Errorf("closed_at = %v, want midday of the corrected close day", got)
	}
	if section.LostCount != 1 {
		t.Errorf("lost_count = %d, want 1", section.LostCount)
	}
	if section.ListOpenable == nil || !*section.ListOpenable {
		t.Error("an unbounded reader should be offered the deals list link")
	}
}

func TestWonDealsComeNewestCloseFirst(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	recordfixture.DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt GmbH", nil)
	first := accountDeal(t, e, "Closed first", company, e.Rep1)
	last := accountDeal(t, e, "Closed last", company, e.Rep1)
	middle := accountDeal(t, e, "Closed between", company, e.Rep1)
	winDeal(t, e, first, day(2))
	winDeal(t, e, last, day(20))
	winDeal(t, e, middle, day(9))

	var got []ids.UUID
	for _, d := range *wonRows(e.Admin(), t, e, company).Won {
		got = append(got, ids.UUID(d.DealId))
	}
	want := []ids.UUID{last.UUID, middle.UUID, first.UUID}
	if !slices.Equal(got, want) {
		t.Errorf("won order = %v, want newest close first %v", got, want)
	}
}

func TestMoreWonDealsThanTheSectionHoldsAreCutAndFlagged(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	recordfixture.DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt GmbH", nil)
	for i := range 26 {
		winDeal(t, e, accountDeal(t, e, fmt.Sprintf("Won %02d", i), company, e.Rep1), day(1).AddDate(0, 0, i))
	}

	section := wonRows(e.Admin(), t, e, company)
	if len(*section.Won) != 25 || !section.WonPage.HasMore {
		t.Errorf("won list holds %d rows, has_more %v; want 25 and true", len(*section.Won), section.WonPage.HasMore)
	}
	if got := (*section.Won)[0].Name; got != "Won 25" {
		t.Errorf("first won row = %q, want the newest close, Won 25", got)
	}
}

func TestAReopenedWonDealLeavesTheWonList(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	recordfixture.DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt GmbH", nil)
	id := accountDeal(t, e, "Won then reopened", company, e.Rep1)
	winDeal(t, e, id, day(5))
	if _, err := e.Deals.AdvanceDeal(e.Admin(), id, deals.AdvanceDealInput{ToStageID: stageOf(t, e, "open")}); err != nil {
		t.Fatalf("reopening: %v", err)
	}

	section := wonRows(e.Admin(), t, e, company)
	if len(*section.Won) != 0 || len(section.Data) != 1 {
		t.Errorf("won %d, open %d; want the reopened deal listed as open only", len(*section.Won), len(section.Data))
	}
}

func TestAWonDealOutsideTheReadersRowsIsNeitherListedNorSummed(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	recordfixture.DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt GmbH", nil)
	mine := accountDeal(t, e, "Mine", company, e.Rep1)
	theirs := accountDeal(t, e, "Theirs", company, e.Rep3)
	winDeal(t, e, mine, day(5))
	winDeal(t, e, theirs, day(6))

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, pairMaskedRep())
	section := wonRows(rep, t, e, company)
	won := *section.Won
	if len(won) != 1 || ids.UUID(won[0].DealId) != mine.UUID {
		t.Errorf("won list = %+v, want only the reader's own deal", won)
	}
	if got := section.WonLifetime.AmountMinor; got == nil || *got != 100000 {
		t.Errorf("won_lifetime = %v, want 100000", got)
	}
	if section.ListOpenable == nil || *section.ListOpenable {
		t.Error("a role that masks company_id must not be offered the deals list link")
	}
}

func TestAMaskedAmountStaysEmptyOnTheWonRow(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company, mine, theirs := seedTwoPricedDeals(t, e, "won")

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, maskedRep())
	section := wonRows(rep, t, e, company)
	seen := map[ids.UUID]*int64{}
	for _, d := range *section.Won {
		var amount *int64
		if d.Amount != nil {
			amount = d.Amount.AmountMinor
		}
		seen[ids.UUID(d.DealId)] = amount
	}
	if own, ok := seen[mine]; !ok || own == nil || *own != maskedDealAmount {
		t.Errorf("the reader's own won row = %v, want %d", own, maskedDealAmount)
	}
	other, ok := seen[theirs]
	if !ok {
		t.Fatal("another team's won deal vanished from the list; a masked deal keeps its name")
	}
	if other != nil {
		t.Errorf("another team's won amount reached the list as %d", *other)
	}
}

func TestACompanyWithNoDealsSendsEmptyDealLists(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	recordfixture.DealFixture(t, e)
	company := e.SeedCompany(t, "Brandt GmbH", nil)

	section := wonRows(e.Admin(), t, e, company)
	if section.Data == nil || *section.Won == nil {
		t.Errorf("open %v, won %v; want empty lists, which the client reads as no deals", section.Data, *section.Won)
	}
}
