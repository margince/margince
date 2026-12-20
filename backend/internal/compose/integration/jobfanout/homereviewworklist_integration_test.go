// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
)

// Home and the Worklist read one personal review. A paused first deal gives up
// its place on Home, so it must not keep the top of the Worklist either.
func TestTheWorklistDropsAPausedFirstDealAsHomeDoes(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	setReviewHours(t, re)
	now := time.Date(2026, time.January, 4, 18, 30, 0, 0, time.UTC)
	stages := apptest.DiscoverSeededPipeline(t, re.AppEnv)
	apptest.CreateOpenDeal(t, re.AppEnv, stages)
	var second crmcontracts.Deal
	if status := re.Call(t, http.MethodPost, "/v1/deals", integration.AnyMap{"name": "Birch renewal", "pipeline_id": stages.PipelineID, "stage_id": stages.Open, "source": "manual"}, nil, &second); status != http.StatusCreated {
		t.Fatalf("create second deal returned %d", status)
	}
	// A close date in the past puts both deals in the Worklist's at-risk lane.
	// The create refuses a past date, so it is set in the table.
	if _, err := re.Owner.Exec(re.wsCtx, `UPDATE deal SET expected_close_date = $1 WHERE status = 'open'`, clocktest.Now(t).AddDate(0, 0, -3).Format(time.DateOnly)); err != nil {
		t.Fatal(err)
	}
	if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/home_review", integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("Home review permission returned %d", status)
	}
	re.brain.Script(`{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Call about the first deal.","review":""},{"id":"f2","action":"act","why":"Call about the second deal.","review":""}]}}`)
	if err := re.svc.Tick(re.wsCtx, now); err != nil {
		t.Fatal(err)
	}
	var before crmcontracts.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &before); status != http.StatusOK || before.Review == nil || before.Review.First == nil {
		t.Fatalf("Home returned %d with review %+v", status, before.Review)
	}
	first := strings.TrimPrefix(*before.Review.First, "deal:")
	if order, _ := worklistDealOrder(t, re); order[0] != first {
		t.Fatalf("before the pause the Worklist does not lead with the reviewed first deal %s", first)
	}

	until := clocktest.Now(t).AddDate(0, 0, 30).Format(time.DateOnly)
	if status := re.Call(t, http.MethodPatch, "/v1/deals/"+first, integration.AnyMap{"wait_until": until}, nil, nil); status != http.StatusOK {
		t.Fatalf("pausing the first deal returned %d", status)
	}

	var home crmcontracts.HomeDeals
	if status := re.Call(t, http.MethodGet, "/v1/home/deals", nil, nil, &home); status != http.StatusOK {
		t.Fatalf("Home returned %d", status)
	}
	homeOrder := make([]string, len(home.Deals))
	for _, row := range home.Deals {
		homeOrder[row.Rank] = row.Id.String()
	}
	if homeOrder[0] == first {
		t.Fatalf("Home still ranks the paused first deal on top: %v", homeOrder)
	}
	if got, decidedBy := worklistDealOrder(t, re); got[0] == first {
		t.Fatalf("the Worklist ranks the paused first deal %s on top (%v, decided by %q) while Home ranks %v", first, got, decidedBy, homeOrder)
	}
}

// worklistDealOrder is the order of the reader's at-risk deal rows on their own
// Worklist, and the comparator that put the top row above the next.
func worklistDealOrder(t *testing.T, re *runnerEnv) ([]string, crmcontracts.WorklistComparisonComparator) {
	t.Helper()
	var day crmcontracts.Worklist
	if status := re.Call(t, http.MethodGet, "/v1/worklist?scope=mine&filter=deals_at_risk&limit=50", nil, nil, &day); status != http.StatusOK {
		t.Fatalf("Worklist returned %d", status)
	}
	var order []string
	var decidedBy crmcontracts.WorklistComparisonComparator
	for _, row := range day.Queue {
		if row.Subject != nil && row.Subject.Type == "deal" {
			if order == nil && row.AboveNext != nil {
				decidedBy = row.AboveNext.Comparator
			}
			order = append(order, row.Subject.Id.String())
		}
	}
	if len(order) != 2 {
		t.Fatalf("want both at-risk deals on the Worklist, got %d rows: %+v", len(order), day.Queue)
	}
	return order, decidedBy
}
