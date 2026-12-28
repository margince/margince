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

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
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

// atOnce holds every request inside the send check until all of them are in it.
// Without that a fast one is done before the next starts, and none collides.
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

// A due message holds its own row while it fires, and a cancel or a move needs
// that row. So a fire that meets a busy thread ends its attempt, and the next
// one sends the message.
//
// Mutation: drop WithoutThreadQueue from FireScheduledSend, and the fire waits
// for the thread until its statement times out.
func TestAFireThatMeetsABusyThreadLeavesTheMessageForTheNextAttempt(t *testing.T) {
	t.Parallel()
	p := setupOneThread(t)
	id := p.scheduleClaiming(t, p.onTheDeal())
	p.makeDue(t, id)

	owner := testworkspace.FreshOwnerConn(t)
	holder, err := owner.Begin(t.Context())
	if err != nil {
		t.Fatalf("opening the holder: %v", err)
	}
	if _, err := storekit.LockActivityThreadTx(t.Context(), holder, uuidOf(t, p.activityID)); err != nil {
		t.Fatalf("holding the thread: %v", err)
	}
	err = compose.DriveScheduledSendForTest(t.Context(), p.Pool, p.workspaceID(t), id, compose.SendOrigin{PublicBaseURL: preflightBaseURL})
	if !storekit.IsLockCycle(err) {
		t.Errorf("firing on a busy thread → %v, want the conflict that has the job try again", err)
	}
	if status, _ := p.scheduledStatus(t, id); status != activities.ScheduledStatusScheduled {
		t.Errorf("the message reads %q after the attempt, want it still scheduled", status)
	}
	if err := holder.Rollback(t.Context()); err != nil {
		t.Fatalf("releasing the thread: %v", err)
	}

	p.fire(t, id)
	if !p.sent(t, id) {
		t.Error("the message was not sent once the thread was free")
	}
}
