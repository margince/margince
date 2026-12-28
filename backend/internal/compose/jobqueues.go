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

// River normally wakes queues on insert. Scheduled jobs and missed
// notifications can wait for a poll. Keep paged imports on the default.
const (
	requestedPoll  = 5 * time.Second
	backgroundPoll = 15 * time.Second
)

const graphProjectionQueue = "graph_projection"

func jobQueues() map[string]river.QueueConfig {
	return map[string]river.QueueConfig{
		river.QueueDefault:   {MaxWorkers: 5},
		"data_task":          {MaxWorkers: 1},
		mailHistoryQueue:     {MaxWorkers: 2},
		mailAdmissionQueue:   {MaxWorkers: 1, FetchPollInterval: requestedPoll},
		graphProjectionQueue: {MaxWorkers: 1, FetchPollInterval: backgroundPoll},
		// Large outbound uploads can occupy a slot for minutes.
		commsSendQueue:       {MaxWorkers: commsSendMaxWorkers},
		deepReadQueue:        {MaxWorkers: deepReadMaxWorkers, FetchPollInterval: requestedPoll},
		capturePartSlimQueue: {MaxWorkers: capturePartSlimMaxWorkers, FetchPollInterval: backgroundPoll},
		rateRefreshQueue:     {MaxWorkers: rateRefreshMaxWorkers, FetchPollInterval: backgroundPoll},
		aiCaptureQueue:       {MaxWorkers: aiCaptureMaxWorkers, FetchPollInterval: backgroundPoll},
		// Someone waiting for a transcript must not queue behind bulk AI work.
		transcriptReadQueue: {MaxWorkers: transcriptReadMaxWorkers},
		// Geocoding, VAT and technical lookups each require a single requester in addition to pacing.
		geocodeQueue: {MaxWorkers: geocodeMaxWorkers, FetchPollInterval: backgroundPoll},
		// Concurrent rescans would wait on the same lock.
		assuranceRescanQueue:  {MaxWorkers: assuranceRescanMaxWorkers, FetchPollInterval: backgroundPoll},
		vatCheckQueue:         {MaxWorkers: vatCheckMaxWorkers, FetchPollInterval: requestedPoll},
		technicalLookupQueue:  {MaxWorkers: technicalLookupMaxWorkers, FetchPollInterval: backgroundPoll},
		webhookRetryQueue:     {MaxWorkers: webhookRetryMaxWorkers, FetchPollInterval: backgroundPoll},
		agentSchedulerQueue:   {MaxWorkers: agentSchedulerMaxWorkers, FetchPollInterval: requestedPoll},
		privacyRetentionQueue: {MaxWorkers: privacyRetentionMaxWorkers, FetchPollInterval: backgroundPoll},
		// One writer prevents import slices interleaving. Test runs have a separate queue.
		importWriteQueue:    {MaxWorkers: importWriteMaxWorkers},
		importCheckQueue:    {MaxWorkers: importCheckMaxWorkers},
		accountingReadQueue: {MaxWorkers: accountingReadMaxWorkers, FetchPollInterval: requestedPoll},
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
