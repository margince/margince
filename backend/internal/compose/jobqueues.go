// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The queue set. Each entry's bound is a deliberate posture, not a tuning
// knob: a long, outbound-bound or model-bound pass gets its own pool so it
// cannot evict the short maintenance jobs from the default queue.

import (
	"time"

	"github.com/riverqueue/river"
)

// Notifications still wake these queues immediately. A missed notification
// can wait five seconds for background maintenance and scheduled imports.
func backgroundQueue(limit int) river.QueueConfig {
	return river.QueueConfig{MaxWorkers: limit, FetchPollInterval: 5 * time.Second}
}

const graphProjectionQueue = "graph_projection"

func jobQueues() map[string]river.QueueConfig {
	return map[string]river.QueueConfig{
		river.QueueDefault:   {MaxWorkers: 5},
		"data_task":          backgroundQueue(1),
		mailHistoryQueue:     backgroundQueue(2),
		mailAdmissionQueue:   backgroundQueue(1),
		graphProjectionQueue: backgroundQueue(1),
		// Large outbound uploads can occupy a slot for minutes.
		commsSendQueue:       {MaxWorkers: commsSendMaxWorkers},
		deepReadQueue:        {MaxWorkers: deepReadMaxWorkers},
		capturePartSlimQueue: backgroundQueue(capturePartSlimMaxWorkers),
		rateRefreshQueue:     backgroundQueue(rateRefreshMaxWorkers),
		aiCaptureQueue:       backgroundQueue(aiCaptureMaxWorkers),
		// Someone waiting for a transcript must not queue behind bulk AI work.
		transcriptReadQueue: {MaxWorkers: transcriptReadMaxWorkers},
		// Geocoding, VAT and technical lookups each require a single requester in addition to pacing.
		geocodeQueue: backgroundQueue(geocodeMaxWorkers),
		// Concurrent rescans would wait on the same lock.
		assuranceRescanQueue:  {MaxWorkers: assuranceRescanMaxWorkers},
		vatCheckQueue:         {MaxWorkers: vatCheckMaxWorkers},
		technicalLookupQueue:  backgroundQueue(technicalLookupMaxWorkers),
		webhookRetryQueue:     {MaxWorkers: webhookRetryMaxWorkers},
		agentSchedulerQueue:   {MaxWorkers: agentSchedulerMaxWorkers},
		privacyRetentionQueue: backgroundQueue(privacyRetentionMaxWorkers),
		// One writer prevents import slices interleaving. Test runs have a separate queue.
		importWriteQueue:    {MaxWorkers: importWriteMaxWorkers},
		importCheckQueue:    {MaxWorkers: importCheckMaxWorkers},
		accountingReadQueue: {MaxWorkers: accountingReadMaxWorkers},
	}
}

// WorkerQueueConcurrency derives process job demand from the declared queue limits.
func WorkerQueueConcurrency() int {
	total := 0
	for _, queue := range jobQueues() {
		total += queue.MaxWorkers
	}
	return total
}
