// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsappedge_test

import (
	"context"
	"errors"
	"log/slog"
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
