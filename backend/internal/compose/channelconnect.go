// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/channelstore"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// WithChannelSurface must precede WithKeyvault so mutations receive its vault.
func WithChannelSurface() Option {
	return func(s *Server, pool *pgxpool.Pool) {
		db := InstallationDB(pool)
		s.channelHandlers = capture.NewChannelHandlers(channelstore.New(db, nil, s.log, installedRbacObjects())).WithWebhookBaseURL(apiOrigin(s.apiBaseURL, s.send.PublicBaseURL)).
			WithConversationHandling(NewChatConversationSettings(db))
	}
}

// WithTelegramPollNow queues a Telegram bot's poll as it connects or takes a
// new token, so its setup does not wait for the sweep. It must follow
// WithChannelSurface.
func WithTelegramPollNow(inserter *jobs.Runner) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.channelHandlers = s.WithPollNow(telegramPollNow(inserter))
	}
}

func telegramPollNow(inserter *jobs.Runner) capture.PollNow {
	return func(ctx context.Context, tx pgx.Tx, connection ids.UUID) error {
		args := TelegramPollArgs{ConnectionID: connection.String()}
		return inserter.EnqueueTx(ctx, tx, args, jobs.QueuedAsArgs(args, nil))
	}
}

func chatEventRetry(inserter *jobs.Runner) capture.ChatRetry {
	return func(ctx context.Context, tx pgx.Tx, connection ids.UUID, retained func(ids.UUID, string) (bool, error)) (int, error) {
		return inserter.RetryCaptureJobsTx(ctx, tx, connection, []string{(WhatsAppIngestArgs{}).Kind(), (ZaloOAIngestArgs{}).Kind(), (TelegramIngestArgs{}).Kind()}, retained)
	}
}
