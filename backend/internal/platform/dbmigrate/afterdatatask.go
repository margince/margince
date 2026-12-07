// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dbmigrate

// The gated mode: a migration that waits for a data task to finish on this
// installation. Up skips it while the task is unfinished and applies it on a
// later run, so it lands out of version order. A gate in backend/migrations
// keeps such a file to statements nothing later can depend on, which is what
// makes that order harmless.

import (
	"context"
	"fmt"
	"strings"
)

// AfterDataTaskMarker names the data task a migration waits for, on a line of
// its own: `-- pgmigrate:after-data-task core/<second>_<name>`.
const AfterDataTaskMarker = "-- pgmigrate:after-data-task"

// afterDataTaskWord is the marker word with case, dashes, underscores and
// spaces folded away, so a near spelling is refused rather than ignored.
const afterDataTaskWord = "pgmigrate:afterdatatask"

var markerFold = strings.NewReplacer("-", "", "_", "", " ", "", "\t", "")

// DataTaskDone reports whether the data task with this ID finished at the
// version this binary runs. cmd/migrate wires the worker's catalog; a nil one
// counts every task as unfinished.
type DataTaskDone func(ctx context.Context, q Querier, taskID string) (bool, error)

// Deferral is a gated migration that Up left pending because its task has not
// finished here.
type Deferral struct {
	Namespace string
	Version   string
	Name      string
	Task      string
}

// AfterDataTask returns the task this migration waits for, or "" for none. A
// line that names the marker word must be the whole marker with one task ID.
// So a misspelt marker fails Load instead of applying the file ungated.
func (m Migration) AfterDataTask() (string, error) {
	task := ""
	for line := range strings.SplitSeq(m.UpSQL, "\n") {
		if !strings.Contains(markerFold.Replace(strings.ToLower(line)), afterDataTaskWord) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0]+" "+fields[1] != AfterDataTaskMarker || task != "" {
			return "", fmt.Errorf("pgmigrate: %s_%s: want one line %q naming one data task", m.Version, m.Name,
				AfterDataTaskMarker+" <task id>")
		}
		task = fields[2]
	}
	return task, nil
}

// waitsForDataTask reports the task that holds m back on this run, or "".
//
// A namespace whose ledger was empty when the run began is built from nothing.
// Its migrations wrote every row it holds, under the rules they add, so no task
// has anything to correct. Such a run applies the gated file at once, or a new
// installation would keep the unvalidated schema until its next upgrade.
func (ns Namespace) waitsForDataTask(ctx context.Context, q Querier, m Migration, fresh bool) (string, error) {
	task, err := m.AfterDataTask()
	if err != nil || task == "" || fresh {
		return "", err
	}
	if ns.DataTaskDone == nil {
		return task, nil
	}
	finished, err := ns.DataTaskDone(ctx, q, task)
	if err != nil {
		return "", fmt.Errorf("pgmigrate: %s %s_%s: reading data task %s: %w", ns.Name, m.Version, m.Name, task, err)
	}
	if finished {
		return "", nil
	}
	return task, nil
}
