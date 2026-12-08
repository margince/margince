// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// windowOnly reads a window and cannot keep to a span.
type windowOnly struct {
	connector.Connector
	after time.Time
}

func (w *windowOnly) EstimateBackfill(context.Context, connector.Auth, time.Time) (connector.BackfillEstimate, error) {
	return connector.BackfillEstimate{}, nil
}

func (w *windowOnly) BackfillPage(_ context.Context, _ connector.Auth, after time.Time, _ string, _ connector.Sink) (connector.BackfillPageResult, error) {
	w.after = after
	return connector.BackfillPageResult{Scanned: 1}, nil
}

// spanReader also reads a closed span, and records the span it was asked for.
type spanReader struct {
	windowOnly
	before time.Time
}

func (s *spanReader) BackfillGapPage(_ context.Context, _ connector.Auth, after, before time.Time, _ string, _ connector.Sink) (connector.BackfillPageResult, error) {
	s.after, s.before = after, before
	return connector.BackfillPageResult{Scanned: 2}, nil
}

func TestARecoveryReadsItsSpanAndAWindowReadsFromItsStart(t *testing.T) {
	from := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	to := from.Add(13 * 24 * time.Hour)

	span := &spanReader{}
	read, ok := readerFor(span, &to)
	if !ok {
		t.Fatal("a connector that reads a span was refused a recovery")
	}
	if res, err := read(context.Background(), nil, from, "", nil); err != nil || res.Scanned != 2 {
		t.Fatalf("the recovery read %+v, %v; want the span page", res, err)
	}
	if !span.after.Equal(from) || !span.before.Equal(to) {
		t.Errorf("the recovery read %s..%s, want the span %s..%s", span.after, span.before, from, to)
	}

	window := &windowOnly{}
	read, ok = readerFor(window, nil)
	if !ok {
		t.Fatal("a backfilling connector was refused its window")
	}
	if res, err := read(context.Background(), nil, from, "", nil); err != nil || res.Scanned != 1 || !window.after.Equal(from) {
		t.Errorf("the window read %+v from %s, %v; want one page from %s", res, window.after, err, from)
	}
}

func TestARecoveryIsNeverQueuedOrReadWhereTheSpanCannotBeKept(t *testing.T) {
	until := time.Date(2026, 6, 14, 9, 0, 0, 0, time.UTC)
	if _, ok := readerFor(&windowOnly{}, &until); ok {
		t.Error("a connector that cannot keep to a span was handed a recovery, which would read past the gap")
	}
	registry := (&Registry{}).SetClock(func() time.Time { return until })
	if registry.gapRecoveryStep(context.Background(), &windowOnly{}) != nil {
		t.Error("a sync on a connector that cannot keep to a span would queue a recovery it cannot read")
	}
	if registry.gapRecoveryStep(context.Background(), &spanReader{}) == nil {
		t.Error("a sync on a connector that reads a span queues no recovery")
	}
	if registry.WithMaxBackfillMonths(2).gapRecoveryStep(context.Background(), &spanReader{}) != nil {
		t.Error("an installation that offers no import window queued a recovery no import could match")
	}
}
