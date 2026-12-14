// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

import (
	"context"
	"time"
)

// AutoReplyReport is what an out-of-office reply says: who is away and the day
// they are back. A reply that names no return day is not reported, because it
// states no fact a seller can plan by.
type AutoReplyReport struct {
	// From is the address that answered automatically. External text.
	From string
	// SentAt is when the reply was written.
	SentAt time.Time
	// ReturnsOn is the first day the sender is back, at midnight UTC.
	ReturnsOn time.Time
	// Answers lists the Message-IDs the reply says it answers, unbracketed.
	// The sink acts only when one of them is mail we sent to From.
	Answers []string
}

// AutoReplySink records the return day of an out-of-office reply. A sink that
// also records bounces may implement it, so every connector that reports a
// bounce reports an out-of-office reply too. The reply itself stays off the
// timeline, as before.
type AutoReplySink interface {
	RecordAutoReply(ctx context.Context, report AutoReplyReport) error
}
