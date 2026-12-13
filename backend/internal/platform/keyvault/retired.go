// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package keyvault

// A sealed credential that no row names can only be found again through
// vault_secret_retired. The row is written in the transaction that stops naming
// the ref, so a failed delete after the commit leaves it queued for the sweep.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// TxRunner runs fn in one transaction: a module's own transaction seam.
type TxRunner func(ctx context.Context, fn func(pgx.Tx) error) error

// Retire queues ref for deletion in tx, the transaction that stops using it. A
// disconnected or archived row that can never be used again may still name it;
// a row that can is never Retire's to queue. An empty ref queues nothing.
func Retire(ctx context.Context, tx pgx.Tx, ref Ref, lifecycle string) error {
	if ref == "" {
		return nil
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO vault_secret_retired (ref, lifecycle) VALUES ($1, $2) ON CONFLICT (ref) DO NOTHING`,
		string(ref), lifecycle); err != nil {
		return fmt.Errorf("keyvault: queueing secret %s for deletion: %w", refLogSafe(ref), err)
	}
	return nil
}

// Discard destroys refs that no committed row ever named: a credential sealed
// for a transaction that then failed or was refused. Each is queued in a short
// transaction of its own first, so a failed delete leaves it to the sweep.
// cause is that transaction's error. A COMMIT whose outcome is unknown may have
// landed, so its refs are kept: an orphan is inert, a deleted live one is not.
func Discard(ctx context.Context, cause error, inTx TxRunner, v Vault, log *slog.Logger, ws ids.UUID, lifecycle string, refs ...Ref) {
	if errors.Is(cause, database.ErrCommitOutcomeUnknown) {
		log.WarnContext(ctx, "keyvault: a commit's outcome is unknown, so the credential it may name was kept",
			"lifecycle", lifecycle, "workspace", ws.String(), "err", cause)
		return
	}
	queueCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), CleanupTimeout)
	defer cancel()
	err := inTx(queueCtx, func(tx pgx.Tx) error {
		for _, ref := range refs {
			if err := Retire(queueCtx, tx, ref, lifecycle); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.ErrorContext(ctx, "keyvault: a credential no row names could not be queued for deletion; only the delete below can destroy it",
			"lifecycle", lifecycle, "workspace", ws.String(), "err", err)
	}
	for _, ref := range refs {
		DeleteDetached(ctx, v, log, ws, ref, lifecycle)
	}
}

// SweepRetired destroys up to limit queued refs, oldest first, and clears each
// entry once the vault confirms its delete. It answers how many it destroyed,
// and every delete that failed. A failed entry goes to the back of the queue,
// so refs the vault keeps refusing never hold back the ones behind them.
func SweepRetired(ctx context.Context, pool *pgxpool.Pool, v Vault, limit int) (int, error) {
	if v == nil {
		return 0, errors.New("keyvault: configure a vault for this installation, so queued credentials can be destroyed")
	}
	refs, err := queuedRefs(ctx, pool, limit)
	if err != nil {
		return 0, err
	}
	destroyed := 0
	var failed []error
	for _, ref := range refs {
		if err := destroyQueued(ctx, pool, v, ref); err != nil {
			failed = append(failed, err, requeue(ctx, pool, ref))
			continue
		}
		destroyed++
	}
	return destroyed, errors.Join(failed...)
}

func requeue(ctx context.Context, pool *pgxpool.Pool, ref Ref) error {
	if _, err := pool.Exec(ctx, `UPDATE vault_secret_retired SET retired_at = now() WHERE ref = $1`, string(ref)); err != nil {
		return fmt.Errorf("keyvault: moving queued secret %s to the back of the queue: %w", refLogSafe(ref), err)
	}
	return nil
}

func queuedRefs(ctx context.Context, pool *pgxpool.Pool, limit int) ([]Ref, error) {
	rows, err := pool.Query(ctx, `SELECT ref FROM vault_secret_retired ORDER BY retired_at, ref LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("keyvault: reading the credentials queued for deletion: %w", err)
	}
	queued, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("keyvault: reading the credentials queued for deletion: %w", err)
	}
	refs := make([]Ref, len(queued))
	for i, ref := range queued {
		refs[i] = Ref(ref)
	}
	return refs, nil
}

// destroyQueued deletes one queued ref under the workspace the ref names. A
// malformed ref addresses no secret, so only its queue entry goes.
func destroyQueued(ctx context.Context, pool *pgxpool.Pool, v Vault, ref Ref) error {
	cleanupCtx, cancel := context.WithTimeout(ctx, CleanupTimeout)
	defer cancel()
	if parsed, err := ref.parse(); err == nil {
		if err := v.Delete(cleanupCtx, parsed.workspace, ref); err != nil {
			return fmt.Errorf("keyvault: destroying queued secret %s: %w", refLogSafe(ref), err)
		}
	}
	if _, err := pool.Exec(cleanupCtx, `DELETE FROM vault_secret_retired WHERE ref = $1`, string(ref)); err != nil {
		return fmt.Errorf("keyvault: clearing the queue entry of destroyed secret %s: %w", refLogSafe(ref), err)
	}
	return nil
}
