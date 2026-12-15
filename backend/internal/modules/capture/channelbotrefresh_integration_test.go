// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestNativeBotRefreshRetiresOnlyTheSupersededCredential(t *testing.T) {
	t.Parallel()
	f := newChannelFixture(t, nil)
	f.withPushProvider()
	connection := f.connectPush(t, pushSecret)
	prior := f.credentialRefOf(t, connection.ID)
	events := f.eventsRefOf(t, connection.ID)
	_, pool := setupCaptureDB(t)
	registry := capture.NewRegistry(database.BindTo(pool, f.workspaceKey()), nil, nil, f.vault)
	ctx := principal.WithActor(f.ctx, principal.Principal{Type: principal.PrincipalSystem, ID: "system:chat_links", Permissions: principal.Permissions{RowScope: principal.RowScopeAll}})
	bot, err := registry.LiveBotUsing(ctx, pushProvider, func(_ context.Context, old []byte) ([]byte, error) {
		if string(old) != pushToken {
			t.Fatalf("wrong refresh source %q", old)
		}
		return []byte("gwapp_refreshed_fixture"), nil
	})
	if err != nil || bot.Token != "gwapp_refreshed_fixture" || bot.ConnectionID != connection.ID || bot.TeamID != pushTeam {
		t.Fatalf("refresh changed installation identity or lost credential: %+v %v", bot, err)
	}
	current := f.credentialRefOf(t, connection.ID)
	if current == prior {
		t.Fatal("rotated token kept the prior vault reference")
	}
	if _, exists := f.sealed(t, prior); exists {
		t.Fatal("superseded token remained in the vault")
	}
	if secret, exists := f.sealed(t, current); !exists || secret != bot.Token {
		t.Fatalf("new credential missing: %q %v", secret, exists)
	}
	if secret, exists := f.sealed(t, events); !exists || secret != pushSecret || f.eventsRefOf(t, connection.ID) != events {
		t.Fatal("token refresh destroyed or replaced the signing secret")
	}
	if _, err := registry.LiveBotUsing(f.ctx, pushProvider, func(context.Context, []byte) ([]byte, error) {
		t.Fatal("ordinary request reached system credential refresh")
		return nil, nil
	}); err == nil {
		t.Fatal("ordinary request could rotate the workspace bot credential")
	}
	want := errors.New("provider unavailable")
	if _, err := registry.LiveBotUsing(ctx, pushProvider, func(context.Context, []byte) ([]byte, error) { return nil, want }); !errors.Is(err, want) {
		t.Fatalf("refresh hid provider failure: %v", err)
	}
	if f.credentialRefOf(t, connection.ID) != current {
		t.Fatal("failed refresh replaced a working credential")
	}
	unchanged, err := registry.LiveBotUsing(ctx, pushProvider, func(_ context.Context, old []byte) ([]byte, error) { return old, nil })
	if err != nil || unchanged.Token != bot.Token || f.credentialRefOf(t, connection.ID) != current {
		t.Fatalf("fresh credential was unnecessarily replaced: %+v %v", unchanged, err)
	}
}

func TestLiveBotReadsItsCredentialOnAHeldTransaction(t *testing.T) {
	t.Parallel()
	f := newChannelFixture(t, nil)
	f.withPushProvider()
	connection := f.connectPush(t, pushSecret)
	_, pool := setupCaptureDB(t)
	vault := &heldOnlyVault{Vault: f.vault}
	registry := capture.NewRegistry(database.BindTo(pool, f.workspaceKey()), nil, nil, vault)
	tx, err := pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	bot, err := registry.LiveBot(database.WithHeldTx(f.ctx, tx), pushProvider)
	if err != nil || bot.Token != pushToken || bot.ConnectionID != connection.ID {
		t.Fatalf("held transaction read: %+v %v", bot, err)
	}
	if vault.on != tx {
		t.Fatal("the credential was not read on the held transaction")
	}
	if err := tx.Rollback(f.ctx); err != nil {
		t.Fatal(err)
	}
}

// heldOnlyVault refuses a read on a pooled connection and records the querier of GetOn.
type heldOnlyVault struct {
	keyvault.Vault
	on keyvault.Querier
}

func (v *heldOnlyVault) Get(context.Context, ids.WorkspaceID, keyvault.Ref) ([]byte, error) {
	return nil, errors.New("read on a pooled connection")
}

func (v *heldOnlyVault) GetOn(ctx context.Context, q keyvault.Querier, ws ids.WorkspaceID, ref keyvault.Ref) ([]byte, error) {
	v.on = q
	return v.Vault.GetOn(ctx, q, ws, ref)
}
