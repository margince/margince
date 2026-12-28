// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/jobs"
)

func TestRoutineCheckSkipsEmptyWorkAndRecoversAnImport(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := routineDueWorker{pool: e.Pool}
	ctx := e.Admin()
	failed := errors.New("queue unavailable")
	reject := func(context.Context, []river.InsertManyParams) error { return failed }
	if err := w.dispatch(ctx, reject); err != nil {
		t.Fatalf("idle check: %v", err)
	}
	draft := storedDraft(t, e, blobstore.NewMemory())
	leaveIdle(t, e, draft.ID, 2*importDraftTTL)
	if err := w.dispatch(ctx, reject); !errors.Is(err, failed) {
		t.Fatalf("missing queue failure: %v", err)
	}
	if err := w.dispatch(ctx, func(_ context.Context, batch []river.InsertManyParams) error {
		if len(batch) != 1 || batch[0].Args.Kind() != (ImportRunSweepArgs{}).Kind() {
			t.Fatalf("unexpected batch %v", batch)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sweepOnce(t, e)
	if err := w.dispatch(ctx, reject); err != nil {
		t.Fatalf("settled import kept waking: %v", err)
	}
}

func TestRiverPersistsDeclaredScheduleQueues(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	ctx := e.Admin()
	log := slog.New(slog.DiscardHandler)
	reg, _ := wireJobs(nil, log, censusJobConfig())
	runner, err := jobs.NewInserter(e.Pool, log)
	if err != nil {
		t.Fatal(err)
	}
	for kind, spec := range jobs.Declared() {
		if spec.Cadence.Fixed == 0 && spec.Cadence.Setting == "" {
			continue
		}
		args := reg.wired[kind].args
		if err := runner.Enqueue(ctx, args, periodicInsertOpts(args)); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		var queue string
		if err := e.Pool.QueryRow(ctx, "SELECT queue FROM river_job WHERE kind = $1 ORDER BY id DESC LIMIT 1", kind).Scan(&queue); err != nil || queue != spec.Queue {
			t.Errorf("%s persisted queue %q, want %q (%v)", kind, queue, spec.Queue, err)
		}
	}
}

func TestRoutineCheckOffersPendingApprovals(t *testing.T) {
	t.Parallel()
	e := setupCloseDate(t)
	e.stageServerCard(t)
	assertRoutineWake(t, e.Env, ApprovalAutoApplyArgs{})
}

func assertRoutineWake(t *testing.T, e *integration.Env, want river.JobArgs) {
	t.Helper()
	worker := routineDueWorker{pool: e.Pool}
	var count int
	if err := worker.dispatch(e.Admin(), func(_ context.Context, batch []river.InsertManyParams) error {
		for _, item := range batch {
			if item.Args.Kind() == want.Kind() {
				count++
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("%s got %d wakes, want one", want.Kind(), count)
	}
}
