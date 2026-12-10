// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// "Send again" and "Discard" on a scheduled message whose delivery the
// dispatcher's consent check parked. The message fires while its deal is open,
// and the deal closes before the dispatcher picks the delivery up.

import (
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// scheduledRead is the part of the scheduled message a rep's list reads.
type scheduledRead struct {
	Status             string `json:"status"`
	DeliveryStatus     string `json:"delivery_status"`
	DeliveryReasonCode string `json:"delivery_reason_code"`
	CanSendAgain       bool   `json:"can_send_again"`
}

func (p *preflightEnv) readScheduled(t *testing.T, id ids.UUID) scheduledRead {
	t.Helper()
	var out scheduledRead
	if status := p.Call(t, "GET", "/v1/scheduled-sends/"+id.String(), nil, nil, &out); status != http.StatusOK {
		t.Fatalf("reading the scheduled message → %d", status)
	}
	return out
}

// parkedByConsent fires a scheduled message, closes the deal that grounds it
// and runs the real dispatcher on its delivery.
func parkedByConsent(t *testing.T) (*preflightEnv, ids.UUID, ids.UUID) {
	t.Helper()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	id := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.makeDue(t, id)
	p.fire(t, id)
	delivery, _ := p.deliveryFor(t, p.releasedActivity(t, id))

	p.closeDealAsLost(t)
	if outcome, _, _ := p.dispatchOnce(t, delivery, ""); outcome != comms.OutcomeParked {
		t.Fatalf("dispatch after the withdrawal = %q, want parked", outcome)
	}
	parked := p.readScheduled(t, id)
	if parked.DeliveryStatus != "parked" || parked.DeliveryReasonCode != "legacy_transactional_unevidenced" || !parked.CanSendAgain {
		t.Fatalf("the parked message reads %+v, want parked with the engine's reason and Send again offered", parked)
	}
	return p, id, delivery
}

// reopenTheDeal moves the fixture's lost deal back to an open stage, which
// grounds the message again.
func (p *preflightEnv) reopenTheDeal(t *testing.T) {
	t.Helper()
	stages := apptest.DiscoverSeededPipeline(t, p.AppEnv)
	if status := p.Call(t, "POST", "/v1/deals/"+p.dealID+"/advance", AnyMap{"to_stage_id": stages.Open}, nil, nil); status != http.StatusOK {
		t.Fatalf("reopening the deal → %d", status)
	}
}

func TestAMessageTheConsentCheckParkedIsSentAgainOnceItsGroundIsBack(t *testing.T) {
	t.Parallel()
	p, id, delivery := parkedByConsent(t)

	p.reopenTheDeal(t)
	var again scheduledRead
	if status := p.Call(t, "POST", "/v1/scheduled-sends/"+id.String()+"/send-again", nil, nil, &again); status != http.StatusOK {
		t.Fatalf("Send again → %d, want 200", status)
	}
	if again.Status != activities.ScheduledStatusReleased || again.DeliveryStatus != "in_progress" || again.CanSendAgain {
		t.Fatalf("after Send again the message reads %+v, want released and in progress, offered no more", again)
	}

	var repeat ids.UUID
	if err := p.Owner.QueryRow(t.Context(), `SELECT id FROM comms_outbound WHERE resent_from = $1`, delivery).Scan(&repeat); err != nil {
		t.Fatalf("reading the repeat delivery: %v", err)
	}
	p.transmit(t, repeat, "")
	if got := p.readScheduled(t, id); got.Status != activities.ScheduledStatusSent {
		t.Fatalf("after the repeat went out the message reads %+v, want sent", got)
	}
}

func TestAMessageTheConsentCheckParkedIsDiscarded(t *testing.T) {
	t.Parallel()
	p, id, delivery := parkedByConsent(t)

	if status := p.Call(t, "POST", "/v1/scheduled-sends/"+id.String()+"/cancel", nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("Discard → %d, want 204", status)
	}
	got := p.readScheduled(t, id)
	if got.Status != activities.ScheduledStatusCancelled || got.DeliveryStatus != "parked" || got.CanSendAgain {
		t.Fatalf("a discarded message reads %+v, want cancelled with its parked delivery kept and no Send again", got)
	}
	if status := p.Call(t, "POST", "/v1/scheduled-sends/"+id.String()+"/send-again", nil, nil, nil); status != http.StatusNotFound {
		t.Fatalf("Send again on a discarded message → %d, want 404", status)
	}
	var repeats int
	if err := p.Owner.QueryRow(t.Context(), `SELECT count(*) FROM comms_outbound WHERE resent_from = $1`, delivery).Scan(&repeats); err != nil {
		t.Fatalf("counting repeats: %v", err)
	}
	if repeats != 0 {
		t.Fatalf("a discarded message was sent again %d times", repeats)
	}
}
