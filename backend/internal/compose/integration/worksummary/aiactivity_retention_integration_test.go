// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package worksummary

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/abandonedruns"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/modules/aiactivity"
)

// liveOccurrence files one running occurrence of source whose lease ran out
// pastLease before now.
func liveOccurrence(t *testing.T, e *recordfixture.Env, source, key string, now time.Time, pastLease time.Duration) {
	t.Helper()
	leaseEnd := now.Add(-pastLease)
	e.WsExec(t, `INSERT INTO ai_task_run (source, occurrence_key, kind, actor_scope, state, queued_at, started_at, stale_after)
		VALUES ($1, $2, 'test', 'workspace', 'running', $3, $3, $4)`, source, key, leaseEnd.Add(-time.Hour), leaseEnd)
}

// The retention pass's cutoffs close a live occurrence a day past its lease,
// whatever its source, and a router's two hours past. A younger one stays live.
func TestTheRetentionCutoffsCloseALiveOccurrenceOnlyPastItsSourcesGrace(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	var now time.Time
	if err := e.Pool.QueryRow(context.Background(), `SELECT now()`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	liveOccurrence(t, e, "agent_runner", "runner:25h", now, 25*time.Hour)
	liveOccurrence(t, e, "agent_runner", "runner:23h", now, 23*time.Hour)
	liveOccurrence(t, e, "ai_router", "router:3h", now, 3*time.Hour)
	liveOccurrence(t, e, "ai_router", "router:1h", now, time.Hour)

	router, other := abandonedruns.Cutoffs(now)
	if _, err := aiactivity.NewStore(e.DB()).CloseAbandonedRuns(e.Admin(), router, other); err != nil {
		t.Fatalf("the retention sweep: %v", err)
	}
	for key, want := range map[string]string{
		"runner:25h": "failed abandoned", "runner:23h": "running ",
		"router:3h": "failed abandoned", "router:1h": "running ",
	} {
		if got := e.WsScalar(t, `SELECT state || ' ' || coalesce(degrade_reason, '') FROM ai_task_run WHERE occurrence_key = $1`, key); got != want {
			t.Errorf("%s reads %q after the sweep, want %q", key, got, want)
		}
	}
}

func TestAbandonedQueueHasNoStartAndCanRetry(t *testing.T) {
	t.Parallel()
	a := newAIActivityEnv(t)
	ctx, cancel := context.WithTimeout(a.env.Admin(), 10*time.Second)
	defer cancel()
	expired := a.queuedAt.Add(-25 * time.Hour)
	a.apply(t, change{attempt: 1, state: "queued", staleAfter: &expired})
	router, other := abandonedruns.Cutoffs(a.queuedAt)
	if n, err := a.store.CloseAbandonedRuns(ctx, router, other); err != nil || n != 1 {
		t.Fatalf("closed %d, want 1, error %v", n, err)
	}
	row := a.read(t)
	if row.State != "failed" || row.StartedAt != nil || row.FinishedAt == nil || row.StaleAfter != nil || row.DegradeReason == nil || *row.DegradeReason != "abandoned" {
		t.Fatalf("pre-start failure = %+v", row)
	}
	a.apply(t, change{attempt: 2, state: "queued", staleAfter: &expired})
	// A source renewing a lease already holds its row lock.
	if err := a.env.DB().Tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT id FROM ai_task_run WHERE occurrence_key = $1 FOR UPDATE`, a.occurrenceKey); err != nil {
			return err
		}
		n, err := a.store.CloseAbandonedRuns(ctx, router, other)
		if n != 0 {
			t.Errorf("closed %d locked occurrences", n)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	active := a.queuedAt.Add(time.Hour)
	a.apply(t, change{attempt: 2, state: "queued", staleAfter: &active})
	if n, err := a.store.CloseAbandonedRuns(ctx, router, other); err != nil || n != 0 {
		t.Fatalf("closed %d after renewal, want 0, error %v", n, err)
	}
	if row = a.read(t); row.State != "queued" || row.DegradeReason != nil || row.FinishedAt != nil || row.Attempt != 2 {
		t.Fatalf("renewed attempt = %+v", row)
	}
}
