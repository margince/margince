// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// How the owed pass reads its backlog: once per group of batches, not once per batch.

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// queue stands in for the unjudged backlog. A read returns the oldest messages,
// and a judged message leaves it, as a stamped one does.
type queue struct {
	waiting []owedCandidate
	limits  []int
	judged  []ids.UUID
	batches []int
}

func newQueue(n int) *queue {
	q := &queue{}
	for range n {
		q.waiting = append(q.waiting, owedCandidate{ID: ids.NewV7()})
	}
	return q
}

func (q *queue) next(limit int) ([]owedCandidate, time.Time, error) {
	q.limits = append(q.limits, limit)
	return slices.Clone(q.waiting[:min(limit, len(q.waiting))]), time.Time{}, nil
}

func (q *queue) judge(_ context.Context, batch []owedCandidate, _ time.Time, _ *sweepCalls) (int, error) {
	q.batches = append(q.batches, len(batch))
	for _, m := range batch {
		q.judged = append(q.judged, m.ID)
	}
	q.waiting = q.waiting[len(batch):]
	return len(batch), nil
}

func quietClassifier() *OwedClassifier {
	return &OwedClassifier{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestTheOwedBacklogIsReadOncePerGroupOfBatches(t *testing.T) {
	q := newQueue(120)
	want := slices.Clone(q.waiting)

	if err := quietClassifier().drain(t.Context(), 500, owedReadGroup, "backlog", q.next, q.judge); err != nil {
		t.Fatalf("drain: %v", err)
	}

	// Three groups of up to fifty, then the read that finds nothing left.
	if !slices.Equal(q.limits, []int{owedReadGroup, owedReadGroup, owedReadGroup, owedReadGroup}) {
		t.Errorf("read limits = %v, want four reads of %d", q.limits, owedReadGroup)
	}
	for _, size := range q.batches {
		if size > owedBatchSize {
			t.Errorf("a batch of %d exceeds the %d a model call judges", size, owedBatchSize)
		}
	}
	for i, m := range want {
		if q.judged[i] != m.ID {
			t.Fatalf("message %d was judged out of order", i)
		}
	}
	if len(q.judged) != len(want) {
		t.Errorf("judged %d messages, want %d", len(q.judged), len(want))
	}
}

func TestTheOwedBacklogReadNeverAsksForMoreThanTheBudgetLeft(t *testing.T) {
	q := newQueue(500)

	if err := quietClassifier().drain(t.Context(), 60, owedReadGroup, "backlog", q.next, q.judge); err != nil {
		t.Fatalf("drain: %v", err)
	}

	if !slices.Equal(q.limits, []int{owedReadGroup, 60 - owedReadGroup}) {
		t.Errorf("read limits = %v, want [%d %d]", q.limits, owedReadGroup, 60-owedReadGroup)
	}
	if len(q.judged) != 60 {
		t.Errorf("judged %d messages, want the budget of 60", len(q.judged))
	}
}

func TestAReadOfOneBatchStillJudgesEveryBatchOnce(t *testing.T) {
	q := newQueue(25)

	if err := quietClassifier().drain(t.Context(), 100, owedBatchSize, "re-judge", q.next, q.judge); err != nil {
		t.Fatalf("drain: %v", err)
	}

	if !slices.Equal(q.batches, []int{10, 10, 5}) {
		t.Errorf("batches = %v, want [10 10 5]", q.batches)
	}
}

func TestAGroupStopsWhenABatchMakesNoProgress(t *testing.T) {
	q := newQueue(30)
	stuck := func(context.Context, []owedCandidate, time.Time, *sweepCalls) (int, error) { return 0, nil }

	if err := quietClassifier().drain(t.Context(), 100, owedReadGroup, "backlog", q.next, stuck); err != nil {
		t.Fatalf("drain: %v", err)
	}

	if len(q.limits) != 1 {
		t.Errorf("read the backlog %d times after a batch that judged nothing, want 1", len(q.limits))
	}
}
