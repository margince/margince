// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A question that reopens after an answer that took four or five tries starts
// the schedule over. Carrying the old count would give it one try, or none.
func TestEveryPathThatReopensAThreadStartsItsTriesOver(t *testing.T) {
	t.Parallel()
	for _, spent := range []int{4, 5} {
		for name, reopen := range map[string]func(ctx context.Context, tx pgx.Tx, key string, seat ids.UUID) error{
			"merge": func(ctx context.Context, tx pgx.Tx, key string, _ ids.UUID) error {
				return ThreadVerdictMergeTx(ctx, tx, key+"-from", key)
			},
			"unseen sender": func(ctx context.Context, tx pgx.Tx, key string, seat ids.UUID) error {
				actor := principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalHuman, UserID: seat})
				return reopenClearedThreadTx(actor, tx, key)
			},
			"sibling": func(ctx context.Context, tx pgx.Tx, key string, seat ids.UUID) error {
				at := ids.NewV7()
				if _, err := tx.Exec(ctx, `
					INSERT INTO activity (id, kind, subject, body, direction, source_system, source_id,
					                      source, captured_by, thread_key, audience, audience_reason)
					VALUES ($1, 'email', 'Re', 'body', 'inbound', 'gmail', $2, 'gmail:'||$2,
					        'connector:gmail', $3, 'participants', 'pending_verdict')`,
					at, "reopen-"+at.String(), key); err != nil {
					return err
				}
				return reopenAtSiblingTx(ctx, tx, key, seat, at)
			},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				ctx := context.Background()
				tx, err := ownerConn(t).Begin(ctx)
				if err != nil {
					t.Fatalf("beginning: %v", err)
				}
				defer rollback(t, tx)
				_, seat := twoSeats(t, tx)
				key := "reopen-" + name
				seedVerdict(t, tx, key, seat, VerdictCleared)
				seedVerdict(t, tx, key+"-from", seat, VerdictCleared)
				if _, err := tx.Exec(ctx, `UPDATE capture_thread_verdict SET attempts = $1, disposition_reason = 'wrong_id'
					WHERE user_id = $2`, spent, seat); err != nil {
					t.Fatalf("spending the tries: %v", err)
				}
				if err := reopen(ctx, tx, key, seat); err != nil {
					t.Fatalf("reopening: %v", err)
				}
				var attempts int
				var status string
				var reason *string
				if err := tx.QueryRow(ctx, `SELECT attempts, status, disposition_reason FROM capture_thread_verdict
					WHERE user_id = $1 AND thread_key = $2`, seat, key).Scan(&attempts, &status, &reason); err != nil {
					t.Fatalf("reading the reopened question: %v", err)
				}
				if status != VerdictPending || attempts != 0 || reason != nil {
					t.Fatalf("after %d tries the reopened question is %s with %d tries and reason %v, want pending with none",
						spent, status, attempts, reason)
				}
			})
		}
	}
}
