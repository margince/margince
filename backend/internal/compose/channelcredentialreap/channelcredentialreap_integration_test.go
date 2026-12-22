// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channelcredentialreap_test

// The pass as the worker runs it. A disconnect whose vault delete failed leaves
// the bot token sealed. The pass destroys it once the vault answers.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/channelcredentialreap"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const provider = "dispact"

// botCheck is the provider boundary: it accepts any token for one team.
type botCheck struct{}

func (botCheck) ValidateToken(string) error { return nil }
func (botCheck) Confirm(context.Context, string, string) (capture.ChannelBot, error) {
	return capture.ChannelBot{ID: "team-reap", Label: "Reap"}, nil
}
func (botCheck) NeedsAddress() bool  { return true }
func (botCheck) FixedIdentity() bool { return true }

// refusingVault is a real vault whose deletes all fail.
type refusingVault struct{ keyvault.Vault }

func (refusingVault) Delete(context.Context, ids.WorkspaceID, keyvault.Ref) error {
	return errors.New("keyvault: the store is unreachable")
}

func admin(user ids.UUID) context.Context {
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"}, RowScope: principal.RowScopeAll,
			Objects: map[string]principal.ObjectGrant{"channel_connection": {Create: true, Read: true, Update: true, Delete: true}},
		},
	})
	return principal.WithCorrelationID(ctx, ids.NewV7())
}

func TestThePassDestroysWhatAFailedDisconnectLeft(t *testing.T) {
	t.Parallel()
	e := testworkspace.Setup(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	vault := keyvault.NewMemory()
	conn, err := capture.NewChannelStore(e.DB(), vault, nil, log).WithBotCheck(provider, botCheck{}).
		Connect(admin(e.Rep1), capture.ConnectRequest{Provider: provider, BotToken: "reap-token", Address: "https://chat.example.test"})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	var token string
	if err := database.WithTx(admin(e.Rep1), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT credential_ref FROM channel_connection WHERE id = $1`, conn.ID).Scan(&token)
	}); err != nil {
		t.Fatalf("reading the bot token's ref: %v", err)
	}
	refusing := refusingVault{Vault: vault}
	if err := capture.NewChannelStore(e.DB(), refusing, nil, log).Disconnect(admin(e.Rep1), conn.ID); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	ws := ids.From[ids.WorkspaceKind](e.WS)

	pass := channelcredentialreap.Pass{Pool: e.Pool, Vault: refusing, Log: log}
	if err := pass.Workspace(context.Background(), e.WS); err == nil {
		t.Error("a pass whose deletes all failed reported success")
	}
	if _, err := vault.Get(context.Background(), ws, keyvault.Ref(token)); err != nil {
		t.Fatalf("the bot token is gone before any delete succeeded: %v", err)
	}
	pass.Vault = vault
	if err := pass.Workspace(context.Background(), e.WS); err != nil {
		t.Fatalf("the pass: %v", err)
	}
	if _, err := vault.Get(context.Background(), ws, keyvault.Ref(token)); !errors.Is(err, keyvault.ErrNotFound) {
		t.Errorf("the bot token outlived the pass: %v", err)
	}
}

// A credential queued by the write that stopped naming it is destroyed by the
// same pass, and its queue entry goes with it.
func TestThePassDestroysAQueuedCredential(t *testing.T) {
	t.Parallel()
	e := testworkspace.Setup(t)
	vault := keyvault.NewMemory()
	ws := ids.From[ids.WorkspaceKind](e.WS)
	ref, err := vault.Put(context.Background(), ws, []byte("replaced-token"))
	if err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(admin(e.Rep1), e.Pool, func(tx pgx.Tx) error {
		return keyvault.Retire(context.Background(), tx, ref, "test replacement")
	}); err != nil {
		t.Fatalf("queueing the credential: %v", err)
	}

	pass := channelcredentialreap.Pass{Pool: e.Pool, Vault: vault, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := pass.Workspace(context.Background(), e.WS); err != nil {
		t.Fatalf("the pass: %v", err)
	}
	if _, err := vault.Get(context.Background(), ws, ref); !errors.Is(err, keyvault.ErrNotFound) {
		t.Errorf("the queued credential outlived the pass: %v", err)
	}
	var queued bool
	if err := e.Pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM vault_secret_retired WHERE ref = $1)`, string(ref)).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued {
		t.Error("the destroyed credential is still queued")
	}
}
