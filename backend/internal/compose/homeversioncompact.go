// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/platform/jobs"
)

// HomeDayVersionCompactArgs carries nothing: the pass folds what no live
// backend can change any more.
type HomeDayVersionCompactArgs struct{}

// Kind is the string River persists for this job.
func (HomeDayVersionCompactArgs) Kind() string { return "home_day_version_compact" }

// Each table is folded in one statement. The DELETE locks the rows it takes.
// A backend that raises such a row meanwhile makes the DELETE read the new
// value, so the folded sum holds every raise. A backend that reuses a folded
// process id after the statement starts a fresh row. The base row has backend
// 0, which no process has.
const (
	foldHomeDayVersionSQL = `
WITH gone AS (
    DELETE FROM home_day_version v
     WHERE v.backend <> 0
       AND NOT EXISTS (SELECT 1 FROM pg_stat_activity a WHERE a.pid = v.backend)
 RETURNING v.seller_id, v.version
), folded AS (
    SELECT seller_id, sum(version) AS version FROM gone GROUP BY seller_id
)
INSERT INTO home_day_version (seller_id, backend, version)
SELECT seller_id, 0, version FROM folded
ON CONFLICT (seller_id, backend)
DO UPDATE SET version = home_day_version.version + EXCLUDED.version, bumped_at = now()`

	foldHomeDayVersionEveryoneSQL = `
WITH gone AS (
    DELETE FROM home_day_version_everyone e
     WHERE e.backend <> 0
       AND NOT EXISTS (SELECT 1 FROM pg_stat_activity a WHERE a.pid = e.backend)
 RETURNING e.version, e.access_version, e.scrub_version
), folded AS (
    SELECT sum(version) AS version, sum(access_version) AS access_version,
        sum(scrub_version) AS scrub_version FROM gone HAVING count(*) > 0
)
INSERT INTO home_day_version_everyone (backend, version, access_version, scrub_version)
SELECT 0, version, access_version, scrub_version FROM folded
ON CONFLICT (backend)
DO UPDATE SET version = home_day_version_everyone.version + EXCLUDED.version,
    access_version = home_day_version_everyone.access_version + EXCLUDED.access_version,
    scrub_version = home_day_version_everyone.scrub_version + EXCLUDED.scrub_version, bumped_at = now()`
)

// CompactHomeDayVersion folds the counter rows of backends that no longer run
// into the base row of their seller, and of everyone. The sum of every counter
// column stays the same, so no held Home tag or review access stamp changes.
func CompactHomeDayVersion(ctx context.Context, pool *pgxpool.Pool) error {
	for _, statement := range []string{foldHomeDayVersionSQL, foldHomeDayVersionEveryoneSQL} {
		// pool-exempt: folds the Home day-version counters, bookkeeping no audit row describes; each statement is atomic on its own.
		if _, err := pool.Exec(ctx, statement); err != nil {
			return fmt.Errorf("fold the Home day version counters: %w", err)
		}
	}
	return nil
}

type homeDayVersionCompactWorker struct {
	river.WorkerDefaults[HomeDayVersionCompactArgs]
	pool *pgxpool.Pool
	log  *slog.Logger
}

func (w homeDayVersionCompactWorker) Work(ctx context.Context, _ *river.Job[HomeDayVersionCompactArgs]) error {
	return jobs.FaultContext(ctx, CompactHomeDayVersion(ctx, w.pool))
}

// addHomeDayVersionCompactJob registers the hourly fold and its cadence.
func addHomeDayVersionCompactJob(reg *jobRegistry, pool *pgxpool.Pool, cfg JobRunnerConfig, log *slog.Logger) []*river.PeriodicJob {
	addDeclaredWorker[HomeDayVersionCompactArgs](reg, homeDayVersionCompactWorker{pool: pool, log: log})
	return periodicFor(cfg, HomeDayVersionCompactArgs{})
}
