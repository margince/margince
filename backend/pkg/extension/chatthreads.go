// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extension

import (
	"context"
	"time"
)

// ChatThreadTextCharacters is how many characters of a thread's first message
// ChatThread.Text gives.
const ChatThreadTextCharacters = 500

// ChatProviderTeams names Microsoft Teams in ChatThreadQuery.Provider.
const ChatProviderTeams = "teams"

// ChatThreadRepo is the door a unit finds the threads of a connected chat
// channel through: `tx.Core().ChatThreads().List(…)`. It reads and stores
// nothing. A unit that picks a thread binds it with the linkChannel route.
type ChatThreadRepo interface {
	// List answers the threads of one channel, newest activity first. Any
	// channel the bot is not in, or the installation has not approved, answers
	// ErrNotFound. A scheduled job has no caller and answers ErrForbidden.
	// Past the unit's per-minute read allowance it answers ErrRateLimited.
	// Each call writes an export row to the audit log.
	List(ctx context.Context, q ChatThreadQuery) (Page[ChatThread], error)
}

// ChatThreadQuery narrows a thread list.
type ChatThreadQuery struct {
	ReadPage
	// Provider is ChatProviderTeams.
	Provider string
	// Channel is a channel the installation's bot is already in, as the
	// connect flow names it.
	Channel string
	// Since keeps only threads with activity after it. Zero keeps all. A thread
	// with MoreReplies cannot be proved older, so it is kept.
	Since time.Time
	// Unlinked keeps only threads that no active channel link bound to that
	// thread follows.
	Unlinked bool
	// ExactReplies reads the remaining reply pages of a thread whose first page
	// was incomplete, so Replies and UpdatedAt are exact. Each extra provider
	// call spends the unit's read allowance, and the extra calls of one List are
	// capped. When the allowance or the cap runs out, the thread keeps its lower
	// bound with MoreReplies set. Off by default.
	ExactReplies bool
}

// ChatThread is one thread of a chat channel.
type ChatThread struct {
	// RootID names the thread to linkChannel as root_id.
	RootID string
	// Subject is what the poster typed above the first message; empty when none.
	Subject string
	// Text is the first ChatThreadTextCharacters characters of the first message.
	Text string
	// Replies is how many replies the thread has, or at least that many when
	// MoreReplies is set.
	Replies     int
	MoreReplies bool
	// UpdatedAt is the latest post, edit or deletion in the thread. It is a
	// lower bound when MoreReplies is set.
	UpdatedAt time.Time
}
