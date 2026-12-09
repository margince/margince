// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

// The sealed credentials of a disconnected connection. A disconnect whose vault
// delete fails still answers success, and the sweep destroys what it left.

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// reapBatch is larger than any test's archive, so one sweep reaches every row.
const reapBatch = 10

// sweepContext is the principal the worker runs the sweep as.
func (f *channelFixture) sweepContext() context.Context {
	return principal.SystemActing(f.ctx, "system:channel_credential_reap")
}

// failingDeletes is the fixture's store over a vault that refuses every delete.
func (f *channelFixture) failingDeletes(t *testing.T) *capture.ChannelStore {
	t.Helper()
	_, pool := setupCaptureDB(t)
	return capture.NewChannelStore(database.BindTo(pool, ids.From[ids.WorkspaceKind](f.ws)), &deleteFailsVault{Vault: f.vault}, f.api, nil)
}

// destroyedMark reads whether a connection records its credentials destroyed,
// and its version, which the mark must not move.
func (f *channelFixture) destroyedMark(t *testing.T, id ids.UUID) (marked bool, version int64) {
	t.Helper()
	owner, _ := setupCaptureDB(t)
	if err := owner.QueryRow(context.Background(),
		`SELECT credentials_destroyed_at IS NOT NULL, version FROM channel_connection WHERE id = $1`, id).Scan(&marked, &version); err != nil {
		t.Fatalf("reading the credential mark of %s: %v", id, err)
	}
	return marked, version
}

func (f *channelFixture) reap(t *testing.T, store *capture.ChannelStore) (int, error) {
	t.Helper()
	return store.ReapArchivedCredentials(f.sweepContext(), reapBatch)
}

func (f *channelFixture) connectTelegram(t *testing.T, username string) capture.ChannelConnection {
	t.Helper()
	token, _ := f.api.withNewBot(username)
	conn, err := f.store.Connect(f.ctx, capture.ConnectRequest{Provider: capture.ProviderTelegram, BotToken: token})
	if err != nil {
		t.Fatalf("Connect(%s): %v", username, err)
	}
	return conn
}

func TestADisconnectRecordsTheCredentialsItDestroyed(t *testing.T) {
	t.Parallel()
	f := newChannelFixture(t, nil)
	f.withPushProvider()
	conn := f.connectPush(t, pushSecret)

	if err := f.store.Disconnect(f.ctx, conn.ID); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if marked, _ := f.destroyedMark(t, conn.ID); !marked {
		t.Error("a disconnect whose deletes succeeded left its row unmarked, so the sweep would delete them again")
	}
	if reaped, err := f.reap(t, f.store); reaped != 0 || err != nil {
		t.Errorf("the sweep after a clean disconnect finished %d rows (err %v), want none", reaped, err)
	}
}

func TestTheSweepDestroysTheCredentialsAFailedDisconnectLeft(t *testing.T) {
	t.Parallel()
	f := newChannelFixture(t, nil)
	f.withPushProvider()
	conn := f.connectPush(t, pushSecret)
	token, events := f.credentialRefOf(t, conn.ID), f.eventsRefOf(t, conn.ID)
	failing := f.failingDeletes(t)

	if err := failing.Disconnect(f.ctx, conn.ID); err != nil {
		t.Fatalf("Disconnect: %v — the archive committed, so a failed delete must not fail it", err)
	}
	marked, version := f.destroyedMark(t, conn.ID)
	if marked {
		t.Fatal("a disconnect whose deletes failed marked its credentials destroyed")
	}
	if reaped, err := f.reap(t, failing); reaped != 0 || err == nil {
		t.Errorf("a sweep whose deletes fail finished %d rows with err %v, want none and the failure", reaped, err)
	}
	for what, ref := range map[string]keyvault.Ref{"bot token": token, "events secret": events} {
		if _, ok := f.sealed(t, ref); !ok {
			t.Fatalf("the %s is gone before any delete succeeded", what)
		}
	}

	if reaped, err := f.reap(t, f.store); reaped != 1 || err != nil {
		t.Fatalf("the sweep finished %d rows (err %v), want the one the disconnect left", reaped, err)
	}
	for what, ref := range map[string]keyvault.Ref{"bot token": token, "events secret": events} {
		if _, ok := f.sealed(t, ref); ok {
			t.Errorf("the %s outlived the sweep", what)
		}
	}
	if marked, after := f.destroyedMark(t, conn.ID); !marked || after != version {
		t.Errorf("after the sweep marked=%v version=%d, want marked at the unchanged version %d", marked, after, version)
	}
	if reaped, err := f.reap(t, f.store); reaped != 0 || err != nil {
		t.Errorf("a second sweep finished %d rows (err %v), want none", reaped, err)
	}
}

func TestTheSweepNeverDestroysARefALiveConnectionNames(t *testing.T) {
	t.Parallel()
	f := newChannelFixture(t, nil)
	f.withPushProvider()
	live := f.connectTelegram(t, "live_bot")
	archived := f.connectPush(t, pushSecret)
	liveToken, archivedToken := f.credentialRefOf(t, live.ID), f.credentialRefOf(t, archived.ID)
	if err := f.failingDeletes(t).Disconnect(f.ctx, archived.ID); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	owner, _ := setupCaptureDB(t)
	if _, err := owner.Exec(context.Background(),
		`UPDATE channel_connection SET events_credential_ref = $2 WHERE id = $1`, live.ID, string(archivedToken)); err != nil {
		t.Fatalf("pointing the live connection at the archived token: %v", err)
	}

	if reaped, err := f.reap(t, f.store); reaped != 0 || err != nil {
		t.Errorf("the sweep finished %d rows (err %v), want none: a live row names the archived token", reaped, err)
	}
	for what, ref := range map[string]keyvault.Ref{"live token": liveToken, "shared token": archivedToken} {
		if _, ok := f.sealed(t, ref); !ok {
			t.Errorf("the sweep destroyed the %s, which a live connection names", what)
		}
	}
	if marked, _ := f.destroyedMark(t, archived.ID); marked {
		t.Error("the sweep marked a row whose token it left alone")
	}
}

func TestTheSweepRefusesWithoutAVaultOrAGrant(t *testing.T) {
	t.Parallel()
	f := newChannelFixture(t, nil)
	if _, err := f.store.ReapArchivedCredentials(principal.WithActor(f.ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + f.user.String(), UserID: f.user, SeatType: principal.SeatFull,
	}), reapBatch); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a member without the channel_connection delete grant got %v, want a permission denial", err)
	}
	f.withoutVault(t)
	if _, err := f.reap(t, f.store); !errors.Is(err, capture.ErrChannelWiringIncomplete) {
		t.Errorf("a sweep with no vault to delete through got %v, want ErrChannelWiringIncomplete", err)
	}
}
