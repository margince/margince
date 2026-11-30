// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Scheduling asks the send engine the question the fire will ask, and an edited
// copy replaces its original in one transaction.

import (
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// scheduleBody is the reply a sender schedules, as the composer posts it.
func (p *preflightEnv) scheduleBody(at time.Time, extra AnyMap) AnyMap {
	body := AnyMap{
		"subject": "Monday morning", "body": "Written the night before.",
		"to": []string{"buyer@preflight.test"}, "consent_purpose": "transactional",
	}
	if !at.IsZero() {
		body["scheduled_at"] = at.UTC().Format(time.RFC3339)
		body["scheduled_tz"] = "Europe/Berlin"
	}
	maps.Copy(body, extra)
	return body
}

// countScheduled counts the rows that will fire on their own.
func (p *preflightEnv) countScheduled(t *testing.T) int {
	t.Helper()
	return len(p.listScheduledIDs(t, activities.ScheduledStatusScheduled))
}

// A message the engine already refuses is turned away at scheduling, with the
// recipient and the reason, and no row waits to fire.
//
// Mutation: remove the preflightSchedule call from scheduleSend and the 409
// becomes a 201.
func TestSchedulingTurnsAwayAMessageTheEngineAlreadyRefuses(t *testing.T) {
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.withdrawConsent(t)

	var refused struct {
		Code    string `json:"code"`
		Details struct {
			ReviewID         string   `json:"review_id"`
			AvailableActions []string `json:"available_actions"`
			Refusals         []struct {
				Address    string `json:"address"`
				ReasonCode string `json:"reason_code"`
			} `json:"refusals"`
		} `json:"details"`
	}
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(clocktest.Now(t).Add(2*time.Hour), nil), nil, &refused)
	if status != http.StatusConflict || refused.Code != "consent_not_granted" {
		t.Fatalf("scheduling a refused message → %d %q, want 409 consent_not_granted", status, refused.Code)
	}
	if len(refused.Details.Refusals) != 1 || refused.Details.Refusals[0].Address != "buyer@preflight.test" ||
		refused.Details.Refusals[0].ReasonCode == "" {
		t.Fatalf("the refusal names %+v, want the blocked recipient and the engine's reason", refused.Details.Refusals)
	}
	if refused.Details.ReviewID == "" {
		t.Fatal("the refusal carries no review, so the sender cannot record an exception before scheduling")
	}
	if got := p.countScheduled(t); got != 0 {
		t.Fatalf("%d message(s) wait to fire after a refused schedule, want 0", got)
	}
	if got := p.countDeliveries(t); got != 0 {
		t.Fatalf("a refused schedule staged %d deliveries, want 0", got)
	}
}

// An edited copy and its original never both go out. The copy cancels the
// original in the transaction that accepts it, so the original's timer finds a
// cancelled row.
func TestAScheduledReplacementCancelsItsOriginalInOneTransaction(t *testing.T) {
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	original := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))

	var copyOf struct {
		ID string `json:"id"`
	}
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(clocktest.Now(t).Add(3*time.Hour), AnyMap{"replaces_scheduled_send_id": original.String()}), nil, &copyOf)
	if status != http.StatusCreated {
		t.Fatalf("scheduling the replacement → %d, want 201", status)
	}
	if got, _ := p.scheduledStatus(t, original); got != activities.ScheduledStatusCancelled {
		t.Fatalf("the original reads %q after its replacement was accepted, want cancelled", got)
	}

	p.makeDue(t, original)
	p.fire(t, original)
	if got := p.countDeliveries(t); got != 0 {
		t.Fatalf("the original's timer staged %d deliveries after it was replaced, want 0", got)
	}
	copyID := uuidOf(t, copyOf.ID)
	p.makeDue(t, copyID)
	p.fire(t, copyID)
	if got := p.countDeliveries(t); got != 1 {
		t.Fatalf("%d deliveries after both timers ran, want exactly the copy's one", got)
	}
}

// Send now on an edited copy sends it once and cancels the original with it.
func TestSendingAnEditedCopyNowCancelsTheOriginal(t *testing.T) {
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	original := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))

	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(time.Time{}, AnyMap{"replaces_scheduled_send_id": original.String()}), nil, new(AnyMap))
	if status != http.StatusAccepted {
		t.Fatalf("sending the replacement now → %d, want 202", status)
	}
	if got, _ := p.scheduledStatus(t, original); got != activities.ScheduledStatusCancelled {
		t.Fatalf("the original reads %q after its replacement went out, want cancelled", got)
	}
	p.makeDue(t, original)
	p.fire(t, original)
	if got := p.countDeliveries(t); got != 1 {
		t.Fatalf("%d deliveries, want the one the replacement staged", got)
	}
}

// The original came due while the sender edited: it already went out, so the
// edited copy is not accepted and nothing is sent twice.
func TestAReplacementOfAMessageThatAlreadyWentOutIsRefused(t *testing.T) {
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	original := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.makeDue(t, original)
	p.fire(t, original)
	before := p.countDeliveries(t)
	if before != 1 {
		t.Fatalf("%d deliveries after the original fired, want 1", before)
	}

	for name, at := range map[string]time.Time{"schedule": clocktest.Now(t).Add(3 * time.Hour), "send now": {}} {
		status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
			p.scheduleBody(at, AnyMap{"replaces_scheduled_send_id": original.String()}), nil, new(AnyMap))
		if status != http.StatusConflict {
			t.Fatalf("%s: replacing a message that already went out → %d, want 409", name, status)
		}
	}
	if got := p.countDeliveries(t); got != before {
		t.Fatalf("%d deliveries after refused replacements, want still %d", got, before)
	}
	if got := p.countScheduled(t); got != 0 {
		t.Fatalf("%d message(s) wait to fire after refused replacements, want 0", got)
	}
}

// A replacement the engine refuses commits nothing, so the original is still
// waiting and the sender loses neither copy.
func TestARefusedReplacementLeavesTheOriginalWaiting(t *testing.T) {
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	original := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.withdrawConsent(t)

	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(clocktest.Now(t).Add(3*time.Hour), AnyMap{"replaces_scheduled_send_id": original.String()}), nil, new(AnyMap))
	if status != http.StatusConflict {
		t.Fatalf("scheduling a refused replacement → %d, want 409", status)
	}
	if got, _ := p.scheduledStatus(t, original); got != activities.ScheduledStatusScheduled {
		t.Fatalf("the original reads %q after its replacement was refused, want still scheduled", got)
	}
}

// Another sender's message is not found, never cancelled.
func TestAReplacementCannotCancelAnotherSendersMessage(t *testing.T) {
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(clocktest.Now(t).Add(3*time.Hour), AnyMap{"replaces_scheduled_send_id": ids.NewV7().String()}), nil, new(AnyMap))
	if status != http.StatusNotFound {
		t.Fatalf("replacing a message that is not the caller's → %d, want 404", status)
	}
	if got := p.countScheduled(t); got != 0 {
		t.Fatalf("%d message(s) wait after a refused replacement, want 0", got)
	}
}
