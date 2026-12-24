// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The cost of the lead part of GET /home/deals in statements and exchanges.
// The seller owns 2 and then 100 open leads while 100 more wait unassigned and
// overdue. The count must stay inside the budget. It must not grow with the
// number of leads.

import (
	"fmt"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The lead part may run at most this many statements. The issue asked for 4. Three
// are the transaction framing every stage pays, and the reply-clock setting read,
// the mail identity read and the lead read follow. The count stays flat in leads.
const homeLeadStatementBudget = 7

// leadPartCost reads Home as the seller and returns what the lead rows stage cost.
func (w *leadWorld) leadPartCost(t *testing.T) attention.StageCost {
	t.Helper()
	svc := compose.NewAttentionService(w.e.Pool, approvals.NewService(w.e.DB()), func() time.Time { return w.now })
	ctx := w.seller(w.e.Rep1)
	if _, err := svc.HomeDeals(ctx); err != nil {
		t.Fatal(err)
	}
	database.ForgetInstallationProof(w.e.Pool)
	ctx, _ = database.WithStatementMeter(ctx)
	ctx, log := attention.WithStageCostLog(ctx)
	if _, err := svc.HomeDeals(ctx); err != nil {
		t.Fatal(err)
	}
	for key, c := range log.Costs() {
		t.Logf("stage %s: %d statements, %d exchanges", key.Stage, c.Statements, c.Exchanges)
	}
	cost, ok := log.Costs()[attention.StageKey{Read: attention.ReadHomeDeals, Stage: "home_lead_rows"}]
	if !ok {
		t.Fatalf("the read has no home_lead_rows stage: %v", log.Costs())
	}
	return cost
}

// grownLeads seeds n owned leads, each with an open task, and 100 overdue pool leads.
func (w *leadWorld) grownLeads(t *testing.T, owned int) {
	t.Helper()
	due := w.now.Add(time.Hour)
	for i := range owned {
		id := w.lead(fmt.Sprintf("Owned %03d", i), &w.e.Rep1, 10+i%40, i%100)
		if _, _, err := w.e.Activities.LogActivity(w.e.Admin(), activities.LogActivityInput{
			Kind: "task", Subject: new("Call"), DueAt: &due, AssigneeID: new(ids.From[ids.UserKind](w.e.Rep1)),
			Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: id}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 100 {
		w.lead(fmt.Sprintf("Pool %03d", i), nil, 70+i, 50)
	}
}

func TestHomeLeadRowsStayInsideTheStatementBudgetWhateverTheNumberOfLeads(t *testing.T) {
	t.Parallel()
	costs := map[int]attention.StageCost{}
	for _, n := range []int{2, 100} {
		w := newLeadWorld(t)
		w.grownLeads(t, n)
		// Without statistics the lead read can pass its statement timeout, and the retry counts as one more statement.
		if _, err := w.owner.Exec(t.Context(), "ANALYZE lead, activity, activity_link, activity_participant"); err != nil {
			t.Fatal(err)
		}
		costs[n] = w.leadPartCost(t)
		t.Logf("%d owned leads and 100 pool leads: %d statements, %d exchanges, %.3fs in the database",
			n, costs[n].Statements, costs[n].Exchanges, costs[n].DB.Sum())
		// A failed read also pays its rollback, so its count says nothing of the read.
		if costs[n].Failed > 0 {
			t.Errorf("%d owned leads: %d lead statements failed; one the lane budget cancels is too slow, not one too many",
				n, costs[n].Failed)
		}
		if costs[n].Statements > homeLeadStatementBudget {
			t.Errorf("%d owned leads: %d statements, budget %d", n, costs[n].Statements, homeLeadStatementBudget)
		}
	}
	if costs[2].Failed+costs[100].Failed > 0 {
		return
	}
	if costs[100].Statements > costs[2].Statements || costs[100].Exchanges > costs[2].Exchanges {
		t.Errorf("the cost grows with the leads: 2 owned = %+v, 100 owned = %+v", costs[2], costs[100])
	}
}
