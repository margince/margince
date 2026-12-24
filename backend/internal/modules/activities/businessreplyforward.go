// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// SeparateForwardTx gives a forward still held for its member a conversation of its
// own. A caller about to file an activity runs it first, in the same transaction.
func SeparateForwardTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	var provider, thread, source string
	err := tx.QueryRow(ctx, `SELECT a.channel_provider, a.thread_key, a.source_id FROM activity a
		WHERE a.id = $1 AND a.thread_key IS NOT NULL AND a.source_id IS NOT NULL AND `+pendingforward.Predicate("a")+`
		FOR UPDATE OF a`, id).Scan(&provider, &thread, &source)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("activities: reading the conversation of a held forward: %w", err)
	}
	// The forward's own key names this message alone, so no other writer holds it. A
	// lock for each would pass the limit of one transaction when a long chat is filed.
	if err := storekit.LockThreadKeysTx(ctx, tx, thread); err != nil {
		return fmt.Errorf("activities: claiming the conversation of a forward: %w", err)
	}
	tag, err := tx.Exec(ctx, `UPDATE activity SET thread_key = @own_thread, business_chat_link_id = NULL, business_chat_customer_keys = NULL
		WHERE id = @forward AND archived_at IS NULL AND restricted_at IS NULL`, pgx.StrictNamedArgs{"forward": id, "own_thread": connector.ForwardThreadKey(provider, thread, source)})
	if err != nil {
		return fmt.Errorf("activities: giving a forward its own conversation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}
