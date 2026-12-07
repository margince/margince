// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/forecasting"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/jobs"
)

// ImportJobWorkers are the import kinds' workers as River runs them, each
// under the timeout its declaration gives.
type ImportJobWorkers struct {
	Validate river.Worker[ImportValidateArgs]
	Commit   river.Worker[ImportCommitArgs]
	Undo     river.Worker[ImportUndoArgs]
}

// ImportJobWorkersForTest builds the import workers through addImportJobs, the
// registration the worker role makes. It lives behind the integration tag, so
// no shipped binary links it.
func ImportJobWorkersForTest(pool *pgxpool.Pool, cfg JobRunnerConfig) (ImportJobWorkers, error) {
	reg := newJobRegistry()
	addImportJobs(reg, pool, cfg, slog.New(slog.DiscardHandler))
	var workers ImportJobWorkers
	if err := governedInto(reg, &workers.Validate); err != nil {
		return ImportJobWorkers{}, err
	}
	if err := governedInto(reg, &workers.Commit); err != nil {
		return ImportJobWorkers{}, err
	}
	if err := governedInto(reg, &workers.Undo); err != nil {
		return ImportJobWorkers{}, err
	}
	return workers, nil
}

// EmbedReindexWorkerForTest builds the reindex worker through
// addEmbedReindexJobs, the registration the worker role makes.
func EmbedReindexWorkerForTest(pool *pgxpool.Pool, embedder search.Embedder) (river.Worker[EmbedReindexArgs], error) {
	reg := newJobRegistry()
	addEmbedReindexJobs(reg, pool, embedder)
	var worker river.Worker[EmbedReindexArgs]
	return worker, governedInto(reg, &worker)
}

// FinanceSyncWorkerForTest builds the per-workspace finance sync worker
// through addFinanceJobs, the registration the worker role makes, over the
// composition whose units supply the sources.
func FinanceSyncWorkerForTest(pool *pgxpool.Pool, composed *Extensions) (river.Worker[FinanceSyncArgs], error) {
	reg := newJobRegistry()
	addFinanceJobs(reg, pool, JobRunnerConfig{Extensions: composed}, slog.New(slog.DiscardHandler))
	var worker river.Worker[FinanceSyncArgs]
	return worker, governedInto(reg, &worker)
}

// VoiceBuildWorkerForTest builds the voice build worker through
// addModelLaneJobs, the registration the worker role makes, over path's lane.
func VoiceBuildWorkerForTest(pool *pgxpool.Pool, path ModelPath) (river.Worker[VoiceBuildArgs], error) {
	reg := newJobRegistry()
	addModelLaneJobs(reg, pool, JobRunnerConfig{VoiceBrain: path.VoiceBuild}, slog.New(slog.DiscardHandler))
	var worker river.Worker[VoiceBuildArgs]
	return worker, governedInto(reg, &worker)
}

// FreezeForecastsForTest runs the daily forecast freeze once, at now, over
// every live workspace.
func FreezeForecastsForTest(ctx context.Context, pool *pgxpool.Pool, now func() time.Time) error {
	return (&forecastSnapshotSweepWorker{pool: pool, now: now, log: slog.New(slog.DiscardHandler)}).Work(ctx, nil)
}

// WithImportJobWorkersForTest fills into with the import workers over the
// object store and upload cap of the server it composes. Passed last, it reads
// what every earlier option set.
func WithImportJobWorkersForTest(into *ImportJobWorkers, failed *error) Option {
	return func(s *Server, pool *pgxpool.Pool) {
		*into, *failed = ImportJobWorkersForTest(pool, JobRunnerConfig{
			Blobstore: s.blobs, ImportUploadCap: s.uploadLimit, ImportSliceRows: s.importSliceRowsForTest,
		})
	}
}

// WithImportSliceRowsForTest sizes the slices of the import workers
// WithImportJobWorkersForTest builds, as JobRunnerConfig.ImportSliceRows.
func WithImportSliceRowsForTest(rows int) Option {
	return func(s *Server, _ *pgxpool.Pool) { s.importSliceRowsForTest = rows }
}

// WithHomeRefreshSettlerForTest lets the harness drain reads before resetting their database.
func WithHomeRefreshSettlerForTest(into *func()) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		*into = s.homeCache.Settle
	}
}

// WithImportPreviewWaitForTest sets how long, and on what clock, preview_import
// waits for its test's report. The harness works jobs by hand, so a real wait
// would only spend the bound.
func WithImportPreviewWaitForTest(clock agents.WaitClock, within time.Duration) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.registryForTest = append(s.registryForTest, agents.WithImportWait(clock, within))
	}
}

// WithToolChecksRecordedForTest hands sink, after each tool call, the verb that
// ran and what the gates asked of the caller on its way.
func WithToolChecksRecordedForTest(sink func(verb string, call auth.RecordedCall)) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.registryForTest = append(s.registryForTest, agents.WithChecksRecordedForTest(sink))
	}
}

// WithRouteChecksRecordedForTest hands sink, after each /v1 request, signed in
// or anonymous, its method and path and what the gates noted of its caller.
func WithRouteChecksRecordedForTest(sink func(method, path string, call auth.RecordedCall)) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.routesForTest = func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ctx, checks := auth.RecordChecksForTest(r.Context())
				next.ServeHTTP(w, r.WithContext(ctx))
				sink(r.Method, r.URL.Path, checks())
			})
		}
	}
}

// governedInto wraps the worker reg holds for T as addGovernedWorker does.
func governedInto[T river.JobArgs](reg *jobRegistry, into *river.Worker[T]) error {
	var zero T
	work, ok := reg.wired[zero.Kind()].worker.(jobs.WorkOnly[T])
	if !ok {
		return fmt.Errorf("compose: no %s worker is registered", zero.Kind())
	}
	spec, declared := jobs.SpecFor(zero.Kind())
	if !declared {
		return fmt.Errorf("compose: api/jobs.yaml declares no %s", zero.Kind())
	}
	*into = jobs.Govern[T](work, spec)
	return nil
}

// ForecastStoreForTest is the forecasting store as the server builds it, lens included.
func ForecastStoreForTest(pool *pgxpool.Pool) *forecasting.Store { return newForecastStoreFor(pool) }
