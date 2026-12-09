// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsappedge_test

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"testing"

	"github.com/margince/margince/backend/internal/compose/whatsappedge"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type fixedEndpoints []capture.WhatsAppEndpoint

func (f fixedEndpoints) LiveEndpoints(context.Context) ([]capture.WhatsAppEndpoint, error) {
	return f, nil
}

// The receiver has no database here, so counting the refusal fails. The caller
// must still get the rejection, not a 503 that would ask Meta to send it again.
func TestARefusalThatCannotBeCountedIsStillRefused(t *testing.T) {
	receiver := &whatsappedge.Receiver{
		Endpoints: fixedEndpoints{{ConnectionID: ids.NewV7(), PhoneNumberID: "p1", WABAID: "waba", AppSecret: "app-secret"}},
		Log:       slog.Default(),
	}
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"waba","changes":[{"field":"messages","value":` +
		`{"messaging_product":"whatsapp","metadata":{"display_phone_number":"1","phone_number_id":"p1"},` +
		`"messages":[{"from":"491701234567","id":"wamid.A","timestamp":"1764000300","type":"text","text":{"body":"hi"}}]}}]}]}`)
	if _, err := receiver.Receive(context.Background(), body, "sha256=00"); !errors.Is(err, capture.ErrWhatsAppEventRejected) {
		t.Errorf("got %v, want the rejection", err)
	}
}

// The verification marks the number it proves, so the answer must name the
// number whose token matched and no other.
func TestTheChallengeNamesTheNumberWhoseTokenMatched(t *testing.T) {
	first, second := ids.NewV7(), ids.NewV7()
	receiver := &whatsappedge.Receiver{Endpoints: fixedEndpoints{
		{ConnectionID: first, VerifyToken: "token-one"},
		{ConnectionID: second, VerifyToken: "token-two"},
	}}
	query := url.Values{"hub.mode": {"subscribe"}, "hub.verify_token": {"token-two"}, "hub.challenge": {"c-1"}}
	challenge, matched, err := receiver.Challenge(context.Background(), query)
	if err != nil || challenge != "c-1" || matched != second {
		t.Errorf("Challenge = %q, %v, %v; want c-1 for the second number", challenge, matched, err)
	}
	query.Set("hub.verify_token", "token-three")
	if _, matched, err := receiver.Challenge(context.Background(), query); !errors.Is(err, capture.ErrWhatsAppEventRejected) || matched != ids.Nil {
		t.Errorf("an unknown token answered %v, %v; want the rejection and no number", matched, err)
	}
}
