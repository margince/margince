// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatwire

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
)

// RootRef keeps source-root identity and revision evidence together.
type RootRef struct {
	ID        string
	Revision  string
	UpdatedAt time.Time
	Deleted   bool
	// Subject is what the poster typed above the root message, empty when none.
	Subject string
	// Text is the root message as plain text, in full.
	Text string
	// Replies is how many replies the page carried. MoreReplies says there are
	// more than that, and the count is then a lower bound.
	Replies     int
	MoreReplies bool
}

// RootPage carries discovery continuation separately from completed scan coverage.
type RootPage struct {
	Roots      []RootRef
	Next       string
	Checkpoint string
}

// ThreadPage distinguishes pagination from confirmed source deletion.
type ThreadPage struct {
	Revision string
	Messages []Message
	Next     string
	Deleted  bool
}

// RootReader provides canonical thread state for edit and deletion reconciliation.
type RootReader interface {
	Roots(context.Context, string, time.Time, string) (RootPage, error)
	Thread(context.Context, string, string, string) (ThreadPage, error)
	Audience(context.Context, string) (messaging.Conversation, error)
}

// ReplyTally is the exact state of one root's replies, or what was read before
// the reader was told to stop.
type ReplyTally struct {
	Replies   int
	UpdatedAt time.Time
	// Complete is false when the reader stopped before the last reply page.
	Complete bool
}

// ReplyCounter reads a root's reply pages. Before every provider call it asks
// more, and stops with Complete false when more answers no.
type ReplyCounter interface {
	CountReplies(ctx context.Context, channel, root string, more func() bool) (ReplyTally, error)
}
