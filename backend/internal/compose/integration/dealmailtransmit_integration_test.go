// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/comms"
)

// A new mail about an open deal, with no thread behind it, names the deal as
// its evidence. The final send check re-reads that deal read-only, and the
// first dispatch hands the message to the provider. The mail is not linked to
// the deal, so the decision reaches the validator that reads the evidence.
//
// Mutation: probe the named deal with auth.EnsureLinkTarget in
// refuseUnreadableEvidence and the dispatch retries on SQLSTATE 25006.
func TestANewDealMailLeavesOnItsFirstAttempt(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	var activity struct {
		ID string `json:"id"`
	}
	if status := p.Call(t, "POST", "/v1/emails", AnyMap{
		"subject": "Next steps", "body": "Here is what we discussed.", "to": []string{"buyer@preflight.test"},
		"communication_context": "active_deal_followup", "evidence": AnyMap{"deal_id": p.dealID},
		"links": []AnyMap{{"entity_type": "contact", "entity_id": p.contactID}},
	}, nil, &activity); status != http.StatusAccepted {
		t.Fatalf("send a new mail about the deal → %d", status)
	}
	delivery, _ := p.deliveryFor(t, uuidOf(t, activity.ID))
	outcome, captured, _ := p.dispatchOnce(t, delivery, "")
	if outcome != comms.OutcomeSent || captured.raw == "" {
		t.Fatalf("first dispatch = %s, reason %q; want the message handed to the provider", outcome, p.deliveryReason(t, delivery))
	}
}
