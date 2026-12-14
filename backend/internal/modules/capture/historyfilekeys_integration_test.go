// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestAFinishedFileRunQueuesItsFileAndIndexForTheReaper(t *testing.T) {
	t.Parallel()
	ctx, reg, id := admissionRunWith(t, &checkpointHistory{})
	owner, _ := setupCaptureDB(t)
	if _, err := owner.Exec(ctx, `UPDATE capture_backfill SET window_months = NULL, source = '{"file":"ws/u/ref-1.pst"}' WHERE id = @run`, pgx.NamedArgs{"run": id}); err != nil {
		t.Fatal(err)
	}
	reg.WithFilePager(func(context.Context, connector.Auth, json.RawMessage, time.Time, string, connector.Sink) (connector.BackfillPageResult, error) {
		return connector.BackfillPageResult{Scanned: 1}, nil
	})
	queue := &recordedBackfillQueue{generations: map[ids.UUID]int64{}}
	if err := reg.DispatchBackfills(ctx, queue.scheduler(), false); err != nil {
		t.Fatal(err)
	}
	if _, completed, _, err := reg.RunBackfillExecution(ctx, id, queue.generations[id], queue.scheduler()); err != nil || !completed {
		t.Fatalf("run completed=%v: %v", completed, err)
	}
	rows, err := owner.Query(ctx, `SELECT storage_key FROM stored_object_intent WHERE kind = 'history_file' AND reaped_at IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ws/u/ref-1.pst", "ws/u/ref-1.json"} {
		if !slices.Contains(keys, want) {
			t.Errorf("ledger keys %v lack %s", keys, want)
		}
	}
}
