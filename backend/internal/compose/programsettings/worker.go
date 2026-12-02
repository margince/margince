// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package programsettings

import (
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/platform/config"
)

// DefaultJobDrainWindow is how long a job caught by shutdown gets to finish.
// An operator sizes the pod's termination grace period against the drain, the
// cancel wait and the teardown; twenty seconds keeps them inside thirty.
const DefaultJobDrainWindow = 20 * time.Second

// DefaultAITaskDir is gitignored, because a fetched page or a real fixture
// carries whatever its source carried. Relative to the repo root; the make
// target passes an absolute path.
const DefaultAITaskDir = ".tmp/aitask"

// The settings only the worker reads.
var (
	WorkerDatabaseConnections = config.Define(config.Spec[int]{
		Key: "database.worker_max_connections", Env: "MARGINCE_WORKER_MAX_CONNECTIONS", Flag: "worker-max-connections", Type: config.Int,
		Default: config.Some(12), Roles: workerOnly,
		Validate: func(value int) error {
			if value < 5 || value > 1024 {
				return errors.New("must be between 5 and 1024")
			}
			return nil
		},
		Doc: "Worker connection limit, with the River listener counted. Also bounded by the DSN and queue worker count. Count every process when sizing the installation.",
	})
	WorkerDatabaseCache = config.Define(config.Spec[int]{
		Key: "database.worker_statement_cache_capacity", Env: "MARGINCE_WORKER_STATEMENT_CACHE_CAPACITY", Flag: "worker-statement-cache-capacity", Type: config.Int,
		Default: config.Some(256), Roles: workerOnly,
		Validate: func(value int) error {
			if value < 0 || value > 4096 {
				return errors.New("must be between 0 and 4096")
			}
			return nil
		},
		Doc: "Limit on cached statements and result types per worker connection. The DSN may lower it. Zero needs a compatible DSN default_query_exec_mode.",
	})
	JobKindMaxRunning = config.Define(config.Spec[int]{
		Key: "jobs.kind_max_running", Env: "MARGINCE_JOB_KIND_MAX_RUNNING", Flag: "job-kind-max-running", Type: config.Int,
		Default: config.Some(0), Roles: workerOnly,
		Validate: func(value int) error {
			if value < 0 || value > 1024 {
				return errors.New("must be between 0 and 1024")
			}
			return nil
		},
		Doc: "Jobs of one kind that run at once in a worker, for kinds jobs.kind_caps does not name. Each holds a pooled connection. Zero sets no limit.",
	})
	JobKindCaps = config.Define(config.Spec[[]string]{
		Key: "jobs.kind_caps", Env: "MARGINCE_JOB_KIND_CAPS", Flag: "job-kind-caps", Type: config.List(config.String), Roles: workerOnly,
		Doc: "Cap for single job kinds as kind=count, comma separated. A job at its cap waits in the queue and does not fail.",
	})
	JobBulkReservedConnections = config.Define(config.Spec[int]{
		Key: "jobs.bulk_reserved_connections", Env: "MARGINCE_JOB_BULK_RESERVED_CONNECTIONS", Flag: "job-bulk-reserved-connections", Type: config.Int,
		Default: config.Some(0), Roles: workerOnly,
		Validate: func(value int) error {
			if value < 0 || value > 1024 {
				return errors.New("must be between 0 and 1024")
			}
			return nil
		},
		Doc: "Pooled connections that mailbox history and CSV import jobs never use, so other kinds always find one. Zero keeps none back.",
	})
	DataTasksPace = config.Define(config.Spec[time.Duration]{
		Key: "data_tasks.pace", Env: "MARGINCE_DATA_TASKS_PACE", Flag: "data-tasks-pace", Type: config.Duration, Default: config.Some(time.Second), Validate: positiveWindow, Roles: workerOnly,
		Doc: "Delay between saved batches of data tasks.",
	})
	GmailPubsubTopic = config.Define(config.Spec[string]{
		Key: "gmail_pubsub_topic", Env: "MARGINCE_GMAIL_PUBSUB_TOPIC", Flag: "gmail-pubsub-topic", Type: config.String, Roles: workerOnly,
		Doc: "Gmail Pub/Sub topic (projects/<p>/topics/<t>) that enables the push-watch job; unset leaves capture on the poll.",
	})
	GraphNotificationURL = config.Define(config.Spec[string]{
		Key: "graph_notification_url", Env: "MARGINCE_GRAPH_NOTIFICATION_URL", Flag: "graph-notification-url", Type: config.String, Secret: true, Roles: workerOnly,
		Doc: "Public URL, token included, that Microsoft posts Graph change notices to; unset leaves Outlook capture on the poll.",
	})
	JobDrainWindow = config.Define(config.Spec[time.Duration]{
		Key: "job_drain_window", Env: "MARGINCE_JOB_DRAIN_WINDOW", Flag: "job-drain-window", Type: config.Duration,
		Default: config.Some(DefaultJobDrainWindow), Validate: positiveWindow, Roles: workerOnly,
		Doc: "How long a running job gets to finish at shutdown; the grace period must cover it, five more seconds and the shutdown steps.",
	})
	CertLogBaseURL = config.Define(config.Spec[string]{
		Key: "certlog_base_url", Env: "MARGINCE_CERTLOG_BASE_URL", Flag: "certlog-base-url", Type: config.String, Roles: workerOnly,
		Doc: "Base URL of a certificate log, or public for a free public one; unset makes no outbound lookups of what a company runs.",
	})
	ObserveAddr = config.Define(config.Spec[string]{
		Key: "observe_addr", Env: "MARGINCE_OBSERVE_ADDR", Flag: "observe-addr", Type: config.String, Roles: workerOnly,
		Doc: "Address the worker serves its /healthz, /readyz and /metrics on, such as 127.0.0.1:9101; unset serves nothing.",
	})
	ObservePprof = config.Define(config.Spec[bool]{
		Key: "observe_pprof", Env: "MARGINCE_OBSERVE_PPROF", Flag: "observe-pprof", Type: config.Bool, Default: config.Some(false), Roles: workerOnly,
		Doc: "Serve the Go profiles under /debug/pprof/ on the --observe-addr listener with no sign-in; turn it on only to find a fault.",
	})
	AITaskDir = config.Define(config.Spec[string]{
		Key: "work_dir", Env: "MARGINCE_AITASK_DIR", Flag: "work-dir", Type: config.NonEmpty, Default: config.Some(DefaultAITaskDir), Roles: workerOnly,
		Doc: "Directory where the AI task probes of the worker write their files.",
	})
)

// Zero would make River's stop hard: every running job cancelled the moment
// the shutdown signal arrives, which is what the window prevents.
func positiveWindow(d time.Duration) error {
	if d <= 0 {
		return errors.New("must be a positive duration")
	}
	return nil
}

// ObserveFault refuses pprof with no listener: there is nothing to mount the
// handlers on, and the operator who set it believes it did something.
func ObserveFault(c *config.Config) error {
	if config.Val(c, ObservePprof) && config.Val(c, ObserveAddr) == "" {
		return errors.New("MARGINCE_OBSERVE_PPROF=true serves profiles on the observe listener, " +
			"and MARGINCE_OBSERVE_ADDR is unset so there is none: set an address, or drop the pprof setting")
	}
	return nil
}
