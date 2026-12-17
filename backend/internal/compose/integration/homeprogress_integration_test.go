// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"maps"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

func TestHomeReportsOnlyRecordedMilestonesOfTheReaderWithoutGrantingAI(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	deal, contract, _, won := dealWithSignedDraft(t, e)
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return clocktest.Now(t).Add(time.Hour) })
	progress := func(reader ids.UUID) []crmcontracts.HomeMilestone {
		t.Helper()
		out, err := svc.HomeDeals(e.As(reader, []ids.UUID{e.Team1}, AdminPerms))
		if err != nil {
			t.Fatal(err)
		}
		if out.Review == nil || out.Review.Coverage != crmcontracts.HomeReviewCoverageUnavailable || len(out.Review.Decisions) != 0 {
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
	if _, err := e.Deals.AdvanceDeal(e.Admin(), ids.From[ids.DealKind](deal), deals.AdvanceDealInput{ToStageID: won}); err != nil {
		t.Fatal(err)
	}
	got := progress(e.Rep1)
	if len(got) != 1 || ids.UUID(got[0].RecordId) != deal || got[0].RecordName == nil || *got[0].RecordName == "" || got[0].RecordType != "deal" || got[0].Kind != crmcontracts.HomeMilestoneKindWon {
		t.Fatalf("win missing: %+v", got)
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
	if len(got) != 1 || got[0].RecordName == nil || *got[0].RecordName != "Ari" || got[0].RecordType != "lead" || ids.UUID(got[0].RecordId) != ids.UUID(lead.Id) || got[0].Kind != crmcontracts.HomeMilestoneKindQualified {
		t.Fatalf("qualification missing: %+v", got)
	}
	if again := progress(e.Rep1); len(again) != 1 || again[0].Kind != crmcontracts.HomeMilestoneKindWon {
		t.Fatalf("another reader received lead credit: %+v", again)
	}
	perms := AdminPerms
	perms.Objects = maps.Clone(AdminPerms.Objects)
	delete(perms.Objects, "deal")
	restricted := func() []crmcontracts.HomeMilestone {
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
	delete(perms.Objects, "lead")
	if events := restricted(); len(events) != 0 {
		t.Fatalf("milestones without either grant: %+v", events)
	}
}
