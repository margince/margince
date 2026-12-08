// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
)

// refusedChannelReply is a channel reply the engine refused and held, with the
// review its sender is served.
func refusedChannelReply(t *testing.T) (*channelSendEnv, *consentEnv, servedReview) {
	t.Helper()
	c := setupChannelSend(t)
	reviews := &consentEnv{AppEnv: c.AppEnv, contactID: c.ContactID, activityID: c.ActivityID}
	reviews.useReviewableMarketingProfile(t)
	// The customer's own message would make the reply correspondence, which
	// the engine allows; the refusal under test needs a reply nobody asked for.
	c.stripInboundAuthorship(t)
	var refusal struct {
		Details struct {
			AvailableActions []string `json:"available_actions"`
		} `json:"details"`
	}
	status := c.Call(t, http.MethodPost, "/v1/activities/"+c.ActivityID+"/send-message",
		AnyMap{"body": "Our spring offer", "consent_purpose": "marketing_email"}, nil, &refusal)
	if status != http.StatusConflict {
		t.Fatalf("a marketing reply with no grant → %d, want 409", status)
	}
	if !slices.Contains(refusal.Details.AvailableActions, consent.ActionDirectSend) {
		t.Fatalf("the refused channel reply offers %v, want %q", refusal.Details.AvailableActions, consent.ActionDirectSend)
	}
	return c, reviews, reviews.review(t, liveReviewID(t, reviews))
}

func heldChannelReplies(t *testing.T, c *consentEnv) int {
	t.Helper()
	return c.count(t, `SELECT count(*) FROM scheduled_send WHERE status = 'held' AND payload ? 'channel_provider'`)
}

func TestSendAnywaySendsTheChannelReplyTheEngineRefused(t *testing.T) {
	t.Parallel()
	c, reviews, read := refusedChannelReply(t)
	if n := heldChannelReplies(t, reviews); n != 1 {
		t.Fatalf("%d channel replies held after the refusal, want 1", n)
	}
	if status := reviews.Call(t, http.MethodPost, "/v1/communication-reviews/"+read.ID+"/direct-send",
		confirmationOf(read), nil, nil); status != http.StatusCreated {
		t.Fatalf("Send anyway on the channel reply → %d, want 201", status)
	}
	if n := reviews.count(t, `SELECT count(*) FROM comms_outbound
		WHERE channel_user_id IS NOT NULL AND execution_authority = 'instruction' AND body = 'Our spring offer'`); n != 1 {
		t.Fatalf("%d channel deliveries went out on the decision, want 1", n)
	}
	if n := reviews.count(t, `SELECT count(*) FROM scheduled_send WHERE status = 'released' AND payload ? 'channel_provider'`); n != 1 {
		t.Fatal("the held reply was not released by the send")
	}
	if n := reviews.count(t, `SELECT count(*) FROM activity WHERE direction = 'outbound' AND thread_key = (
		SELECT thread_key FROM activity WHERE id = '`+c.ActivityID+`') AND body = 'Our spring offer'`); n != 1 {
		t.Fatal("the reply sent on the decision is not on the conversation")
	}
}

func TestAHeldChannelReplyPressedAgainIsOneHeldReply(t *testing.T) {
	t.Parallel()
	c, reviews, _ := refusedChannelReply(t)
	if status := c.Call(t, http.MethodPost, "/v1/activities/"+c.ActivityID+"/send-message",
		AnyMap{"body": "Our spring offer", "consent_purpose": "marketing_email"}, nil, nil); status != http.StatusConflict {
		t.Fatalf("the second press → %d, want 409", status)
	}
	if n := heldChannelReplies(t, reviews); n != 1 {
		t.Fatalf("%d channel replies held after two presses, want 1", n)
	}
}

// A held channel reply names no address, so the erasure finds it through the
// conversation it answers: it is cancelled and its words are gone.
func TestErasingTheCustomerCancelsTheirHeldChannelReply(t *testing.T) {
	t.Parallel()
	c, reviews, _ := refusedChannelReply(t)
	admin := (&preflightEnv{AppEnv: c.AppEnv, user: c.User}).privacyAdmin(t)
	if err := privacy.NewEraser(compose.InstallationDB(c.Pool)).WithEdgeInvalidator(search.RecomputeEdgesForActivities).
		EraseContact(admin, uuidOf(t, c.ContactID), "art-17"); err != nil {
		t.Fatalf("erasing the customer: %v", err)
	}
	if n := heldChannelReplies(t, reviews); n != 0 {
		t.Fatalf("%d channel replies still held for an erased customer, want 0", n)
	}
	if n := reviews.count(t, `SELECT count(*) FROM scheduled_send WHERE payload::text LIKE '%Our spring offer%'`); n != 0 {
		t.Fatal("the words of a reply to an erased customer survive in its held row")
	}
}
