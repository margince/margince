// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// A preview queues for a thread somebody else holds. Cancelled there, it answers
// with the error and never with a decision a caller could send on.
//
// Mutation: drop the thread wait from decidePreviewTx, and the preview never
// waits behind the thread's holder.
func TestAPreviewQueuesForItsThreadBeforeItDecides(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	const thread = "held-thread"
	anchor := e.inboundFrom(t, thread, e.address, clocktest.Now(t))

	held := e.store.db.Tx(e.ctx, func(holder pgx.Tx) error {
		if err := storekit.LockThreadKeysTx(e.ctx, holder, thread); err != nil {
			return err
		}
		ctx, cancel := context.WithCancel(e.ctx)
		defer cancel()
		var set commsauthz.DecisionSet
		var previewErr error
		returned := make(chan struct{})
		go func() {
			defer close(returned)
			set, previewErr = e.gate.Preview(ctx, commsauthz.Request{
				Recipients: []connector.Recipient{{Email: e.address}}, AnchorActivityID: anchor,
			})
		}()
		testdb.AwaitQueuedBehind(t, e.owner, int32(holder.Conn().PgConn().PID()), 1, returned, "the preview")
		cancel()
		<-returned
		if !errors.Is(previewErr, context.Canceled) {
			t.Errorf("a preview cancelled in the queue → %v, want the cancellation", previewErr)
		}
		if len(set.Decisions) != 0 {
			t.Errorf("a preview that never got its thread decided %+v", set.Decisions)
		}
		return nil
	})
	if held != nil {
		t.Fatalf("holding the thread: %v", held)
	}
}
