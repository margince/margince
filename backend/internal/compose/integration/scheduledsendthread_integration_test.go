// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Several replies of one conversation reach the send check at the same moment,
// as the bulk Reschedule sends them. The check takes the conversation's lock,
// and a request that meets it held must wait its turn instead of answering 503.

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// sameThreadRequests is how many requests the Scheduled messages page has in
// flight at once.
const sameThreadRequests = 4

// setupOneThread is a rep with a live deal and one captured mail to answer.
func setupOneThread(t *testing.T) *preflightEnv {
	t.Helper()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	arrived := clocktest.Now(t).UTC().Add(-time.Hour)
	p.activityID = p.theyWrite(t, inbound{dated: arrived, arrived: arrived, authenticated: true}).String()
	return p
}

// onTheDeal names the deal as evidence. The check locks that deal, which gives
// the test a place to stop every request inside the check.
func (p *preflightEnv) onTheDeal() AnyMap {
	return AnyMap{"communication_context": "active_deal_followup", "evidence": AnyMap{"deal_id": p.dealID}}
}

// atOnce stops every request inside the send check, on the deal's row or behind
// the request that waits there. Then it lets them all go and returns the status
// each one answered.
func (p *preflightEnv) atOnce(t *testing.T, request func(i int) int) []int {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	barrier, err := testworkspace.FreshOwnerConn(t).Begin(ctx)
	if err != nil {
		t.Fatalf("opening the barrier: %v", err)
	}
	if _, err := barrier.Exec(ctx, `SELECT 1 FROM deal WHERE id = $1 FOR UPDATE`, p.dealID); err != nil {
		t.Fatalf("holding the deal: %v", err)
	}
	statuses := make([]int, sameThreadRequests)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() { statuses[i] = request(i) })
	}
	probe := testworkspace.FreshOwnerConn(t)
	for parked := 0; parked < sameThreadRequests; {
		if parked, err = testdb.QueuedAnywhere(ctx, probe); err != nil {
			t.Fatalf("waiting for %d parked requests: %v", sameThreadRequests, err)
		}
	}
	if err := barrier.Rollback(ctx); err != nil {
		t.Fatalf("releasing the barrier: %v", err)
	}
	wg.Wait()
	return statuses
}

func assertEveryStatus(t *testing.T, statuses []int, want int) {
	t.Helper()
	for i, status := range statuses {
		if status != want {
			t.Errorf("request %d → %d, want %d; all answered %v", i, status, want, statuses)
		}
	}
}

// Mutation: drop the thread wait and the lock-cycle retry from the consent
// preview, and all but the first move answer 503.
func TestScheduledRepliesOfOneThreadMoveTogether(t *testing.T) {
	t.Parallel()
	p := setupOneThread(t)
	waiting := make([]ids.UUID, sameThreadRequests)
	versions := make([]int64, sameThreadRequests)
	for i := range waiting {
		waiting[i] = p.scheduleClaiming(t, p.onTheDeal())
		versions[i] = p.rowVersion(t, waiting[i])
	}
	moved := AnyMap{
		"scheduled_at": clocktest.Now(t).Add(5 * time.Hour).UTC().Format(time.RFC3339),
		"scheduled_tz": "Europe/Berlin",
	}

	assertEveryStatus(t, p.atOnce(t, func(i int) int {
		return p.Call(t, "PATCH", "/v1/scheduled-sends/"+waiting[i].String(), moved,
			map[string]string{"If-Match": strconv.FormatInt(versions[i], 10)}, nil)
	}), http.StatusOK)

	for i, id := range waiting {
		if got := p.rowVersion(t, id); got != versions[i]+1 {
			t.Errorf("message %d is at version %d, want %d: it was not moved exactly once", i, got, versions[i]+1)
		}
	}
}

// Scheduling a new reply asks the same check, so it meets the same lock.
func TestNewRepliesOfOneThreadAreScheduledTogether(t *testing.T) {
	t.Parallel()
	p := setupOneThread(t)
	body := p.scheduleBody(clocktest.Now(t).Add(2*time.Hour), p.onTheDeal())

	assertEveryStatus(t, p.atOnce(t, func(int) int {
		return p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email", body, nil, nil)
	}), http.StatusCreated)

	if got := p.countScheduled(t); got != sameThreadRequests {
		t.Errorf("%d messages are scheduled, want %d", got, sameThreadRequests)
	}
}

// Sending now asks the same check, then takes the conversation's lock again in
// the transaction that writes the message.
func TestRepliesOfOneThreadAreSentTogether(t *testing.T) {
	t.Parallel()
	p := setupOneThread(t)
	body := p.scheduleBody(time.Time{}, p.onTheDeal())

	assertEveryStatus(t, p.atOnce(t, func(int) int {
		return p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email", body, nil, nil)
	}), http.StatusAccepted)

	if got := p.stagedDeliveries(t); got != sameThreadRequests {
		t.Errorf("%d deliveries are staged, want %d", got, sameThreadRequests)
	}
}
