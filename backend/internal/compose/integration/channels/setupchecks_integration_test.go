// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// The Add customer channel steps tick two setup checks, driven here over the
// real routes. One is Meta's verification of a number, the other an unsigned
// check at Zalo's webhook. Each mark is kept in the role's Redis.

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/lastseen"
	"github.com/margince/margince/backend/internal/platform/redistest"
)

func withSetupMarks(t *testing.T) compose.Option {
	t.Helper()
	return compose.WithSetupMarks(lastseen.New(redistest.Client(t)))
}

// anonymous sends a request with no session, as Meta and Zalo do.
func (c *telegramEnv) anonymous(t *testing.T, method, path string, body []byte) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, c.TS.URL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Client.Do(req) //nolint:bodyclose // closed by apptest.CloseBody below; bodyclose only recognises a Close in the same package
	if err != nil {
		t.Fatalf("calling %s: %v", path, err)
	}
	defer apptest.CloseBody(t, resp)
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(answer)
}

func (c *telegramEnv) verifiedNumbers(t *testing.T) map[string]bool {
	t.Helper()
	var list connectorsapi.WhatsAppConnectionListResponse
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/whatsapp", nil, nil, &list); status != http.StatusOK {
		t.Fatalf("listing the numbers → %d, want 200", status)
	}
	verified := map[string]bool{}
	for _, number := range list.Data {
		verified[number.Id.String()] = number.WebhookVerifiedAt != nil
	}
	return verified
}

func TestMetasVerificationTicksOnlyTheNumberWhoseTokenItSent(t *testing.T) {
	t.Parallel()
	c := setupWhatsAppWith(t, withSetupMarks(t))
	checked, other := c.connectNumber(t, "7101"), c.connectNumber(t, "7102")
	if verified := c.verifiedNumbers(t); verified[checked.id] || verified[other.id] {
		t.Fatalf("before any verification the numbers answered %v, want none verified", verified)
	}
	query := url.Values{"hub.mode": {"subscribe"}, "hub.verify_token": {"not-a-token"}, "hub.challenge": {"c-1"}}
	if status, _ := c.anonymous(t, http.MethodGet, "/v1/channel-events/whatsapp?"+query.Encode(), nil); status != http.StatusForbidden {
		t.Fatalf("a wrong verify token answered %d, want 403", status)
	}
	query.Set("hub.verify_token", checked.verify)
	if status, answer := c.anonymous(t, http.MethodGet, "/v1/channel-events/whatsapp?"+query.Encode(), nil); status != http.StatusOK || answer != "c-1" {
		t.Fatalf("the number's verify token answered %d %q, want 200 c-1", status, answer)
	}
	if verified := c.verifiedNumbers(t); !verified[checked.id] || verified[other.id] {
		t.Errorf("after the verification the numbers answered %v, want only %s verified", verified, checked.id)
	}
}

func (c *telegramEnv) zaloReached(t *testing.T) bool {
	t.Helper()
	var list connectorsapi.ZaloOAConnectionListResponse
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/zalo-oa", nil, nil, &list); status != http.StatusOK {
		t.Fatalf("listing the Official Accounts → %d, want 200", status)
	}
	return list.WebhookReachedAt != nil
}

func TestZalosUnsignedCheckTicksTheWebhookBeforeAnyAccountIsConnected(t *testing.T) {
	t.Parallel()
	c := setupZaloWith(t, withSetupMarks(t))
	if c.zaloReached(t) {
		t.Fatal("before any request the list answered webhookReachedAt, want none")
	}
	if status, _ := c.anonymous(t, http.MethodPost, "/v1/channel-events/zalo-oa", []byte(zaloInbound("7201", "m-1", "hi"))); status != http.StatusForbidden {
		t.Fatalf("an unsigned event answered %d, want 403", status)
	}
	if c.zaloReached(t) {
		t.Fatal("a refused unsigned event ticked the webhook, want no mark")
	}
	if status, _ := c.anonymous(t, http.MethodPost, "/v1/channel-events/zalo-oa", nil); status != http.StatusOK {
		t.Fatalf("Zalo's empty check answered %d, want 200", status)
	}
	if !c.zaloReached(t) {
		t.Error("after Zalo's check the list answered no webhookReachedAt")
	}
}

// zaloRegistrationSample is the unsigned message Zalo sends when the URL is saved.
const zaloRegistrationSample = `{"app_id":"1111222233334444","event_name":"user_send_text","timestamp":"1764070000123",` +
	`"sender":{"id":"5550001"},"recipient":{"id":"9990001"},"message":{"msg_id":"This is message id","text":"This is testing message"}}`

func TestZalosRegistrationSampleTicksTheWebhookThroughTheEdge(t *testing.T) {
	t.Parallel()
	c := setupZaloWith(t, withSetupMarks(t))
	if status, _ := c.anonymous(t, http.MethodPost, "/v1/channel-events/zalo-oa", []byte(zaloRegistrationSample)); status != http.StatusOK {
		t.Fatalf("Zalo's registration sample answered %d, want 200", status)
	}
	if !c.zaloReached(t) {
		t.Error("after Zalo's registration sample the list answered no webhookReachedAt")
	}
}
