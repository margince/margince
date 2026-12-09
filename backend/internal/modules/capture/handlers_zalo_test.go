// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
)

type rejectingZaloReceiver struct {
	called bool
}

func (r *rejectingZaloReceiver) Receive(context.Context, []byte, string) (crmcontracts.ZaloWebhookReceipt, error) {
	r.called = true
	return crmcontracts.ZaloWebhookReceipt{}, ErrChannelEventRejected
}

func TestZaloSetupProbeDoesNotReachTheEventReceiver(t *testing.T) {
	for _, test := range []struct {
		name      string
		body      string
		signature string
		want      int
	}{
		{name: "empty body", want: http.StatusOK},
		{name: "empty object", body: " { } ", want: http.StatusOK},
		{name: "unsigned event", body: `{"app_id":"1","event_name":"user_send_text","timestamp":"1764070000000"}`, want: http.StatusForbidden},
		{name: "malformed body", body: "{{}", want: http.StatusForbidden},
		{name: "signed request", body: "{}", signature: "invalid", want: http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			receiver := &rejectingZaloReceiver{}
			handler := NewZaloEventHandlers(receiver)
			req := httptest.NewRequest(http.MethodPost, "/v1/channel-events/zalo-oa", strings.NewReader(test.body))
			if test.signature != "" {
				req.Header.Set(zalo.SignatureHeader, test.signature)
			}
			rec := httptest.NewRecorder()
			handler.ReceiveZaloOAWebhook(rec, req)
			if rec.Code != test.want || receiver.called != (test.want == http.StatusForbidden) {
				t.Fatalf("status %d, receiver called %t, want status %d", rec.Code, receiver.called, test.want)
			}
			if test.want == http.StatusOK {
				var receipt crmcontracts.ZaloWebhookReceipt
				if err := json.Unmarshal(rec.Body.Bytes(), &receipt); err != nil || receipt.Stored != 0 {
					t.Fatalf("receipt %s, want no stored events (decode error %v)", rec.Body, err)
				}
			}
		})
	}
}

func TestTheWireCarriesTheOANameOnlyWhenTheConnectionHasOne(t *testing.T) {
	var h ChannelHandlers
	connected := h.wireZaloOAConnection(ZaloOAConnection{OAID: "oa-shop", DisplayName: "Shop", OAName: "Shop Margince"})
	if connected.OaName == nil || *connected.OaName != "Shop Margince" {
		t.Errorf("a connect answered oaName %v, want the name Zalo gave", connected.OaName)
	}
	if unnamed := h.wireZaloOAConnection(ZaloOAConnection{OAID: "oa-shop", DisplayName: "Shop"}); unnamed.OaName != nil {
		t.Errorf("a connection without a name answered oaName %q, want none", *unnamed.OaName)
	}
}

func TestTheWireDatesTheRenewalFromTheExpiryAndCarriesOnlyARefusalClass(t *testing.T) {
	var h ChannelHandlers
	expires := time.Date(2026, 3, 2, 18, 0, 0, 0, time.UTC)
	refusal := string(crmcontracts.ZaloOAConnectionTokenRenewalRefusalGrantRefused)
	wire := h.wireZaloOAConnection(ZaloOAConnection{OAID: "oa-shop", ZaloHealth: ZaloHealth{
		TokenExpiresAt: &expires, TokenRenewalRefusal: &refusal, HeldColleagueBatches: 2, ExpiredColleagueBatches: 1,
	}})
	if wire.TokenRenewsAt == nil || !wire.TokenRenewsAt.Equal(expires.Add(-ZaloRenewWithin)) {
		t.Errorf("tokenRenewsAt = %v, want %s before the expiry %v", wire.TokenRenewsAt, ZaloRenewWithin, expires)
	}
	if wire.TokenRenewalRefusal == nil || *wire.TokenRenewalRefusal != crmcontracts.ZaloOAConnectionTokenRenewalRefusalGrantRefused {
		t.Errorf("tokenRenewalRefusal = %v, want grant_refused", wire.TokenRenewalRefusal)
	}
	if *wire.HeldColleagueBatches != 2 || *wire.ExpiredColleagueBatches != 1 {
		t.Errorf("batches = %d held, %d expired, want 2 and 1", *wire.HeldColleagueBatches, *wire.ExpiredColleagueBatches)
	}
	never := h.wireZaloOAConnection(ZaloOAConnection{OAID: "oa-shop"})
	if never.TokenExpiresAt != nil || never.TokenRenewsAt != nil || never.TokenRenewalRefusal != nil {
		t.Errorf("a connection never renewed here answered %v, %v, %v, want no times and no refusal", never.TokenExpiresAt, never.TokenRenewsAt, never.TokenRenewalRefusal)
	}
}
