// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package unsend

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// deliveryJobs is the runner as one delivery sees it: a queued attempt, a
// running one, or neither.
type deliveryJobs struct {
	queued, running bool
	enqueued        int
}

func (j *deliveryJobs) RunNowTx(context.Context, pgx.Tx, ids.UUID) (bool, error) {
	return j.queued, nil
}

func (j *deliveryJobs) CancelTx(context.Context, pgx.Tx, ids.UUID) (bool, error) {
	return j.queued, nil
}

func (j *deliveryJobs) RunningTx(context.Context, pgx.Tx, ids.UUID) (bool, error) {
	return j.running, nil
}

func (j *deliveryJobs) EnqueueTx(context.Context, pgx.Tx, ids.UUID) error {
	j.enqueued++
	return nil
}

func TestTryAgainNowMovesAQueuedAttemptAndQueuesNothingElse(t *testing.T) {
	t.Parallel()
	jobs := &deliveryJobs{queued: true}
	if err := runAttemptNow(context.Background(), nil, jobs, ids.NewV7()); err != nil {
		t.Fatalf("runAttemptNow: %v", err)
	}
	if jobs.enqueued != 0 {
		t.Errorf("%d attempts queued beside the one moved, want none", jobs.enqueued)
	}
}

func TestTryAgainNowIsRefusedWhileAnAttemptRuns(t *testing.T) {
	t.Parallel()
	jobs := &deliveryJobs{running: true}
	if err := runAttemptNow(context.Background(), nil, jobs, ids.NewV7()); !errors.Is(err, activities.ErrAttemptRunning) {
		t.Fatalf("runAttemptNow = %v, want the attempt-running refusal", err)
	}
	if jobs.enqueued != 0 {
		t.Errorf("%d attempts queued beside the running one, want none", jobs.enqueued)
	}
}

func TestTryAgainNowQueuesAnAttemptWhenTheWaitingDeliveryHasNoJob(t *testing.T) {
	t.Parallel()
	jobs := &deliveryJobs{}
	if err := runAttemptNow(context.Background(), nil, jobs, ids.NewV7()); err != nil {
		t.Fatalf("runAttemptNow: %v", err)
	}
	if jobs.enqueued != 1 {
		t.Errorf("%d attempts queued, want one for the delivery whose job is gone", jobs.enqueued)
	}
}
