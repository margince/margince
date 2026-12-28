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
func (e *sendEnv) holdThread(t *testing.T, anchor ids.ActivityID) pgx.Tx {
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
	return holder
}

// A send that is cancelled while it queues ends there, before any write. A held
// message that waits in the queue stays free for a cancel or a correction.
//
// Mutation: drop the thread wait from txQueuedForThread, and no send waits
// behind the thread's holder. Claim the held row before the wait, and the
// message's row is locked while its resume queues.
func TestASendQueuesForItsThreadHoldingNothing(t *testing.T) {
	t.Parallel()
	type send func(ctx context.Context) error
	for name, prepare := range map[string]func(*testing.T, *sendEnv, *recordingStager) (ids.ActivityID, send){
		"mail": func(t *testing.T, e *sendEnv, stager *recordingStager) (ids.ActivityID, send) {
			anchor := e.seedAnchor(t, "", "")
			return anchor, func(ctx context.Context) error {
				_, err := e.store(stubUnsubscribeLinker{}).SendEmail(ctx, FromActivity(anchor), soloSendInput("transactional"), stubConsentGate{}, stager)
				return err
			}
		},
		"chat": func(t *testing.T, e *sendEnv, _ *recordingStager) (ids.ActivityID, send) {
			anchor := e.seedChannelAnchor(t)
			store := e.channelStore(reaches(map[ids.UUID]string{e.linkContact(t, anchor, "Chat Buyer"): testChannelAccount}))
			return anchor, func(ctx context.Context) error {
				_, err := store.SendMessage(ctx, anchor, channelInput(), stubConsentGate{}, &recordingChannelStager{})
				return err
			}
		},
		"held mail": func(t *testing.T, e *sendEnv, stager *recordingStager) (ids.ActivityID, send) {
			anchor := e.seedAnchor(t, "", "")
			store := e.store(stubUnsubscribeLinker{})
			intent := store.holdForReview(e.as(principal.RowScopeAll), FromActivity(anchor), soloSendInput("transactional")).id
			return anchor, func(ctx context.Context) error {
				_, err := store.ResumeHeldSend(ctx, intent, stubConsentGate{}, stager)
				return err
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupSend(t)
			stager := &recordingStager{}
			anchor, run := prepare(t, e, stager)
			before := e.outboundCount(t)
			holder := e.holdThread(t, anchor)

			ctx, cancel := context.WithCancel(e.as(principal.RowScopeAll))
			defer cancel()
			var sendErr error
			returned := make(chan struct{})
			go func() {
				defer close(returned)
				sendErr = run(ctx)
			}()
			testdb.AwaitQueuedBehind(t, e.owner, int32(e.owner.PgConn().PID()), 1, returned, "the "+name+" send")
			if _, err := holder.Exec(t.Context(), `SELECT 1 FROM scheduled_send FOR UPDATE NOWAIT`); err != nil {
				t.Errorf("a waiting message is locked while its send queues: %v", err)
			}
			cancel()
			<-returned
			if !errors.Is(sendErr, context.Canceled) {
				t.Fatalf("a send cancelled in the queue → %v, want the cancellation", sendErr)
			}
			if after := e.outboundCount(t); len(stager.staged) != 0 || after != before {
				t.Fatalf("a send that never got its thread staged %d deliveries and logged %d activities", len(stager.staged), after-before)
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
