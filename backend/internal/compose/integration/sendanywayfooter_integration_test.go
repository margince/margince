// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
)

// sendAnywayDelivery sends a refused message anyway and answers the body and
// List-Unsubscribe header its delivery carries.
func sendAnywayDelivery(t *testing.T, c *consentEnv, message AnyMap) (body, header string) {
	t.Helper()
	if status := c.Call(t, "POST", "/v1/emails", message, nil, nil); status != http.StatusConflict {
		t.Fatalf("the send answered %d, want the 409 that offers Send anyway", status)
	}
	var problem map[string]any
	if status := c.Call(t, "POST", "/v1/communication-reviews/"+liveReviewID(t, c)+"/direct-send",
		directed(), nil, &problem); status != http.StatusCreated {
		t.Fatalf("Send anyway → %d, want 201: %v", status, problem)
	}
	if err := c.Owner.QueryRow(context.Background(),
		`SELECT body, coalesce(list_unsubscribe, '') FROM comms_outbound`).Scan(&body, &header); err != nil {
		t.Fatalf("reading the delivery: %v", err)
	}
	return body, header
}

// A deal follow-up sent anyway goes out as a deal follow-up: no unsubscribe or
// preference link and no List-Unsubscribe header. The decision rows still show
// that the engine read it as marketing and that the sender overruled it.
//
// Mutation: read advertising duties from the resolved category alone again and
// the delivery carries the footer and the header.
func TestASendAnywayDealFollowUpCarriesNoUnsubscribeFooter(t *testing.T) {
	t.Parallel()
	c := setupConsent(t)
	c.useReviewableMarketingProfile(t)
	deal := apptest.StakeOnOpenDeal(t, c.AppEnv, "Renewal", apptest.DiscoverSeededPipeline(t, c.AppEnv), c.contactID)

	body, header := sendAnywayDelivery(t, c, AnyMap{
		"to": []string{"subject@consent.test"}, "subject": "Your renewal", "body": "Here is the offer we discussed.",
		"communication_context": "active_deal_followup", "evidence": AnyMap{"deal_id": deal},
		"links": []AnyMap{{"entity_type": "contact", "entity_id": c.contactID}},
	})
	if header != "" || strings.Contains(body, "/v1/public/preferences/") {
		t.Errorf("a deal follow-up sent anyway carries an unsubscribe surface: header %q, body %q", header, body)
	}
	var marketing int
	if err := c.Owner.QueryRow(context.Background(), `
		SELECT count(*) FROM communication_decision
		 WHERE phase = 'staging' AND requested_category = 'active_deal_followup'
		   AND resolved_category = 'marketing' AND execution_authority = 'instruction'`).Scan(&marketing); err != nil {
		t.Fatalf("reading the decisions: %v", err)
	}
	if marketing == 0 {
		t.Error("no decision row keeps the engine's marketing reading beside the instruction that overruled it")
	}
}

// A marketing mail sent anyway is still advertising, with the footer and the
// List-Unsubscribe header.
func TestASendAnywayMarketingMailKeepsItsUnsubscribeFooter(t *testing.T) {
	t.Parallel()
	c := setupConsent(t)
	c.useReviewableMarketingProfile(t)

	_, header := sendAnywayDelivery(t, c, AnyMap{
		"to": []string{"subject@consent.test"}, "subject": "Product news", "body": "Our new release.",
		"communication_context": "marketing", "consent_purpose": "marketing_email",
		"links": []AnyMap{{"entity_type": "contact", "entity_id": c.contactID}},
	})
	if header == "" {
		t.Error("a marketing mail sent anyway lost its List-Unsubscribe header")
	}
}
