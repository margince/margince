// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/platform/database/textbounds"
)

// A source's text past its column's limit is cut. A refused terminal state
// would leave the row live, because every redelivery is refused the same way.
func TestAIActivityAnOversizedTextLandsCutToItsColumn(t *testing.T) {
	t.Parallel()
	a := newAIActivityEnv(t)
	done := a.build(change{attempt: 1, state: "done"})
	done.Summary = strings.Repeat("s", 2000)
	done.DegradeReason = strings.Repeat("r", 5000)
	done.SubjectLabel = strings.Repeat("l", 1000)
	applied, err := a.store.ApplyStateChange(a.env.Admin(), done)
	if err != nil || !applied {
		t.Fatalf("an oversized terminal change: applied=%v err=%v, want it to land", applied, err)
	}
	var state, summary, reason, label string
	if err := a.env.Pool.QueryRow(context.Background(),
		`SELECT state, summary, degrade_reason, subject_label FROM ai_task_run WHERE source = $1 AND occurrence_key = $2`,
		"attachment_extraction", a.occurrenceKey).Scan(&state, &summary, &reason, &label); err != nil {
		t.Fatal(err)
	}
	if state != "done" {
		t.Errorf("state = %q, want done", state)
	}
	for column, got := range map[string]string{
		"public.ai_task_run.summary": summary, "public.ai_task_run.degrade_reason": reason, "public.ai_task_run.subject_label": label,
	} {
		if n := utf8.RuneCountInString(got); n != textbounds.LimitOf(column) {
			t.Errorf("%s holds %d characters, want it cut to %d", column, n, textbounds.LimitOf(column))
		}
	}
}

// A source's own terminal state that arrives after the sweep closed its row as
// abandoned replaces the sweep's verdict at the same attempt.
func TestAIActivityALateTerminalStateReplacesTheSweepsVerdict(t *testing.T) {
	t.Parallel()
	a := newAIActivityEnv(t)
	lease := a.leasedUntil(time.Minute)
	a.apply(t, change{attempt: 1, state: "running", staleAfter: lease})
	if closed, err := a.store.CloseAbandonedRuns(a.env.Admin(), time.Time{}, lease.Add(time.Hour)); err != nil || closed != 1 {
		t.Fatalf("the sweep closed %d rows (err %v), want 1", closed, err)
	}
	if !a.applyChange(t, change{attempt: 1, state: "done"}) {
		t.Fatal("the source's late done was refused after the sweep's abandoned verdict")
	}
	if got := a.read(t); got.State != "done" || got.DegradeReason != nil {
		t.Errorf("the row reads %s (reason %v), want done with no reason", got.State, got.DegradeReason)
	}
	if a.applyChange(t, change{attempt: 1, state: "failed", degradeReason: "abandoned"}) {
		t.Error("a second abandoned verdict replaced the source's done at the same attempt")
	}
}
