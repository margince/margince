// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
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
				logUncheckedSend(ctx, message.ID, err)
			} else {
				check.Preview = &preview
			}
		}
		out = append(out, check)
	}
	return out, nil
}

// logUncheckedSend logs a refusal by its code alone, because its words can quote
// a private file name. An infrastructure fault keeps its cause.
func logUncheckedSend(ctx context.Context, id ids.UUID, err error) {
	attrs := []slog.Attr{slog.Any("scheduled_send", id)}
	if fault, classified := httperr.Classify(err); classified {
		code := fault.Code
		if len(fault.Fields) > 0 {
			code = fault.Fields[0].Code
		}
		attrs = append(attrs, slog.String("cause", code))
		err = fault.InfraCause
	}
	if err != nil {
		attrs = append(attrs, slog.Any("err", err))
	}
	slog.LogAttrs(ctx, slog.LevelWarn, "waiting message listed without its send check", attrs...)
}

// previewWaiting asks what the preview endpoints ask. The fire may also spend a
// recorded exception and uses the frozen sending entity; this asks about neither.
func (s *Store) previewWaiting(ctx context.Context, message ScheduledSend, previewer SendPreviewer) (SendPreview, error) {
	in, origin, err := message.PreviewMessage()
	if err != nil {
		return SendPreview{}, err
	}
	return s.PreviewSend(ctx, origin, previewInputOf(in), previewer)
}
