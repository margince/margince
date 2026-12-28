// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"testing"

	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func addressList(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "r" + strconv.Itoa(i) + "@buyer.example"
	}
	return out
}

func wantRecipientRefusal(t *testing.T, err error) {
	t.Helper()
	refused, ok := errors.AsType[*httperr.DetailedError](err)
	if !ok || refused.Status != http.StatusUnprocessableEntity || len(refused.Fields) != 1 ||
		refused.Fields[0].Field != "to" || refused.Fields[0].Code != "out_of_range" {
		t.Errorf("answered %v, want 422 out_of_range on to", err)
	}
}

func TestASendAndItsPreviewRefuseMoreThanTheRecipientCap(t *testing.T) {
	store := &Store{}
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, UserID: ids.NewV7(),
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"activity": {Create: true}}},
	})
	over := addressList(maxSendRecipients + 1)

	_, err := store.PrepareSend(ctx, FromAccount(nil), SendEmailInput{Recipients: over}, nil, nil)
	wantRecipientRefusal(t, err)
	_, err = store.PreviewSend(ctx, FromAccount(nil), PreviewSendInput{Recipients: over}, nil)
	wantRecipientRefusal(t, err)

	// A message at the cap moves on to the next check, its missing links.
	_, err = store.PrepareSend(ctx, FromAccount(nil), SendEmailInput{Recipients: addressList(maxSendRecipients)}, nil, nil)
	if _, ok := errors.AsType[*NoSendOriginError](err); !ok {
		t.Errorf("a message at the cap answered %v, want the missing-origin refusal", err)
	}
}
