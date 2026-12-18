// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"log/slog"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/aiactivity"
)

func TestAIActivityRetentionPurgesSettledRowsEvenWhenClosingFails(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	pool := integration.SchemaPool(t)
	store := aiactivity.NewStore(e.DB())
	now := time.Date(2026, 4, 3, 10, 0, 0, 0, time.UTC)
	expired := now.Add(-30 * 24 * time.Hour)
	run := aiactivity.Change{
		Source: "site_read", OccurrenceKey: "waiting", Kind: "site_read", ActorScope: aiactivity.ScopeWorkspace,
		State: "queued", Attempt: 1, QueuedAt: expired, StaleAfter: &expired,
	}
	if ok, err := store.ApplyStateChange(ctx, run); err != nil || !ok {
		t.Fatalf("queue occurrence: %v, %v", ok, err)
	}
	run.OccurrenceKey = "finished"
	run.State = "done"
	run.StartedAt, run.FinishedAt, run.StaleAfter = &expired, &expired, nil
	if ok, err := store.ApplyStateChange(ctx, run); err != nil || !ok {
		t.Fatalf("settle occurrence: %v, %v", ok, err)
	}

	// Force only the lease repair transaction to fail.
	if _, err := pool.Exec(ctx, `ALTER TABLE ai_task_run ADD CONSTRAINT reject_close CHECK (state <> 'failed')`); err != nil {
		t.Fatal(err)
	}
	worker := aiActivityRetentionWorker{projection: store, now: func() time.Time { return now }, log: slog.Default()}
	if err := worker.Work(ctx, nil); err == nil {
		t.Fatal("lost lease repair error")
	}
	const states = `SELECT string_agg(state, ',') FROM ai_task_run WHERE occurrence_key IN ('waiting','finished')`
	if got := e.WsScalar(t, states); got != "queued" {
		t.Fatalf("after repair failure got %q, want queued only", got)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE ai_task_run DROP CONSTRAINT reject_close`); err != nil {
		t.Fatal(err)
	}
	if err := worker.Work(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := e.WsScalar(t, states); got != "failed" {
		t.Fatalf("after retry got %q, want failed only", got)
	}
}
