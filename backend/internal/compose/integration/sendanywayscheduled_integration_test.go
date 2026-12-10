// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
)

// A message sent anyway was never given a send time. Its row answers timed
// false, so the Scheduled messages screen leaves it out, and it carries the
// sender's own zone rather than a placeholder.
//
// Mutation: drop born_held from the held insert and timed reads true.
func TestAMessageSentAnywayIsNotATimedSendAndKeepsTheSendersZone(t *testing.T) {
	t.Parallel()
	c := setupConsent(t)
	c.useReviewableMarketingProfile(t)
	if _, err := c.Owner.Exec(context.Background(), `UPDATE app_user SET timezone = 'Asia/Ho_Chi_Minh'`); err != nil {
		t.Fatalf("setting the members' zone: %v", err)
	}
	sendAnywayDelivery(t, c, AnyMap{
		"to": []string{"subject@consent.test"}, "subject": "Product news", "body": "Our new release.",
		"communication_context": "marketing", "consent_purpose": "marketing_email",
		"links": []AnyMap{{"entity_type": "contact", "entity_id": c.contactID}},
	})
	var rows []struct {
		Status      string `json:"status"`
		Timed       *bool  `json:"timed"`
		ScheduledTZ string `json:"scheduled_tz"`
	}
	if status := c.Call(t, http.MethodGet, "/v1/scheduled-sends", nil, nil, &rows); status != http.StatusOK {
		t.Fatalf("listing scheduled sends → %d", status)
	}
	if len(rows) != 1 {
		t.Fatalf("listed %d rows, want the one released message: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.Timed == nil || *row.Timed {
		t.Errorf("a message sent anyway answers timed %v, want false", row.Timed)
	}
	if row.ScheduledTZ != "Asia/Ho_Chi_Minh" {
		t.Errorf("a message sent anyway carries zone %q, want the sender's own", row.ScheduledTZ)
	}
}

// A held refusal is not a timed send until its sender picks a time for it.
//
// Mutation: drop born_held = false from RescheduleInTx and the moved message
// stays untimed.
func TestAHeldRefusalBecomesATimedSendOnceItIsGivenATime(t *testing.T) {
	t.Parallel()
	c := setupConsent(t)
	_, held := refuseAndHold(t, c)
	var row struct {
		Timed   *bool `json:"timed"`
		Version int64 `json:"version"`
	}
	if status := c.Call(t, http.MethodGet, "/v1/scheduled-sends/"+held, nil, nil, &row); status != http.StatusOK {
		t.Fatalf("reading the held message → %d", status)
	}
	if row.Timed == nil || *row.Timed {
		t.Fatalf("a held refusal answers timed %v, want false", row.Timed)
	}
	c.grantMarketingByConfirmLink(t)
	when := clocktest.Now(t).Add(72 * time.Hour).UTC().Format(time.RFC3339)
	var problem map[string]any
	if status := c.Call(t, http.MethodPatch, "/v1/scheduled-sends/"+held,
		AnyMap{"scheduled_at": when, "scheduled_tz": "Europe/Berlin"},
		map[string]string{"If-Match": strconv.FormatInt(row.Version, 10)}, &problem); status >= 400 {
		t.Fatalf("giving the held message a time → %d: %v", status, problem)
	}
	if status := c.Call(t, http.MethodGet, "/v1/scheduled-sends/"+held, nil, nil, &row); status != http.StatusOK {
		t.Fatalf("reading the moved message → %d", status)
	}
	if row.Timed == nil || !*row.Timed {
		t.Errorf("a message given a time answers timed %v, want true", row.Timed)
	}
}
