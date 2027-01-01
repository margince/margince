// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

const (
	processorCompleted  = "completed"
	processorFailed     = "failed"
	processorVersionKey = "version"
	processorStatus     = "status"
)

type homeAttempt struct {
	trace    ids.UUID
	id       string
	entry    homeEntry
	counts   map[extension.Name]int64
	finished bool
}

func (r *callRuntime) ReportHome(outcome extension.HomeOutcome, count int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.home
	if !r.live {
		return extension.ErrRuntimeExpired
	}
	if a == nil || a.finished {
		return extension.ErrNotDeclared
	}
	if count < 0 || !slices.Contains(a.entry.outcomes, outcome) || a.counts[outcome.Code] > math.MaxInt64-count {
		return fmt.Errorf("compose: invalid Home count or outcome for %s", a.id)
	}
	a.counts[outcome.Code] += count
	return nil
}

func (x *Extensions) runHomeHandler(ctx context.Context, rt *callRuntime, binding extension.HomeBinding, attempt int, log *slog.Logger, run func() error) error {
	if x != nil {
		for id, entry := range x.home {
			if entry.spec.Binding == binding && id == rt.unit+"."+string(entry.spec.Name) {
				rt.home = &homeAttempt{trace: ids.NewV7(), id: id, entry: entry, counts: map[extension.Name]int64{}}
				break
			}
		}
	}
	if rt.home == nil {
		return run()
	}
	started := time.Now()
	status := processorFailed
	defer func() {
		rt.mu.Lock()
		rt.home.finished = true
		rt.mu.Unlock()
		rt.recordHomeAttempt(ctx, log, status, attempt, time.Since(started))
	}()
	err := run()
	if err == nil {
		status = processorCompleted
	}
	return err
}

// A diagnostics failure cannot make a handler repeat its completed effects.
func (r *callRuntime) recordHomeAttempt(ctx context.Context, log *slog.Logger, status string, attempt int, elapsed time.Duration) {
	a := r.home
	detail := map[string]any{"component": a.id, processorVersionKey: a.entry.spec.Version, "elapsed_us": elapsed.Microseconds(), processorStatus: status, "attempt_id": a.trace.String()}
	detail["counts"] = a.counts
	if attempt > 0 {
		detail["retries"] = attempt - 1
	}
	if event, ok := principal.CausationEvent(ctx); ok {
		detail["event_id"] = event.String()
	}
	if parent, ok := principal.CorrelationID(ctx); ok {
		detail["correlation_id"] = parent.String()
	}
	log.InfoContext(ctx, "Home processor finished", "attempt", detail)
	if r.deps.pool == nil {
		return
	}
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditFlushBudget)
	defer cancel()
	err := database.WithTx(flush, r.deps.pool, func(tx pgx.Tx) error {
		_, err := storekit.LogSystem(flush, tx, "home_processor_attempt", detail)
		return err
	})
	if err != nil {
		log.ErrorContext(ctx, "Home processor recording failed", "attempt_id", a.trace.String(), "error", err)
	}
}
