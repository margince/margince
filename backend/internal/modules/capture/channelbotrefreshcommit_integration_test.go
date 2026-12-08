// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// sealingVault notes the credentials a refresh seals.
type sealingVault struct {
	keyvault.Vault
	sealed []keyvault.Ref
}

func (v *sealingVault) Put(ctx context.Context, ws ids.WorkspaceID, secret []byte) (keyvault.Ref, error) {
	ref, err := v.Vault.Put(ctx, ws, secret)
	if err == nil {
		v.sealed = append(v.sealed, ref)
	}
	return ref, err
}

func botRefreshContext(ctx context.Context) context.Context {
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:chat_links",
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll},
	})
}

// refreshThroughBrokenCommit rotates the bot credential over a connection
// whose COMMIT breaks. It answers the sealed new ref and the refresh error.
func refreshThroughBrokenCommit(t *testing.T, f *channelFixture, after bool) (keyvault.Ref, error) {
	t.Helper()
	pool, fired, err := testdb.OwnPoolBreakingCommit(context.Background(), testdb.For(t).AppDSN,
		"UPDATE channel_connection SET credential_ref", after)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	vault := &sealingVault{Vault: f.vault}
	registry := capture.NewRegistry(database.BindTo(pool, f.workspaceKey()), nil, nil, vault)
	_, err = registry.LiveBotUsing(botRefreshContext(f.ctx), pushProvider, func(context.Context, []byte) ([]byte, error) {
		return []byte("gwapp_rotated_pair"), nil
	})
	if !fired.Load() || len(vault.sealed) != 1 {
		t.Fatalf("the broken COMMIT did not happen (fired %v, sealed %d)", fired.Load(), len(vault.sealed))
	}
	return vault.sealed[0], err
}

func TestABotRefreshWhoseCommitLandsKeepsTheCredentialTheRowNames(t *testing.T) {
	t.Parallel()
	f := newChannelFixture(t, nil)
	f.withPushProvider()
	connection := f.connectPush(t, pushSecret)
	prior := f.credentialRefOf(t, connection.ID)

	created, err := refreshThroughBrokenCommit(t, f, true)
	if err != nil {
		t.Fatalf("a refresh whose commit landed answered %v, want the rotated bot", err)
	}
	if current := f.credentialRefOf(t, connection.ID); current != created {
		t.Fatalf("the row names %s, want the rotated credential %s", current, created)
	}
	if secret, held := f.sealed(t, created); !held || secret != "gwapp_rotated_pair" {
		t.Fatal("the credential the row names is gone from the vault")
	}
	if _, held := f.sealed(t, prior); held {
		t.Error("the superseded credential was kept")
	}
	_, shared := setupCaptureDB(t)
	next := capture.NewRegistry(database.BindTo(shared, f.workspaceKey()), nil, nil, f.vault)
	bot, err := next.LiveBotUsing(botRefreshContext(f.ctx), pushProvider, func(_ context.Context, old []byte) ([]byte, error) { return old, nil })
	if err != nil || bot.Token != "gwapp_rotated_pair" {
		t.Fatalf("the next refresh answered %q, %v; want the rotated credential", bot.Token, err)
	}
}

func TestABotRefreshThatRollsBackDropsOnlyTheUnnamedCredential(t *testing.T) {
	t.Parallel()
	f := newChannelFixture(t, nil)
	f.withPushProvider()
	connection := f.connectPush(t, pushSecret)
	prior := f.credentialRefOf(t, connection.ID)

	created, err := refreshThroughBrokenCommit(t, f, false)
	if err == nil {
		t.Fatal("a refresh whose transaction rolled back answered no error")
	}
	if current := f.credentialRefOf(t, connection.ID); current != prior {
		t.Fatalf("the row names %s after a rollback, want %s", current, prior)
	}
	if _, held := f.sealed(t, created); held {
		t.Error("the credential no row names was kept")
	}
	if _, held := f.sealed(t, prior); !held {
		t.Error("the credential the row still names was destroyed")
	}
}

// A commit can be told it failed while the server is still applying it. The
// read of what the row names waits for that outcome, so the credential the
// commit lands is the one kept.
func TestABotRefreshWhoseCommitIsStillPendingKeepsTheCredentialItLands(t *testing.T) {
	t.Parallel()
	f := newChannelFixture(t, nil)
	f.withPushProvider()
	connection := f.connectPush(t, pushSecret)
	prior := f.credentialRefOf(t, connection.ID)
	pool, fired, release, err := testdb.OwnPoolHoldingCommit(context.Background(), testdb.For(t).AppDSN,
		"UPDATE channel_connection SET credential_ref")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	t.Cleanup(func() {
		if err := release(); err != nil && fired.Load() {
			t.Errorf("sending the held COMMIT on: %v", err)
		}
	})
	vault := &sealingVault{Vault: f.vault}
	registry := capture.NewRegistry(database.BindTo(pool, f.workspaceKey()), nil, nil, vault)
	done := make(chan struct{})
	var refreshErr error
	go func() {
		defer close(done)
		_, refreshErr = registry.LiveBotUsing(botRefreshContext(f.ctx), pushProvider, func(context.Context, []byte) ([]byte, error) {
			return []byte("gwapp_rotated_pair"), nil
		})
	}()
	owner, _ := setupCaptureDB(t)
	testdb.WaitForContention(t, done,
		"the refresh settled while its commit was still pending, without waiting for the row",
		"the refresh never waited on the row its commit still held",
		func(ctx context.Context) (bool, error) {
			if _, err := owner.Exec(ctx, `SELECT pg_stat_clear_snapshot()`); err != nil {
				return false, err
			}
			var waiting int
			err := owner.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
				WHERE datname = current_database() AND wait_event_type = 'Lock'
				AND query LIKE '%FROM channel_connection%FOR SHARE%'`).Scan(&waiting)
			return waiting > 0, err
		})
	if err := release(); err != nil {
		t.Fatalf("sending the held COMMIT on: %v", err)
	}
	<-done
	if refreshErr != nil || len(vault.sealed) != 1 {
		t.Fatalf("a refresh whose commit landed late answered %v and sealed %d credential(s)", refreshErr, len(vault.sealed))
	}
	created := vault.sealed[0]
	if current := f.credentialRefOf(t, connection.ID); current != created {
		t.Fatalf("the row names %s, want the rotated credential %s", current, created)
	}
	if _, held := f.sealed(t, created); !held {
		t.Fatal("the credential the row names is gone from the vault")
	}
	if _, held := f.sealed(t, prior); held {
		t.Error("the superseded credential was kept")
	}
}
