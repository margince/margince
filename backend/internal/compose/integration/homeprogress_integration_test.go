// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestHomeReportsOnlyRecordedWinsOfTheReaderWithoutGrantingAI(t *testing.T) {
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
	if len(got) != 1 || ids.UUID(got[0].DealId) != deal || got[0].Kind != crmcontracts.HomeMilestoneKindWon {
		t.Fatalf("win missing: %+v", got)
	}
	if len(progress(e.Rep2)) != 0 {
		t.Fatal("another reader received personal credit")
	}
	again := progress(e.Rep1)
	if len(again) != 1 || again[0].EventId != got[0].EventId {
		t.Fatal("a page refresh minted a different event")
	}
}
