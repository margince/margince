// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/platform/jobs"
)

// kindAdmissionSnooze is how long a job that found its kind full waits before
// River offers it again. A snooze is no failed attempt, so a kind at its cap
// never counts toward a failing-jobs alert.
const kindAdmissionSnooze = 5 * time.Second

// bulkQueues hold the work that can run for an hour at full speed: mailbox
// history and CSV imports. Their kinds share one allowance, so a periodic job
// on another queue always finds a free connection.
var bulkQueues = []string{mailHistoryQueue, importWriteQueue, importCheckQueue}

// KindAdmissionLimits is how many jobs of one kind may run at once. A running
// job holds one pooled connection at a time, so the count is the kind's share
// of the pool.
type KindAdmissionLimits struct {
	// PerKind is the cap for every kind Caps does not name.
	PerKind int
	// Caps names a cap for one kind; ParseKindCaps builds it.
	Caps map[string]int
	// Reserved is the number of pooled connections the bulk queues never use.
	Reserved int
}

// ParseKindCaps reads "kind=n" entries, each with a positive n. It does not
// look kinds up, because an extension's kinds are declared after settings load.
func ParseKindCaps(entries []string) (map[string]int, error) {
	caps := make(map[string]int, len(entries))
	for _, entry := range entries {
		kind, count, found := strings.Cut(entry, "=")
		kind = strings.TrimSpace(kind)
		n, err := strconv.Atoi(strings.TrimSpace(count))
		if !found || kind == "" || err != nil || n < 1 {
			return nil, fmt.Errorf("%q is not kind=count with a positive count", entry)
		}
		caps[kind] = n
	}
	return caps, nil
}

// ParseDeclaredKindCaps is ParseKindCaps for a process whose job kinds, the
// extensions' among them, are all declared: each named kind must be one.
func ParseDeclaredKindCaps(entries []string) (map[string]int, error) {
	caps, err := ParseKindCaps(entries)
	if err != nil {
		return nil, err
	}
	for kind := range caps {
		if _, declared := jobs.SpecFor(kind); !declared {
			return nil, fmt.Errorf("%q names no declared job kind", kind)
		}
	}
	return caps, nil
}

// kindAdmission counts running jobs per kind. A nil *kindAdmission admits
// everything; the zero value panics, so build one with newKindAdmission.
type kindAdmission struct {
	perKind, bulkCap int
	caps             map[string]int
	mu               sync.Mutex
	running          map[string]int
	bulkRunning      int
}

var kindWaits = struct {
	sync.Mutex
	snoozes map[string]uint64
}{snoozes: map[string]uint64{}}

// newKindAdmission takes the reserve out of pool, the worker pool's connection
// limit. A bulk job can hold a lock connection and a row transaction at once, so
// each counts as two against what is left.
func newKindAdmission(l KindAdmissionLimits, pool int) *kindAdmission {
	a := &kindAdmission{perKind: l.PerKind, caps: l.Caps, running: map[string]int{}}
	if pool > 0 && l.Reserved > 0 {
		a.bulkCap = max(1, (pool-l.Reserved)/2)
	}
	return a
}

// enter admits one job of kind, or reports that its kind or the bulk
// allowance is full. A bulk kind is bound by both its own cap and the allowance.
func (a *kindAdmission) enter(kind string, bulk bool) (release func(), ok bool) {
	if a == nil {
		return func() {}, true
	}
	limit := a.perKind
	if capped, named := a.caps[kind]; named {
		limit = capped
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if limit > 0 && a.running[kind] >= limit || bulk && a.bulkCap > 0 && a.bulkRunning >= a.bulkCap {
		return nil, false
	}
	a.running[kind]++
	if bulk {
		a.bulkRunning++
	}
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.running[kind]--
		if bulk {
			a.bulkRunning--
		}
	}, true
}

// kindAdmissionWorker holds a job back, without failing it, while its kind has
// every connection share it may use.
type kindAdmissionWorker[T river.JobArgs] struct {
	work      jobs.WorkOnly[T]
	jobTable  jobs.Composed
	admission *kindAdmission
	bulk      bool
}

func (w kindAdmissionWorker[T]) Work(ctx context.Context, job *river.Job[T]) error {
	kind := job.Args.Kind()
	release, ok := w.admission.enter(kind, w.bulk)
	if !ok {
		recordKindWait(kind)
		slog.InfoContext(ctx, "job waits for its kind's connection share", "kind", kind, "wait_seconds", kindAdmissionSnooze.Seconds())
		return river.JobSnooze(kindAdmissionSnooze)
	}
	defer release()
	return jobs.FaultForKind(ctx, w.jobTable, kind, w.work.Work(ctx, job))
}

func isBulkQueue(queue string) bool { return slices.Contains(bulkQueues, queue) }

func recordKindWait(kind string) {
	kindWaits.Lock()
	defer kindWaits.Unlock()
	kindWaits.snoozes[kind]++
}

// writeKindAdmissionMetrics reports the time jobs spent waiting for their
// kind's share, apart from jobs that failed, so an alert can tell them apart.
func writeKindAdmissionMetrics(w io.Writer) {
	httpserver.WriteLine(w, "# HELP margince_worker_kind_admission_wait_seconds_total Seconds of snooze scheduled for jobs held back because their kind had no free connection share.\n# TYPE margince_worker_kind_admission_wait_seconds_total counter\n")
	kindWaits.Lock()
	defer kindWaits.Unlock()
	for _, kind := range slices.Sorted(maps.Keys(kindWaits.snoozes)) {
		httpserver.WriteLine(w, "margince_worker_kind_admission_wait_seconds_total{kind=%s} %g\n", httpserver.Label(kind), float64(kindWaits.snoozes[kind])*kindAdmissionSnooze.Seconds())
	}
}
