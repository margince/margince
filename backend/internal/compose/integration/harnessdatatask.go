// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RunDataTask seeds one data task and runs its batches on the test clock until
// the task has no work left.
func (e *Env) RunDataTask(ctx context.Context, t *testing.T, task datatask.Task) {
	t.Helper()
	runDataTask(ctx, t, e.Pool, task, nil)
}

// RunDataTaskUntil is RunDataTask that stops once stop holds, such as after a
// failure a test injected. Without it the task retries the failure until it is
// failed for good, and a failed task does not resume.
func (e *Env) RunDataTaskUntil(ctx context.Context, t *testing.T, task datatask.Task, stop func() bool) {
	t.Helper()
	runDataTask(ctx, t, e.Pool, task, stop)
}

// RunDataTask is Env.RunDataTask for the search fixture's database.
func (e *SearchEnv) RunDataTask(ctx context.Context, t *testing.T, task datatask.Task) {
	t.Helper()
	runDataTask(ctx, t, e.Pool, task, nil)
}

// RunDataTaskUntil is Env.RunDataTaskUntil for the search fixture's database.
func (e *SearchEnv) RunDataTaskUntil(ctx context.Context, t *testing.T, task datatask.Task, stop func() bool) {
	t.Helper()
	runDataTask(ctx, t, e.Pool, task, stop)
}

func runDataTask(ctx context.Context, t *testing.T, pool *pgxpool.Pool, task datatask.Task, stop func() bool) {
	t.Helper()
	now := clocktest.Now(t)
	engine, err := datatask.New(pool, []datatask.Task{task}, "test", func() time.Time { return now },
		func(context.Context, pgx.Tx, datatask.Progress) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	DrainDataTask(ctx, t, engine, &now, stop)
}

// DrainDataTask executes batches until stop holds, or until the engine reports
// no work and is not busy. Other tests share the global executor lock and the
// database, so a fixed number of Execute calls can stop short. The engine's
// clock must read *now, which moves past each retry wait.
func DrainDataTask(ctx context.Context, t *testing.T, engine *datatask.Engine, now *time.Time, stop func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for stop == nil || !stop() {
		outcome, err := engine.Execute(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if ctx.Err() != nil {
			t.Fatal("data task still had work after a minute of batches")
		}
		if outcome.Wait > 0 {
			*now = now.Add(outcome.Wait)
			continue
		}
		if !outcome.More && !outcome.Busy {
			return
		}
	}
}

// RestrictActivity seeds a retention hold with the evidence the database requires.
func (e *Env) RestrictActivity(t *testing.T, activity ids.UUID) {
	t.Helper()
	e.WsExec(t, `INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
 VALUES ($1, 'controller_pin', now(), 'Datenschutz', 'litigation hold')`, activity)
	e.WsExec(t, `UPDATE activity SET restricted_at = now(), archived_at = coalesce(archived_at, now()), restricted_reason = 'litigation hold',
 restricted_until = now() + interval '1 year', retention_class = 'commercial_correspondence', retention_class_at = now() WHERE id = $1`, activity)
}
