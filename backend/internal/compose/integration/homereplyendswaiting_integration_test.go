// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A buyer's reply ends the waiting state. After "No answer" with a next try
// planned for later, the buyer's mail closes that planned try, and the seller's
// own mail does not.

import (
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
)

func (a *outcomeApp) mail(direction string, at time.Time) {
	a.t.Helper()
	body := AnyMap{
		"kind": "email", "direction": direction, "subject": "Re: lenses", "body": "Thanks, call me tomorrow instead.",
		"source": "manual", "occurred_at": at.Format(time.RFC3339),
		"links": []AnyMap{{"entity_type": "deal", "entity_id": a.deal}, {"entity_type": "contact", "entity_id": a.contact}},
	}
	if status := a.e.Call(a.t, "POST", "/v1/activities", body, nil, nil); status != http.StatusCreated {
		a.t.Fatalf("POST /activities %s = %d, want 201", direction, status)
	}
}

func TestABuyersReplyClosesThePlannedAttemptAndTheSellersOwnMailDoesNot(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	now := clocktest.Now(a.t).UTC()
	a.clock.set(now.Add(-3 * time.Hour))
	first := a.mustOutcome(a.onDeal("no_answer", nil))
	if first.Attempts != 1 || a.taskNow().IsDone != nil && *a.taskNow().IsDone {
		t.Fatalf("after No answer the attempt count is %d and the task is done %v", first.Attempts, a.taskNow().IsDone)
	}
	a.mail("outbound", now.Add(-2*time.Hour))
	if task := a.taskNow(); task.IsDone != nil && *task.IsDone {
		t.Fatal("the seller's own mail closed the planned attempt")
	}
	a.mail("inbound", now.Add(-time.Hour))
	if task := a.taskNow(); task.IsDone == nil || !*task.IsDone {
		t.Fatal("the buyer's reply left the planned attempt open")
	}
}
