// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// An out-of-office reply is a fact about the buyer's calendar. The next call
// attempt the seller planned for that person moves to the day they are back.
// The reply never reaches the timeline, so it moves nothing else: no deal goes
// to Review or Act now because of it.

import (
	"context"
	"fmt"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

var _ connector.AutoReplySink = commsBounceSink{}

// RecordAutoReply moves the mailbox owner's planned attempts about the sender
// to the return day. A sender nobody planned an attempt for changes nothing.
func (b commsBounceSink) RecordAutoReply(ctx context.Context, report connector.AutoReplyReport) error {
	actor, err := storekit.Actor(ctx)
	if err != nil {
		return err
	}
	if actor.UserID.IsZero() {
		return nil
	}
	attempts, err := b.tasks.PlannedAttemptsWith(ctx, actor.UserID, report.From, report.ReturnsOn)
	if err != nil {
		return err
	}
	for _, attempt := range attempts {
		in := activities.UpdateActivityInput{
			DueAt: &report.ReturnsOn, DueHasTime: new(false), IfVersion: new(attempt.Version),
		}
		if _, err := b.tasks.UpdateActivity(ctx, attempt.ID, in); err != nil {
			return fmt.Errorf("compose: moving a planned attempt to the day the buyer is back: %w", err)
		}
	}
	return nil
}
