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
	"regexp"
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

// AfterNoRowMarker names rows a gated migration also waits out, on a line of
// its own: `-- pgmigrate:after-no-row SELECT 1 FROM <table> WHERE <predicate>`.
// It is for rows the task may not write, so its finish proves nothing about them.
const AfterNoRowMarker = "-- pgmigrate:after-no-row"

// afterNoRowWord is AfterNoRowMarker folded as afterDataTaskWord is.
const afterNoRowWord = "pgmigrate:afternorow"

// rowQuery is the one statement an after-no-row line may name.
var rowQuery = regexp.MustCompile(`(?i)^select\s[^;]+$`)

// Deferral is a gated migration that Up left pending. Its task has not finished
// here, or rows its after-no-row query names are still there.
type Deferral struct {
	Namespace string
	Version   string
	Name      string
	Task      string
	// Rows is the after-no-row query that still found a row, or "" while the
	// task itself has not finished.
	Rows string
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

// AfterNoRow returns the query whose rows this migration waits out, or "" for
// none. A line that names the marker word must be the whole marker, as with the
// task marker. The file must also wait for a data task.
func (m Migration) AfterNoRow() (string, error) {
	query := ""
	for line := range strings.SplitSeq(m.UpSQL, "\n") {
		if !strings.Contains(markerFold.Replace(strings.ToLower(line)), afterNoRowWord) {
			continue
		}
		rest, marked := strings.CutPrefix(strings.TrimSpace(line), AfterNoRowMarker+" ")
		rest = strings.TrimSpace(rest)
		if !marked || query != "" || !rowQuery.MatchString(rest) {
			return "", fmt.Errorf("pgmigrate: %s_%s: want one line %q naming one query", m.Version, m.Name,
				AfterNoRowMarker+" SELECT …")
		}
		query = rest
	}
	if query == "" {
		return "", nil
	}
	task, err := m.AfterDataTask()
	if err != nil || task == "" {
		return "", fmt.Errorf("pgmigrate: %s_%s: %s needs a %s line too, so the migration stays out of the readiness probe",
			m.Version, m.Name, AfterNoRowMarker, AfterDataTaskMarker)
	}
	return query, nil
}

// waitsForDataTask reports the task that holds m back on this run, and the
// after-no-row query once that task finished. Both are "" when nothing does.
//
// A namespace whose ledger was empty when the run began is built from nothing.
// Its migrations wrote every row it holds, under the rules they add, so no task
// has anything to correct. Such a run applies the gated file at once, or a new
// installation would keep the unvalidated schema until its next upgrade.
func (ns Namespace) waitsForDataTask(ctx context.Context, q Querier, m Migration, fresh bool) (task, rows string, err error) {
	task, err = m.AfterDataTask()
	if err != nil || task == "" || fresh {
		return "", "", err
	}
	if ns.DataTaskDone == nil {
		return task, "", nil
	}
	finished, err := ns.DataTaskDone(ctx, q, task)
	if err != nil {
		return "", "", fmt.Errorf("pgmigrate: %s %s_%s: reading data task %s: %w", ns.Name, m.Version, m.Name, task, err)
	}
	if !finished {
		return task, "", nil
	}
	rows, err = ns.rowsLeft(ctx, q, m)
	if err != nil || rows == "" {
		return "", "", err
	}
	return task, rows, nil
}

// rowsLeft returns m's after-no-row query when it still finds a row, or "".
func (ns Namespace) rowsLeft(ctx context.Context, q Querier, m Migration) (string, error) {
	query, err := m.AfterNoRow()
	if err != nil || query == "" {
		return "", err
	}
	var found bool
	// The query is the migration file's own SQL, embedded at build time.
	if err := q.QueryRow(ctx, `SELECT EXISTS (`+query+`)`).Scan(&found); err != nil {
		return "", fmt.Errorf("pgmigrate: %s %s_%s: asking for the rows it waits out: %w", ns.Name, m.Version, m.Name, err)
	}
	if found {
		return query, nil
	}
	return "", nil
}
