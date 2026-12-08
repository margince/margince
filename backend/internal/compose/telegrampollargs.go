// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import "github.com/riverqueue/river"

// TelegramPollSweepArgs schedules one dispatch pass: it scans for live channel
// connections and queues one poll job each. A job per connection keeps one bot's
// outage from the others, and is the only place per-bot uniqueness can sit.
type TelegramPollSweepArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (TelegramPollSweepArgs) Kind() string { return "telegram_poll_sweep" }

// FleetWide marks this a dispatcher: it enumerates and enqueues,
// and does no tenant work of its own (jobs.FleetWide).
func (TelegramPollSweepArgs) FleetWide() {}

// TelegramPollArgs polls one connection. The cursor is not in the args because it
// moves; the job reads it when it runs (see LoadChannelPollTarget).
type TelegramPollArgs struct {
	ConnectionID string `json:"connection_id"`
}

// Kind is the stable job identifier River persists in river_job.
func (TelegramPollArgs) Kind() string { return "telegram_poll" }

// InsertOpts binds uniqueness to the args type, so every caller keeps it. Two
// polls of one bot would each acknowledge updates the other had yet to store.
// `completed` is outside the window, so a finished poll does not block the next.
// TestArgsOwnedAttemptCapsMatchTheirDeclaration holds the cap to api/jobs.yaml.
func (TelegramPollArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: sweptJobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: activeSweepStates},
	}
}
