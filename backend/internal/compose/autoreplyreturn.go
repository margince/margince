// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// An out-of-office reply is a fact about the buyer's calendar. The next call
// attempt the seller planned for that person moves to the day they are back.
// The reply never reaches the timeline, so it moves nothing else: no deal goes
// to Review or Act now because of it.
//
// It acts only on a reply that answers mail we sent to that address, so a
// forged reply moves nothing. It is best effort: capture finishes whatever
// happens here, because a failed move must never block mail ingestion.

import (
	"context"
	"log/slog"
	"strings"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

var _ connector.AutoReplySink = commsBounceSink{}

// movedNote is what a moved attempt's title says, so the row shows why.
const movedNote = " · Out of office until "

// RecordAutoReply moves the mailbox owner's planned attempts about the sender
// to the return day. It never returns an error: a failure is logged.
func (b commsBounceSink) RecordAutoReply(ctx context.Context, report connector.AutoReplyReport) error {
	actor, err := storekit.Actor(ctx)
	if err != nil || actor.UserID.IsZero() {
		return nil //nolint:nilerr // best effort: capture must finish
	}
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return nil //nolint:nilerr // a seat that cannot write moves nothing
	}
	ours, err := b.tasks.SentMailTo(ctx, report.Answers, report.From)
	if err != nil {
		slog.WarnContext(ctx, "an out-of-office reply could not be checked against our sent mail", "error", err)
		return nil
	}
	if !ours {
		return nil
	}
	attempts, err := b.tasks.PlannedAttemptsWith(ctx, actor.UserID, report.From, report.ReturnsOn)
	if err != nil {
		slog.WarnContext(ctx, "the planned attempts of an out-of-office sender could not be read", "error", err)
		return nil
	}
	note := movedNote + report.ReturnsOn.Format("2 Jan 2006") + ", next try moved"
	for _, attempt := range attempts {
		subject := strings.TrimSpace(strings.SplitN(attempt.Subject, movedNote, 2)[0]) + note
		in := activities.UpdateActivityInput{
			Subject: &subject, DueAt: &report.ReturnsOn, DueHasTime: new(false), IfVersion: new(attempt.Version),
		}
		if _, err := b.tasks.UpdateActivity(ctx, attempt.ID, in); err != nil {
			slog.WarnContext(ctx, "a planned attempt could not be moved to the day the buyer is back", "attempt", attempt.ID, "error", err)
		}
	}
	return nil
}
