// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package keyvault_test

// A credential no row names survives a failed delete only through its queue
// row, so each test reads vault_secret_retired and vault_secret directly.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// refusingVault is the local vault with every delete refused, as when the
// store is unreachable.
type refusingVault struct{ keyvault.Vault }

func (refusingVault) Delete(context.Context, ids.WorkspaceID, keyvault.Ref) error {
	return errors.New("keyvault: the store is unreachable")
}

// refusingOne refuses the delete of one ref and passes every other through.
type refusingOne struct {
	keyvault.Vault
	refused keyvault.Ref
}

func (v refusingOne) Delete(ctx context.Context, ws ids.WorkspaceID, ref keyvault.Ref) error {
	if ref == v.refused {
		return errors.New("keyvault: the store refuses this secret")
	}
	return v.Vault.Delete(ctx, ws, ref)
}

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func countWhere(t *testing.T, pool *pgxpool.Pool, table string, ref keyvault.Ref) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()+` WHERE ref = $1`, string(ref)).Scan(&n); err != nil {
		t.Fatalf("counting %s rows: %v", table, err)
	}
	return n
}

// retireInTx queues ref the way a caller does, in a transaction of its own.
func retireInTx(t *testing.T, pool *pgxpool.Pool, ref keyvault.Ref) {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// A failed Retire must release the connection, or closing the pool waits on it.
	defer func() {
		if err := tx.Rollback(context.WithoutCancel(t.Context())); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("releasing the queueing transaction: %v", err)
		}
	}()
	if err := keyvault.Retire(t.Context(), tx, ref, "test"); err != nil {
		t.Fatalf("Retire: %v", err)
	}
	if err := keyvault.Retire(t.Context(), tx, ref, "test again"); err != nil {
		t.Fatalf("a second Retire of one ref: %v", err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func sealed(t *testing.T) (*pgxpool.Pool, keyvault.Vault, ids.WorkspaceID, keyvault.Ref) {
	t.Helper()
	pool := singleConnPool(t)
	vault, err := keyvault.New(keyvault.Config{RootKey: rootKey(t), Pool: pool})
	if err != nil {
		t.Fatal(err)
	}
	ws := ids.From[ids.WorkspaceKind](ids.NewV7())
	ref, err := vault.Put(t.Context(), ws, []byte("retired-credential"))
	if err != nil {
		t.Fatal(err)
	}
	return pool, vault, ws, ref
}

func TestAConfirmedDeleteClearsTheQueueEntry(t *testing.T) {
	t.Parallel()
	pool, vault, ws, ref := sealed(t)
	retireInTx(t, pool, ref)
	if got := countWhere(t, pool, "vault_secret_retired", ref); got != 1 {
		t.Fatalf("queued %d entries for one ref, want 1", got)
	}
	if !keyvault.DeleteDetached(t.Context(), vault, discardLog(), ws.UUID, ref, "test") {
		t.Fatal("a delete the vault could make reported the credential as kept")
	}
	if got := countWhere(t, pool, "vault_secret", ref); got != 0 {
		t.Errorf("the ciphertext outlived its delete")
	}
	if got := countWhere(t, pool, "vault_secret_retired", ref); got != 0 {
		t.Errorf("a destroyed credential is still queued")
	}
}

func TestTheSweepDestroysACredentialWhoseFirstDeleteFailed(t *testing.T) {
	t.Parallel()
	pool, vault, ws, ref := sealed(t)
	retireInTx(t, pool, ref)
	refusing := refusingVault{Vault: vault}
	if keyvault.DeleteDetached(t.Context(), refusing, discardLog(), ws.UUID, ref, "test") {
		t.Fatal("a refused delete reported the credential as gone")
	}

	destroyed, err := keyvault.SweepRetired(t.Context(), pool, refusing, 10)
	if err == nil || destroyed != 0 {
		t.Fatalf("a sweep whose deletes all failed answered %d, %v", destroyed, err)
	}
	if countWhere(t, pool, "vault_secret_retired", ref) != 1 || countWhere(t, pool, "vault_secret", ref) != 1 {
		t.Fatal("a failed sweep dropped the queue entry or the ciphertext")
	}

	destroyed, err = keyvault.SweepRetired(t.Context(), pool, vault, 10)
	if err != nil || destroyed != 1 {
		t.Fatalf("the sweep answered %d, %v; want one destroyed", destroyed, err)
	}
	if countWhere(t, pool, "vault_secret", ref) != 0 || countWhere(t, pool, "vault_secret_retired", ref) != 0 {
		t.Error("the sweep left the ciphertext or its queue entry")
	}
	if destroyed, err := keyvault.SweepRetired(t.Context(), pool, vault, 10); err != nil || destroyed != 0 {
		t.Errorf("a sweep of an empty queue answered %d, %v", destroyed, err)
	}
}

func TestADiscardedCredentialIsQueuedBeforeItsDelete(t *testing.T) {
	t.Parallel()
	pool, vault, ws, ref := sealed(t)
	inTx := func(ctx context.Context, fn func(pgx.Tx) error) error { return pgx.BeginFunc(ctx, pool, fn) }
	keyvault.Discard(t.Context(), errors.New("the write was refused"), inTx, refusingVault{Vault: vault}, discardLog(), ws.UUID, "test", ref, "")
	if countWhere(t, pool, "vault_secret_retired", ref) != 1 {
		t.Fatal("a credential whose discard failed is not queued for the sweep")
	}
	if destroyed, err := keyvault.SweepRetired(t.Context(), pool, vault, 10); err != nil || destroyed != 1 {
		t.Fatalf("the sweep answered %d, %v", destroyed, err)
	}
	if countWhere(t, pool, "vault_secret", ref) != 0 {
		t.Error("the discarded ciphertext outlived the sweep")
	}
}

func TestADiscardAfterACommitOfUnknownOutcomeKeepsTheCredential(t *testing.T) {
	t.Parallel()
	pool, vault, ws, ref := sealed(t)
	inTx := func(ctx context.Context, fn func(pgx.Tx) error) error { return pgx.BeginFunc(ctx, pool, fn) }
	cause := fmt.Errorf("%w: %w", database.ErrCommitOutcomeUnknown, io.ErrUnexpectedEOF)
	keyvault.Discard(t.Context(), cause, inTx, vault, discardLog(), ws.UUID, "test", ref)
	if countWhere(t, pool, "vault_secret", ref) != 1 || countWhere(t, pool, "vault_secret_retired", ref) != 0 {
		t.Error("a credential the landed commit may name was deleted or queued")
	}
}

func TestARefTheVaultKeepsRefusingDoesNotHoldBackTheQueue(t *testing.T) {
	t.Parallel()
	pool, vault, ws, stuck := sealed(t)
	retireInTx(t, pool, stuck)
	behind, err := vault.Put(t.Context(), ws, []byte("queued-behind"))
	if err != nil {
		t.Fatal(err)
	}
	retireInTx(t, pool, behind)
	refusing := refusingOne{Vault: vault, refused: stuck}

	if destroyed, err := keyvault.SweepRetired(t.Context(), pool, refusing, 1); err == nil || destroyed != 0 {
		t.Fatalf("a sweep of the refused ref answered %d, %v", destroyed, err)
	}
	if destroyed, err := keyvault.SweepRetired(t.Context(), pool, refusing, 1); err != nil || destroyed != 1 {
		t.Fatalf("the next sweep answered %d, %v; want the ref behind the refused one destroyed", destroyed, err)
	}
	if countWhere(t, pool, "vault_secret", behind) != 0 {
		t.Error("the ref queued behind a refused one was never reached")
	}
	if countWhere(t, pool, "vault_secret_retired", stuck) != 1 {
		t.Error("the refused ref left the queue")
	}
}

func TestASweepThatCannotReadTheQueueSaysSo(t *testing.T) {
	t.Parallel()
	pool, vault, _, _ := sealed(t)
	closed, err := testdb.OwnPoolFromConfig(t.Context(), pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	if destroyed, err := keyvault.SweepRetired(t.Context(), closed, vault, 10); err == nil || destroyed != 0 {
		t.Fatalf("a sweep on a closed pool answered %d, %v; want the failed read", destroyed, err)
	}
}

// poolClosingVault deletes for real, then closes the sweep's pool, so the sweep
// loses the database between the vault's delete and the queue's.
type poolClosingVault struct {
	keyvault.Vault
	sweep *pgxpool.Pool
}

func (v poolClosingVault) Delete(ctx context.Context, ws ids.WorkspaceID, ref keyvault.Ref) error {
	err := v.Vault.Delete(ctx, ws, ref)
	v.sweep.Close()
	return err
}

func TestASweepThatLosesTheDatabaseAfterADeleteSaysSo(t *testing.T) {
	t.Parallel()
	pool, vault, ws, ref := sealed(t)
	retireInTx(t, pool, ref)
	sweep, err := testdb.OwnPoolFromConfig(t.Context(), pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	destroyed, err := keyvault.SweepRetired(t.Context(), sweep, poolClosingVault{Vault: vault, sweep: sweep}, 10)
	if err == nil || destroyed != 0 {
		t.Fatalf("a sweep that lost its pool answered %d, %v; want the failed queue clear", destroyed, err)
	}
	if _, err := vault.Get(t.Context(), ws, ref); !errors.Is(err, keyvault.ErrNotFound) {
		t.Fatalf("reading the swept secret answered %v; want ErrNotFound", err)
	}
}
