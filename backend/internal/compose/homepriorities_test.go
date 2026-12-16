// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

func TestPersonalReviewNeverConvertsAnInternalCheckIntoBuyerOutreach(t *testing.T) {
	t.Parallel()
	check := crmcontracts.HomeDealRow{Id: openapi_types.UUID{1}, CountsForToday: true, Action: &crmcontracts.HomeDealAction{Kind: crmcontracts.HomeDealActionKindEmail}, Contact: &crmcontracts.HomeDealContact{}}
	first := reviewKey(check)
	input := homereview.Result{At: signalsNow, First: first, Revision: "revision", Partial: true, Decisions: []homereview.Decision{{ID: first, Action: "check", Why: "Check with the owner first."}}}
	priorities := personalPriorities(input, true)
	priorities.describe(&check)
	if check.CountsForToday || check.Contact != nil || check.Action != nil || check.Sentence.Text != input.Decisions[0].Why {
		t.Fatalf("internal check offered the wrong contact: %+v", check)
	}
	if priorities.review.First == nil || *priorities.review.First != first || priorities.review.Coverage != crmcontracts.HomeReviewCoveragePartial {
		t.Fatalf("first action or coverage was lost: %+v", priorities.review)
	}
	rows := []crmcontracts.HomeDealRow{{Id: openapi_types.UUID{2}}, check}
	priorities.order(rows)
	if rows[0].Id != check.Id || rows[1].Rank != 1 {
		t.Fatal("unassessed work hid the priority")
	}
	unavailable := personalPriorities(input, false).review
	if unavailable.First != nil || len(unavailable.Decisions) > 0 || unavailable.Coverage != crmcontracts.HomeReviewCoverageUnavailable {
		t.Fatalf("missing access revived old advice: %+v", unavailable)
	}
}

func TestPersonalReviewPreservesIndependentTaskAndHonoursPause(t *testing.T) {
	t.Parallel()
	row := crmcontracts.HomeDealRow{Id: openapi_types.UUID{1}, CountsForToday: true}
	input := homereview.Result{At: signalsNow, Decisions: []homereview.Decision{{ID: reviewKey(row), Action: "wait", Why: "The buyer asked to wait."}}}
	priorities := personalPriorities(input, true)
	task := row
	task.Action = &crmcontracts.HomeDealAction{Kind: crmcontracts.HomeDealActionKindOpenTask, TaskId: &openapi_types.UUID{2}}
	priorities.describe(&task)
	if !task.CountsForToday || task.Action == nil || task.Sentence.Text != "" {
		t.Fatal("waiting on a deal suppressed or rewrote a different obligation")
	}
	priorities.describe(&row)
	if row.CountsForToday || row.State != crmcontracts.HomeDealRowStateWaiting {
		t.Fatal("waiting work is still active")
	}
	row.PauseEndsAt = &signalsNow
	row.Sentence.Text = "Paused"
	priorities.describe(&row)
	if row.Sentence.Text != "Paused" {
		t.Fatal("personal review replaced a pause")
	}
}
