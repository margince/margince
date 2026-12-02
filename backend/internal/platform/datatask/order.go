// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package datatask

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/dbmigrate"
)

type selection struct {
	task     Task
	step     Step
	progress Progress
}

// An earlier paused or failed correction blocks later automatic release work.
func nextStep(tasks []Task, progress map[string]Progress, now time.Time) (*selection, string) {
	for _, task := range tasks {
		for _, step := range task.Steps {
			p, exists := progress[progressKey(task.ID, step.Name)]
			if task.Manual && !task.hasCurrentReview(p) {
				continue
			}
			if complete(task, p) {
				continue
			}
			candidate := &selection{task: task, step: step, progress: p}
			if !exists {
				return candidate, "waiting_for_worker"
			}
			if p.TaskVersion > task.Version {
				return candidate, "newer_release_required"
			}
			if p.Status == Paused || p.Status == Failed {
				return candidate, p.Status
			}
			if p.NextAttemptAt != nil && now.Before(*p.NextAttemptAt) {
				return candidate, "retry_wait"
			}

			return &selection{task: task, step: step, progress: p}, ""
		}
	}
	return nil, ""
}

func missingRequirements(ctx context.Context, tx pgx.Tx, task Task) ([]string, error) {
	if len(task.Requires) == 0 {
		return nil, nil
	}
	versions := make([]string, len(task.Requires))
	for i, requirement := range task.Requires {
		versions[i] = strings.TrimPrefix(requirement, "core/")
	}
	rows, err := tx.Query(ctx, `SELECT version FROM schema_migrations_core WHERE version = ANY(@versions)`, pgx.NamedArgs{"versions": versions})
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := make(map[string]bool, len(versions))
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		found[version] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var missing []string
	for _, version := range versions {
		if !found[version] {
			missing = append(missing, "core/"+version)
		}
	}
	return missing, nil
}

func complete(task Task, p Progress) bool { return p.TaskVersion == task.Version && p.Status == Done }

// Finished reports whether every step of task is done at the task's current
// version. It asks complete, the rule the worker picks its next step by.
func Finished(ctx context.Context, q Querier, task Task) (bool, error) {
	rows, err := q.Query(ctx, `SELECT step, task_version, status FROM data_task_run WHERE task_id = $1`, task.ID)
	if err != nil {
		return false, err
	}
	stored, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Progress, error) {
		var p Progress
		err := row.Scan(&p.Step, &p.TaskVersion, &p.Status)
		return p, err
	})
	if err != nil {
		return false, err
	}
	for _, step := range task.Steps {
		at := slices.IndexFunc(stored, func(p Progress) bool { return p.Step == step.Name })
		if at < 0 || !complete(task, stored[at]) {
			return false, nil
		}
	}
	return true, nil
}

// Ledger answers a migration that waits for one of catalog's tasks, so the
// migrator judges the step list and version the worker runs.
func Ledger(catalog []Task) dbmigrate.DataTaskDone {
	return func(ctx context.Context, q dbmigrate.Querier, taskID string) (bool, error) {
		at := slices.IndexFunc(catalog, func(task Task) bool { return task.ID == taskID })
		if at < 0 {
			return false, fmt.Errorf("data task %s is not in this binary's catalog", taskID)
		}
		return Finished(ctx, q, catalog[at])
	}
}
