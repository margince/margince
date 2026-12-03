// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestChatCredentialsWithoutVaultIsIncompleteWiring(t *testing.T) {
	_, err := ChatCredentials{}.ZaloAccessToken(context.Background(), ids.NewV7())
	if !errors.Is(err, ErrChannelWiringIncomplete) {
		t.Fatalf("err = %v, want ErrChannelWiringIncomplete", err)
	}
}

// The ingest worker turns ErrChannelWiringIncomplete into a refusal that is
// never retried, so a failed workspace lookup must keep its own error.
func TestChatCredentialsWorkspaceLookupFailureIsNotIncompleteWiring(t *testing.T) {
	creds := ChatCredentials{Vault: keyvault.NewMemory()}
	_, err := creds.ZaloAccessToken(context.Background(), ids.NewV7())
	if errors.Is(err, ErrChannelWiringIncomplete) {
		t.Fatalf("err = %v, a lookup failure was read as a missing credential store", err)
	}
	if !errors.Is(err, database.ErrNoWorkspace) {
		t.Fatalf("err = %v, want the lookup's own error", err)
	}
}
