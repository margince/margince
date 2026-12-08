// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/aiactivity"
	"github.com/margince/margince/backend/internal/platform/database/textbounds"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// longSummary is a final summary past the projection column's limit, as a
// scheduled run writes on a busy night.
func longSummary() json.RawMessage {
	return json.RawMessage(`{"summary":"` + strings.Repeat("Deal at risk. ", 150) + `"}`)
}

func (f *runnerFixture) finishedRun(t *testing.T) ids.UUID {
	t.Helper()
	ctx := f.env.AgentCtxWithPassport(f.passport.UUID)
	runID, created, err := f.runs.StartRun(ctx, f.spec, f.trigger, f.passport)
	if err != nil || !created {
		t.Fatalf("StartRun: created=%t err=%v", created, err)
	}
	f.drain(t)
	if err := f.runs.SaveOutcome(ctx, runID, runner.Result{Outcome: runner.OutcomeCompleted, Final: longSummary()}); err != nil {
		t.Fatalf("SaveOutcome: %v", err)
	}
	return runID
}

func (f *runnerFixture) projectedSummary(t *testing.T) string {
	t.Helper()
	var summary string
	if err := f.env.Pool.QueryRow(context.Background(),
		`SELECT summary FROM ai_task_run WHERE source = $1 AND occurrence_key = $2`,
		runner.ActivitySource, f.spec.Name+":"+f.trigger).Scan(&summary); err != nil {
		t.Fatal(err)
	}
	return summary
}

// A run whose summary is longer than the projection's column still finishes:
// the row ends done with the summary cut, and leaves "Running now".
func TestARunWithALongSummaryFinishesInTheFeed(t *testing.T) {
	t.Parallel()
	f := newRunnerFixture(t)
	f.finishedRun(t)
	f.drain(t)

	live, settled := f.feed(t)
	if len(live) != 0 || len(settled) != 1 || settled[0].State != "done" {
		t.Fatalf("live = %d, settled = %+v; want one done occurrence and none running", len(live), settled)
	}
	if n := utf8.RuneCountInString(f.projectedSummary(t)); n != textbounds.LimitOf("public.ai_task_run.summary") {
		t.Errorf("the projected summary holds %d characters, want it cut to the column's %d", n, textbounds.LimitOf("public.ai_task_run.summary"))
	}
}

// reannounce runs the repair over every stranded run, as its data task does.
func (f *runnerFixture) reannounce(t *testing.T) []ids.UUID {
	t.Helper()
	ctx := principal.SystemActing(f.env.Admin(), "system:datatask-test")
	var repaired []ids.UUID
	err := f.env.DB().Tx(ctx, func(tx pgx.Tx) error {
		var err error
		repaired, err = f.runs.ReannounceStrandedRunsTx(ctx, tx, f.dbNow(t).Add(-time.Hour), ids.Nil, 10)
		return err
	})
	if err != nil {
		t.Fatalf("re-announcing stranded runs: %v", err)
	}
	return repaired
}

// A completed run whose terminal event never landed is repaired to done. That
// holds while its row is still live, and after the sweep closed it as
// abandoned. A second pass finds nothing left.
func TestTheRepairFinishesARunWhoseTerminalEventNeverLanded(t *testing.T) {
	t.Parallel()
	for name, closedBySweep := range map[string]bool{"still running": false, "closed by the sweep": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newRunnerFixture(t)
			runID := f.finishedRun(t)
			// The terminal envelope is never delivered, as when the projection refused it.
			if err := f.env.DB().Tx(context.Background(), func(tx pgx.Tx) error {
				var staged int
				err := tx.QueryRow(context.Background(), `SELECT count(*) FROM event_outbox
					WHERE envelope->>'type' = 'ai_task.state_changed' AND envelope->'payload'->>'source' = $1`,
					runner.ActivitySource).Scan(&staged)
				f.delivered = staged
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if closedBySweep {
				far := f.dbNow(t).Add(365 * 24 * time.Hour)
				if closed, err := aiactivity.NewStore(f.env.DB()).CloseAbandonedRuns(f.env.Admin(), time.Time{}, far); err != nil || closed != 1 {
					t.Fatalf("the sweep closed %d rows (err %v), want 1", closed, err)
				}
			}
			if live, _ := f.feed(t); !closedBySweep && len(live) != 1 {
				t.Fatalf("before the repair %d occurrences are live, want the stranded one", len(live))
			}

			if repaired := f.reannounce(t); len(repaired) != 1 || repaired[0] != runID {
				t.Fatalf("repaired %v, want the stranded run %s", repaired, runID)
			}
			f.drain(t)
			live, settled := f.feed(t)
			if len(live) != 0 || len(settled) != 1 || settled[0].State != "done" {
				t.Fatalf("after the repair live = %d, settled = %+v; want one done occurrence", len(live), settled)
			}
			if again := f.reannounce(t); len(again) != 0 {
				t.Errorf("a second pass repaired %v, want nothing left", again)
			}
		})
	}
}
