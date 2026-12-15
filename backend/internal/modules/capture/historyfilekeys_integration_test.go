// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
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

func TestAStartRefusesAFileTheReaperAlreadyClaimed(t *testing.T) {
	t.Parallel()
	ctx, reg, _, _ := newCaptureRegistryFixture(t)
	connectFixtureConnection(ctx, t, reg)
	owner, _ := setupCaptureDB(t)
	if _, err := owner.Exec(ctx, `INSERT INTO stored_object_intent (storage_key, kind, reaping_since) VALUES ('ws/u/claimed.pst', 'history_file', now())`); err != nil {
		t.Fatal(err)
	}
	actor, _ := principal.Actor(ctx)
	_, err := reg.StartFileBackfill(ctx, capture.ProviderMailbox("gmail"), ids.From[ids.UserKind](actor.UserID),
		[]byte(`{"file":"ws/u/claimed.pst"}`), connector.BackfillEstimate{Messages: 1},
		func(context.Context) error { return nil },
		func(context.Context, pgx.Tx, ids.UUID) error { return nil })
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a start over a claimed file = %v, want not found", err)
	}
}

func TestACancelledFileRunQueuesItsFileAndIndexForTheReaper(t *testing.T) {
	t.Parallel()
	ctx, reg, _ := admissionRunWith(t, &checkpointHistory{})
	owner, _ := setupCaptureDB(t)
	if _, err := owner.Exec(ctx, `UPDATE capture_backfill SET window_months = NULL, source = '{"file":"ws/u/cancel-1.pst"}' WHERE status IN ('queued','running')`); err != nil {
		t.Fatal(err)
	}
	actor, _ := principal.Actor(ctx)
	if _, err := reg.CancelBackfill(ctx, capture.ProviderMailbox("gmail"), ids.From[ids.UserKind](actor.UserID)); err != nil {
		t.Fatal(err)
	}
	rows, err := owner.Query(ctx, `SELECT storage_key FROM stored_object_intent WHERE kind = 'history_file' AND reaped_at IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ws/u/cancel-1.pst", "ws/u/cancel-1.json"} {
		if !slices.Contains(keys, want) {
			t.Errorf("ledger keys %v lack %s", keys, want)
		}
	}
}
