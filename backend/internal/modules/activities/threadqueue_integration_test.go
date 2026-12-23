// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// holdThread puts the anchor in a conversation another transaction holds until
// the test ends.
func (e *sendEnv) holdThread(t *testing.T, anchor ids.ActivityID) {
	t.Helper()
	ctx := context.Background()
	var key string
	if err := e.owner.QueryRow(ctx, `UPDATE activity SET thread_key = coalesce(thread_key, 'held-thread')
		WHERE id = @anchor RETURNING thread_key`, pgx.NamedArgs{"anchor": anchor}).Scan(&key); err != nil {
		t.Fatalf("threading the anchor: %v", err)
	}
	holder, err := e.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := holder.Rollback(context.Background()); err != nil {
			t.Errorf("releasing the thread: %v", err)
		}
	})
	if err := storekit.LockThreadKeysTx(ctx, holder, key); err != nil {
		t.Fatalf("holding the thread: %v", err)
	}
}

// A reply that is cancelled while it queues ends there, before any write.
//
// Mutation: drop the thread wait from either writer, and the reply never waits
// behind the thread's holder.
func TestAReplyQueuesForItsThreadBeforeItWritesAnything(t *testing.T) {
	t.Parallel()
	for _, transport := range []string{"mail", "chat"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			e := setupSend(t)
			ctx, cancel := context.WithCancel(e.as(principal.RowScopeAll))
			defer cancel()
			var staged int
			var sendErr error
			held, returned := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(returned)
				staged, sendErr = e.sendWhile(ctx, t, transport, func(anchor ids.ActivityID) {
					e.holdThread(t, anchor)
					close(held)
				})
			}()
			select {
			case <-held:
			case <-returned:
				t.Fatalf("the reply ended before its thread was held: %v", sendErr)
			}
			testdb.AwaitQueuedBehind(t, e.owner, int32(e.owner.PgConn().PID()), 1, returned, "the "+transport+" reply")
			cancel()
			<-returned
			if !errors.Is(sendErr, context.Canceled) {
				t.Fatalf("a reply cancelled in the queue → %v, want the cancellation", sendErr)
			}
			if staged != 0 || e.outboundCount(t) != 0 {
				t.Fatalf("a reply that never got its thread staged %d deliveries and logged %d activities, want none", staged, e.outboundCount(t))
			}
		})
	}
}

// The wait says nothing about the activity. A missing one is for the caller's
// own check to refuse. A broken transaction is still an error.
func TestAThreadWaitLeavesAMissingActivityToItsCaller(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	store := e.store(stubUnsubscribeLinker{})
	ctx := e.as(principal.RowScopeAll)
	err := store.tx(ctx, func(tx pgx.Tx) error {
		for name, activity := range map[string]ids.UUID{"no activity": {}, "an unknown activity": ids.NewV7()} {
			if err := storekit.WaitActivityThreadTx(ctx, tx, activity); err != nil {
				t.Errorf("waiting for the thread of %s → %v, want no answer", name, err)
			}
		}
		if _, err := tx.Exec(ctx, `SELECT 1/0`); err == nil {
			t.Error("the transaction was meant to break here")
		}
		return storekit.WaitActivityThreadTx(ctx, tx, ids.NewV7())
	})
	var broken *pgconn.PgError
	if !errors.As(err, &broken) || broken.Code != pgerrcode.InFailedSQLTransaction {
		t.Fatalf("waiting inside a broken transaction → %v, want its error", err)
	}
}
