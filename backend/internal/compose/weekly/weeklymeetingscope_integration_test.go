// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package weekly

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// Two contacts at a meeting nobody judged make no deal multi-threaded.
func TestTheScorecardCountsNoThreadFromAnUnjudgedMeeting(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	pipeline, stage, _ := recordfixture.DealFixture(t, e)
	deal, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{Name: "Account plan", PipelineID: pipeline, StageID: stage, Source: "manual", OwnerID: new(ids.From[ids.UserKind](e.Rep1))})
	if err != nil {
		t.Fatal(err)
	}
	ada := e.SeedThreadContact(t, "Ada Buyer", "ada@buyer.test")
	bo := e.SeedThreadContact(t, "Bo Buyer", "bo@buyer.test")
	at := clocktest.Now(t).Add(-time.Hour)
	meeting := recordfixture.CalendarMeeting{
		Event: "roundtable-" + ids.NewV7().String(), At: at,
		Links: []datasource.EntityRef{
			{Type: datasource.EntityDeal, ID: ids.UUID(deal.Id)},
			{Type: datasource.EntityContact, ID: ada.UUID},
			{Type: datasource.EntityContact, ID: bo.UUID},
		},
	}.Capture(t, e)
	threaded := func() int {
		var n int
		if err := e.DB().Tx(e.Admin(), func(tx pgx.Tx) error {
			block, err := scoreDeals(e.Admin(), tx, e.Rep1, at.AddDate(0, 0, -7), at.Add(24*time.Hour))
			if err == nil && block != nil {
				n = block.MultiThreaded
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := threaded(); n != 0 {
		t.Errorf("multi-threaded deals = %d on an unjudged meeting, want 0", n)
	}
	if _, err := e.Activities.SetDealRelevance(e.Admin(), ids.From[ids.ActivityKind](meeting), ids.UUID(deal.Id), relstrength.DealRelevant); err != nil {
		t.Fatalf("marking the meeting: %v", err)
	}
	if n := threaded(); n != 1 {
		t.Errorf("multi-threaded deals = %d once the meeting is about the deal, want 1", n)
	}
}
