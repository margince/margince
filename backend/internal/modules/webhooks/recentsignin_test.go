// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Minting a signing secret, or saving a header value for the receiver, stores a
// credential, so a stale browser session proves its member again first.
func TestStoringAWebhookCredentialNeedsARecentSignIn(t *testing.T) {
	cipher, err := NewCipher(make([]byte, WebhookKeyBytes))
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(nil, cipher)
	stale := auth.WithSessionProof(principal.WithActor(t.Context(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:stale",
		Permissions: principal.Permissions{RoleKeys: []string{"admin"}, Objects: map[string]principal.ObjectGrant{
			rbacObject: {Create: true, Read: true, Update: true, Delete: true},
		}},
	}), false)
	token := "Bearer receiver-token"

	_, _, created := store.CreateSubscription(stale, CreateSubscriptionInput{TargetURL: "https://ok.example/hook", EventTypes: []string{"deal.created"}})
	_, _, rotated := store.RotateSecret(stale, ids.NewV7())
	_, headed := store.UpdateSubscription(stale, ids.NewV7(), UpdateSubscriptionInput{
		CustomHeaders: &[]CustomHeaderInput{{Name: "Authorization", Value: &token}},
	})
	for act, err := range map[string]error{"creating a subscription": created, "rotating its secret": rotated, "saving a header value": headed} {
		if !errors.As(err, new(auth.RecentSignInRequiredError)) {
			t.Errorf("%s on a stale session = %v, want a recent sign-in refusal", act, err)
		}
	}
}
