// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// maxSendChecks and sendCheckBudget bound the engine questions one request asks.
const (
	maxSendChecks   = 50
	sendCheckBudget = 10 * time.Second
)

// ScheduledSendCheck is the engine's current answer about one waiting message.
type ScheduledSendCheck struct {
	ID      ids.UUID
	Version int64
	// Preview is nil when the message was not checked, which permits nothing.
	Preview *SendPreview
}

// CheckWaitingSends asks the engine about each of the caller's waiting mails,
// soonest first, and records nothing. A message not reached within the budget,
// or whose check failed, is listed unchecked.
func (s *Store) CheckWaitingSends(ctx context.Context, previewer SendPreviewer, within time.Duration) ([]ScheduledSendCheck, error) {
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return nil, err
	}
	if previewer == nil {
		return nil, errNoPreviewAuthority
	}
	waiting, err := s.ListScheduledSends(ctx, ScheduledSendFilter{Status: ScheduledStatusScheduled})
	if err != nil {
		return nil, err
	}
	checking, done := context.WithTimeout(ctx, within)
	defer done()
	out := make([]ScheduledSendCheck, 0, len(waiting))
	for _, message := range waiting {
		if message.frozen.ChannelProvider != "" {
			continue
		}
		check := ScheduledSendCheck{ID: message.ID, Version: message.Version}
		if len(out) < maxSendChecks && checking.Err() == nil {
			preview, err := s.previewWaiting(checking, message, previewer)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err != nil {
				slog.WarnContext(ctx, "waiting message listed without its send check", "err", err, "scheduled_send", message.ID)
			} else {
				check.Preview = &preview
			}
		}
		out = append(out, check)
	}
	return out, nil
}

// previewWaiting asks about the frozen message what its fire will ask.
func (s *Store) previewWaiting(ctx context.Context, message ScheduledSend, previewer SendPreviewer) (SendPreview, error) {
	in, also, err := message.PreviewMessage()
	if err != nil {
		return SendPreview{}, err
	}
	origin := FromAccount(message.Links)
	if message.OriginKind == originKindReply {
		origin = FromActivity(message.Anchor).AlsoFiledUnder(also)
	}
	return s.PreviewSend(ctx, origin, previewInputOf(in), previewer)
}
