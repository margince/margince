// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/testdb"
)

// A discard that races a chat filing reads the file's parent after the filing
// commits. Read before the lock, it would archive the filed file with the
// contact as its parent, checked against the contact's authority.
func TestADiscardRacingAChatFilingReadsTheFiledParent(t *testing.T) {
	t.Parallel()
	h := setupHeldChat(t)
	uploader := h.e.Admin()
	held := h.upload(uploader, t, "true")
	message := SeedIDRow(t, OwnerConn(t), `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'note', 'Chat with Lena', now(), 'manual', 'human:x')`)

	// The filing's move, held open so the discard starts while it runs.
	ctx := context.Background()
	filing, err := FreshOwnerConn(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := filing.Exec(ctx, `UPDATE attachment SET entity_type = 'activity', entity_id = $2,
		archived_at = NULL, source = 'upload' WHERE id = $1`, held, message); err != nil {
		t.Fatal(err)
	}
	var holder int32
	if err := filing.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holder); err != nil {
		t.Fatal(err)
	}

	var archiveErr error
	archived := make(chan struct{})
	go func() {
		defer close(archived)
		archiveErr = h.store.ArchiveAttachment(uploader, held)
	}()
	t.Cleanup(func() {
		if err := filing.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Logf("rolling back the filing: %v", err)
		}
		<-archived
	})
	testdb.AwaitQueuedBehind(t, OwnerConn(t), holder, 1, archived, "the discard")
	if err := filing.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-archived

	if archiveErr != nil {
		t.Fatalf("the discard after the filing failed: %v", archiveErr)
	}
	if n := h.e.WsCount(t, `SELECT count(*) FROM audit_log
		 WHERE entity_type = 'attachment' AND entity_id = $1 AND action = 'archive'
		   AND after->>'entity_type' = 'activity'`, held); n != 1 {
		t.Error("the discard archived the filed file under the parent it had before the filing")
	}
}
