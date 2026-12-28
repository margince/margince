// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"maps"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

func TestHomeReportsOnlyRecordedMilestonesOfTheReaderWithoutGrantingAI(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	deal, contract, _, won := dealWithSignedDraft(t, e)
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return clocktest.Now(t).Add(time.Hour) })
	progress := func(reader ids.UUID) []briefapi.HomeMilestone {
		t.Helper()
		out, err := svc.HomeDeals(e.As(reader, []ids.UUID{e.Team1}, AdminPerms))
		if err != nil {
			t.Fatal(err)
		}
		if out.Review == nil || out.Review.Coverage != briefapi.HomeReviewCoverageUnavailable || len(out.Review.Decisions) != 0 {
			t.Fatalf("ungranted assessment: %+v", out.Review)
		}
		if out.Progress == nil {
			t.Fatalf("progress unavailable: %+v", out.Sections)
		}
		return *out.Progress
	}
	if _, err := e.Contracts.ChangeStatus(e.Admin(), ids.From[ids.ContractKind](contract), contracts.StatusActive, nil); err != nil {
		t.Fatal(err)
	}
	if len(progress(e.Rep1)) != 0 {
		t.Fatal("signing a document alone is not a win")
	}
	if _, err := e.Deals.UpdateDeal(e.Admin(), ids.From[ids.DealKind](deal), deals.UpdateDealInput{AmountMinor: new(int64(725000)), Currency: new("EUR")}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Deals.AdvanceDeal(e.Admin(), ids.From[ids.DealKind](deal), deals.AdvanceDealInput{ToStageID: won}); err != nil {
		t.Fatal(err)
	}
	got := progress(e.Rep1)
	if len(got) != 1 || ids.UUID(got[0].RecordId) != deal || got[0].RecordName == nil || *got[0].RecordName == "" || got[0].RecordType != "deal" || got[0].Kind != briefapi.HomeMilestoneKindWon {
		t.Fatalf("win missing: %+v", got)
	}
	if got[0].AmountMinor == nil || *got[0].AmountMinor != 725000 || got[0].Currency == nil || *got[0].Currency != "EUR" || got[0].FromStage == nil || got[0].ToStage == nil || *got[0].FromStage == *got[0].ToStage {
		t.Fatalf("win lacks recorded value or stages: %+v", got)
	}
	if len(progress(e.Rep2)) != 0 {
		t.Fatal("another reader received personal credit")
	}
	again := progress(e.Rep1)
	if len(again) != 1 || again[0].EventId != got[0].EventId {
		t.Fatal("a page refresh minted a different event")
	}

	lead, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{
		Source: "manual", OwnerID: userIDPtr(&e.Rep2), FullName: new("Ari"), CompanyName: new("Buyer"), Email: new("ari@buyer.test"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := progress(e.Rep2); len(got) != 0 {
		t.Fatalf("creating a lead is not a qualification: %+v", got)
	}
	choice := datasource.PromotionDealChoice{CreateCompany: true, Deal: &datasource.PromotionNewDeal{Name: "Service renewal"}}
	if _, _, err := compose.NewProvider(e.Pool).PromoteLead(e.Admin(), ids.UUID(lead.Id), "human_qualify", nil, nil, choice); err != nil {
		t.Fatal(err)
	}
	got = progress(e.Rep2)
	if len(got) != 1 || got[0].RecordName == nil || *got[0].RecordName != "Ari" || got[0].RecordType != "lead" || ids.UUID(got[0].RecordId) != ids.UUID(lead.Id) || got[0].Kind != briefapi.HomeMilestoneKindQualified {
		t.Fatalf("qualification missing: %+v", got)
	}
	if got[0].FromStage != nil || got[0].ToStage != nil || got[0].AmountMinor != nil || got[0].Currency != nil {
		t.Fatal("a lead qualification exposed deal information")
	}
	if again := progress(e.Rep1); len(again) != 1 || again[0].Kind != briefapi.HomeMilestoneKindWon {
		t.Fatalf("another reader received lead credit: %+v", again)
	}
	perms := AdminPerms
	perms.Objects = maps.Clone(AdminPerms.Objects)
	delete(perms.Objects, "deal")
	restricted := func() []briefapi.HomeMilestone {
		t.Helper()
		out, err := svc.HomeDeals(e.As(e.Rep2, []ids.UUID{e.Team1}, perms))
		if err != nil || len(out.Deals) != 0 || out.Progress == nil {
			t.Fatalf("lead reader got %d deals and progress %+v: %v", len(out.Deals), out.Progress, err)
		}
		return *out.Progress
	}
	if events := restricted(); len(events) != 1 || events[0].EventId != got[0].EventId {
		t.Fatalf("lead-only reader lost qualification: %+v", events)
	}
	companyOnly, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{
		Source: "manual", OwnerID: userIDPtr(&e.Rep1), CompanyName: new("West Workshops"), Email: new("owner@workshops.test"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := compose.NewProvider(e.Pool).PromoteLead(e.Admin(), ids.UUID(companyOnly.Id), "human_qualify", nil, nil, choice); err != nil {
		t.Fatal(err)
	}
	recap := progress(e.Rep1)
	if len(recap) != 2 || recap[0].Kind != briefapi.HomeMilestoneKindWon || recap[1].Kind != briefapi.HomeMilestoneKindQualified || recap[1].RecordName == nil || *recap[1].RecordName != "West Workshops" {
		t.Fatalf("win must stay above a more recent qualification, named after the company when the lead has no name: %+v", recap)
	}
	delete(perms.Objects, "lead")
	if events := restricted(); len(events) != 0 {
		t.Fatalf("milestones without either grant: %+v", events)
	}
}

func TestHomeProgressKeepsTheRecordedSellerAndPriceWhileTheEventIsVisible(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	pipeline, first, _ := DealFixture(t, e)
	p, err := e.Deals.DefaultPipeline(e.Admin())
	if err != nil {
		t.Fatal(err)
	}
	var open []commonapi.Stage
	for _, stage := range *p.Stages {
		if stage.Semantic == "open" {
			open = append(open, stage)
		}
	}
	if len(open) < 2 {
		t.Fatal("expected two open stages")
	}
	id := ids.From[ids.DealKind](e.SeedDeal(t, "Workshop", pipeline, first, &e.Rep1))
	edit := func(in deals.UpdateDealInput) {
		t.Helper()
		if _, err := e.Deals.UpdateDeal(e.Admin(), id, in); err != nil {
			t.Fatal(err)
		}
	}
	edit(deals.UpdateDealInput{AmountMinor: new(int64(450000)), Currency: new("EUR")})
	if _, err := e.Deals.AdvanceDeal(e.Admin(), id, deals.AdvanceDealInput{ToStageID: ids.From[ids.StageKind](ids.UUID(open[1].Id))}); err != nil {
		t.Fatal(err)
	}
	now := clocktest.Now(t).Add(time.Hour)
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
	progress := func(user ids.UUID, perms principal.Permissions) []briefapi.HomeMilestone {
		t.Helper()
		out, err := svc.HomeDeals(e.As(user, []ids.UUID{e.Team1}, perms))
		if err != nil || out.Progress == nil {
			t.Fatalf("missing recap %v, %v", out.Sections, err)
		}
		return *out.Progress
	}
	edit(deals.UpdateDealInput{AmountMinor: new(int64(999999)), OwnerID: userIDPtr(&e.Rep2)})
	got := progress(e.Rep1, AdminPerms)
	if len(got) != 1 || got[0].Kind != briefapi.HomeMilestoneKindAdvanced || got[0].AmountMinor == nil || *got[0].AmountMinor != 450000 || got[0].FromStage == nil || *got[0].FromStage != open[0].Name || got[0].ToStage == nil || *got[0].ToStage != open[1].Name {
		t.Fatalf("advance must preserve event owner and value: %+v", got)
	}
	checkStage := func(perms principal.Permissions, masked bool) {
		t.Helper()
		ctx := e.As(e.Rep2, []ids.UUID{e.Team1}, perms)
		var row *deals.HomeDeal
		if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
			var err error
			row, err = e.Deals.HomeDealTx(ctx, tx, e.Rep2, "EUR", id.UUID)
			return err
		}); err != nil || row == nil {
			t.Fatalf("deal evidence: %v, %v", row, err)
		}
		if masked {
			if row.StageLabel != "" || row.StageEnteredAt != nil {
				t.Fatalf("masked stage leaked: %+v", row)
			}
		} else if row.StageLabel != open[1].Name || row.StageEnteredAt == nil || !row.StageEnteredAt.Equal(got[0].OccurredAt) {
			t.Fatalf("stage evidence must use the advance: %+v", row)
		}
	}
	checkStage(AdminPerms, false)
	if got := progress(e.Rep2, AdminPerms); len(got) != 0 {
		t.Fatalf("reassignment manufactured a milestone: %+v", got)
	}
	for _, field := range []string{"amount_minor", "currency", "stage_id"} {
		masked := RepPerms
		masked.FieldMasks = []principal.FieldMask{{Object: "deal", Field: field, Condition: principal.MaskAlways}}
		got := progress(e.Rep1, masked)
		if field == "stage_id" {
			checkStage(masked, true)
			if len(got) > 0 {
				t.Fatalf("revealed a masked stage: %+v", got)
			}
		} else if len(got) != 1 || got[0].AmountMinor != nil || got[0].Currency != nil {
			t.Fatalf("%s mask did not protect the amount and currency together: %+v", field, got)
		}
	}
	own := RepPerms
	own.RowScope = principal.RowScopeOwn
	own.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskOutsideWriteAuthority}}
	if got := progress(e.Rep1, own); len(got) != 1 || got[0].AmountMinor != nil || got[0].Currency != nil {
		t.Fatalf("a reassignment out of write scope must remove conditional access to the recorded amount: %+v", got)
	}
	now = now.AddDate(0, 0, 7)
	if got := progress(e.Rep1, AdminPerms); len(got) != 0 {
		t.Fatalf("previous week's movement returned again: %+v", got)
	}
	now = now.AddDate(0, 0, -7)
	if _, err := e.Deals.AdvanceDeal(e.Admin(), id, deals.AdvanceDealInput{ToStageID: first}); err != nil {
		t.Fatal(err)
	}
	if len(progress(e.Rep1, AdminPerms)) > 0 || len(progress(e.Rep2, AdminPerms)) > 0 {
		t.Fatal("a backward move cannot sustain or create a milestone")
	}
}
