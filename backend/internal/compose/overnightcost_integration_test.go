// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"fmt"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func TestOvernightEvidencePageCost(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	var keys []string
	for i := range 50 {
		deal := e.SeedDeal(t, fmt.Sprintf("Offer %d", i), e.pipeline, e.open, &e.Rep1)
		event := e.logProposal(t, deal, []string{"buyer@customer.example"})
		keys = append(keys, provenance.FollowUpSourceID(deal, event))
	}
	for range 2 {
		if err := e.reconcile(); err != nil {
			t.Fatal(err)
		}
	}
	reader := e.offerSeller()
	now := clocktest.Now(t)
	windows, err := e.Activities.ListTaskWindows(reader, activities.TaskWindowsAsked{
		Tasks:   activities.ListActivitiesInput{Kinds: []string{"task"}, OpenAndDueBy: new(now.AddDate(0, 0, 7)), ReadableOnly: true, LinkedFactsOnly: true, AsOf: &now, Limit: new(100)},
		LaterBy: now.AddDate(0, 0, 14), LaterLimit: 10,
	})
	if err != nil || len(windows.Open) != len(keys) {
		t.Fatalf("planned window: %d tasks: %v", len(windows.Open), err)
	}
	for _, task := range windows.Open {
		assertReviewTarget(t, task)
	}
	var baseline int64
	for _, size := range []int{1, 50} {
		ctx, meter := database.WithStatementMeter(reader)
		rows, _, err := e.Activities.ListActivities(ctx, activities.ListActivitiesInput{SourceSystem: new(provenance.OvernightReconcileSource), SourceIDs: keys[:size], Limit: new(100), LinkedFactsOnly: true})
		if err != nil || len(rows) != size {
			t.Fatalf("page size %d: rows %d, err %v", size, len(rows), err)
		}
		seen := map[ids.UUID]bool{}
		for _, row := range rows {
			if row.SourceActivityId == nil || seen[ids.UUID(*row.SourceActivityId)] {
				t.Fatal("missing or duplicate source")
			}
			seen[ids.UUID(*row.SourceActivityId)] = true
			assertReviewTarget(t, row)
		}
		count := meter.Cost().Statements
		t.Logf("%d reviews: %d statements, %d distinct sources", size, count, len(seen))
		if count > 5 {
			t.Fatalf("review evidence must fit the five-statement activity page, got %d", count)
		}
		if count == 0 || baseline != 0 && count != baseline {
			t.Fatalf("statement count changed from %d to %d", baseline, count)
		}
		baseline = count
	}
}

func (e *reconcileEnv) logProposal(t *testing.T, deal ids.UUID, recipients []string) ids.UUID {
	t.Helper()
	reader := e.offerSeller()
	at := clocktest.Now(t).Add(-time.Hour)
	mail, _, err := e.Activities.LogActivity(reader, activities.LogActivityInput{
		Kind: "email", Direction: new("outbound"), Subject: new("Proposal"), Body: new("Attached is our proposal."), OccurredAt: &at,
		Source: "manual", ThreadKey: ids.NewV7().String(), EmailFrom: "alias@team.example", EmailTo: recipients, Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(mail.Id)
}

func assertReviewTarget(t *testing.T, task crmcontracts.Activity) {
	t.Helper()
	m := task.FollowUpMove
	if m == nil || m.TaskId == nil || *m.TaskId != task.Id || m.ActivityId == nil || task.SourceActivityId == nil || *m.ActivityId != *task.SourceActivityId || m.Intent == nil || *m.Intent != crmcontracts.WorklistMoveIntentFollowUp || m.Basis == nil || m.Basis.SourceVersion == nil || m.TaskVersion == nil || *m.TaskVersion != *task.Version {
		if m != nil && m.Blocker != nil {
			t.Fatalf("blocked follow-up: %s", *m.Blocker)
		}
		t.Fatalf("wrong follow-up target: %+v", m)
	}
}

func TestOfferReviewChecksTheCurrentAudience(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	reader := e.offerSeller()
	for _, addresses := range [][]string{{"buyer@customer.example"}, {"buyer@customer.example", "another@customer.example"}} {
		deal := e.SeedDeal(t, "Pricing", e.pipeline, e.open, &e.Rep1)
		event := e.logProposal(t, deal, addresses)
		if len(addresses) == 1 {
			address, err := e.Activities.ReplyAddressFor(reader, ids.From[ids.ActivityKind](event), nil)
			if err != nil || address != addresses[0] {
				t.Fatalf("reply picked %q instead of the buyer: %v", address, err)
			}
		}
		if err := e.reconcile(); err != nil {
			t.Fatal(err)
		}
		rows, _, err := e.Activities.ListActivities(reader, activities.ListActivitiesInput{SourceSystem: new(provenance.OvernightReconcileSource), SourceIDs: []string{provenance.FollowUpSourceID(deal, event)}})
		if err != nil || len(rows) != 1 {
			t.Fatalf("expected one review, got %d: %v", len(rows), err)
		}
		task, err := e.Activities.GetActivity(reader, ids.From[ids.ActivityKind](ids.UUID(rows[0].Id)), storekit.LiveOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range []crmcontracts.Activity{task, rows[0]} {
			if len(addresses) == 1 {
				assertReviewTarget(t, row)
				continue
			}
			m := row.FollowUpMove
			if m == nil || m.ActivityId != nil || m.Blocker == nil || *m.Blocker != "ambiguous_recipient" {
				t.Fatalf("ambiguous mail offered: %+v", m)
			}
		}
	}
}

func TestOvernightEvidenceFromACallKeepsTheReview(t *testing.T) {
	t.Parallel()
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Renewal", e.pipeline, e.open, &e.Rep1)
	source := e.seedInteraction(t, deal, "call", "Discuss renewal", 1)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	tasks, _, err := e.Activities.ListActivities(e.offerSeller(), activities.ListActivitiesInput{SourceSystem: new(provenance.OvernightReconcileSource), SourceActivityID: new(ids.From[ids.ActivityKind](source))})
	if err != nil || len(tasks) != 1 || tasks[0].SourceActivityId == nil || ids.UUID(*tasks[0].SourceActivityId) != source || tasks[0].FollowUpMove != nil {
		t.Fatalf("a call needs its own review without an email move: %d tasks, %v", len(tasks), err)
	}
}
