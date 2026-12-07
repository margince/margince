// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type captureRetryArgs struct {
	Connection ids.UUID `json:"connection_id"`
	Raw        ids.UUID `json:"raw_capture_id"`
}

func (captureRetryArgs) Kind() string { return "noop" }

type unrelatedCaptureArgs struct{ captureRetryArgs }

func (unrelatedCaptureArgs) Kind() string { return envelopeArgs{}.Kind() }

func TestCaptureRetrySkipsMissingOriginalsAndKeepsAccountKindAndStateBoundaries(t *testing.T) {
	t.Parallel()
	runner, pool := migratedAppPool(t, func(workers *river.Workers) { river.AddWorker(workers, &envelopeWorker{}) })
	workspace, account, retained := ids.NewV7(), ids.NewV7(), ids.NewV7()
	ctx := t.Context()
	db := database.BindTo(pool, ids.From[ids.WorkspaceKind](workspace))
	enqueue := func(connection, raw ids.UUID) {
		t.Helper()
		if err := runner.Enqueue(ctx, captureRetryArgs{Connection: connection, Raw: raw}, &river.InsertOpts{MaxAttempts: 1}); err != nil {
			t.Fatal(err)
		}
	}
	// Missing originals precede the retained one, beyond a candidate page.
	for range 101 {
		enqueue(account, ids.NewV7())
	}
	enqueue(account, retained)
	if err := runner.Enqueue(ctx, unrelatedCaptureArgs{captureRetryArgs{Connection: account, Raw: retained}}, &river.InsertOpts{MaxAttempts: 1}); err != nil {
		t.Fatal(err)
	}
	enqueue(ids.NewV7(), retained)
	if _, err := pool.Exec(ctx, `UPDATE river_job SET state='discarded', attempt=max_attempts, finalized_at=now()`); err != nil {
		t.Fatal(err)
	}
	enqueue(account, retained)
	var count int
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		count, err = runner.RetryCaptureJobsTx(ctx, tx, account, []string{captureRetryArgs{}.Kind()}, func(raw ids.UUID, link string) (bool, error) { return raw == retained, nil })
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("retried %d jobs, want only retained discarded work for this account and kind", count)
	}
	var retried, queued, discarded int
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE state='available' AND max_attempts>attempt),
 count(*) FILTER (WHERE state='available'), count(*) FILTER (WHERE state='discarded') FROM river_job`).Scan(&retried, &queued, &discarded); err != nil {
		t.Fatal(err)
	}
	if retried != 2 || queued != 2 || discarded != 103 {
		t.Fatalf("retry changed the wrong jobs: retryable=%d queued=%d discarded=%d", retried, queued, discarded)
	}
	if err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
		_, err := runner.RetryCaptureJobsTx(context.Background(), tx, account, []string{captureRetryArgs{}.Kind()}, func(ids.UUID, string) (bool, error) {
			t.Fatal("retry without an installation read retained data")
			return false, nil
		})
		if !errors.Is(err, database.ErrNotBootstrapped) {
			t.Fatalf("retry without an installation returned %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCaptureRetryKeepsProgressWhenARedeliveryAlreadyOwnsTheWork(t *testing.T) {
	t.Parallel()
	runner, pool := migratedAppPool(t)
	ctx := t.Context()
	db := database.BindTo(pool, ids.From[ids.WorkspaceKind](ids.NewV7()))
	connection := ids.NewV7()
	args := captureRetryArgs{Connection: connection, Raw: ids.NewV7()}
	unique := &river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByArgs: true}}
	if err := runner.Enqueue(ctx, args, unique); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE river_job SET state='discarded', attempt=max_attempts, finalized_at=now()`); err != nil {
		t.Fatal(err)
	}
	if err := runner.Enqueue(ctx, args, unique); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE river_job SET state='completed', finalized_at=now() WHERE state='available'`); err != nil {
		t.Fatal(err)
	}
	if err := runner.Enqueue(ctx, captureRetryArgs{Connection: connection, Raw: ids.NewV7()}, unique); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE river_job SET state='discarded', attempt=max_attempts, finalized_at=now() WHERE state='available'`); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		count, err = runner.RetryCaptureJobsTx(ctx, tx, connection, []string{args.Kind()}, func(ids.UUID, string) (bool, error) { return true, nil })
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("retried %d jobs, want the unsuperseded failure", count)
	}
	var completed, available, discarded int
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER(WHERE state='completed'), count(*) FILTER(WHERE state='available'),count(*) FILTER(WHERE state='discarded') FROM river_job`).Scan(&completed, &available, &discarded); err != nil {
		t.Fatal(err)
	}
	if completed != 1 || available != 1 || discarded != 0 {
		t.Fatalf("completed=%d available=%d discarded=%d", completed, available, discarded)
	}
}
