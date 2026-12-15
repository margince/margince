// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/channelstore"
	"github.com/margince/margince/backend/internal/compose/inquiries"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// WithChannelSurface must precede WithKeyvault so mutations receive its vault.
func WithChannelSurface() Option {
	return func(s *Server, pool *pgxpool.Pool) {
		db := InstallationDB(pool)
		s.channelHandlers = capture.NewChannelHandlers(channelstore.New(db, nil, s.log, installedRbacObjects())).WithWebhookBaseURL(apiOrigin(s.apiBaseURL, s.send.PublicBaseURL)).
			WithConversationHandling(NewChatConversationSettings(db)).WithSetupChecks(s.setupMarks.Checks(s.log)).WithZaloDomainSettings(capture.ZaloDomainSettings{Config: StoredConfig(pool), Locks: loadedLocks})
	}
}

// WithTelegramPollNow queues a Telegram bot's poll as it connects or takes a new
// token, so its setup does not wait for the sweep. It follows WithChannelSurface.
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

// WithSetupMarks keeps when the webhook routes' setup checks arrived. Options that read them may come before it.
func WithSetupMarks(marks capture.SetupMarks) Option {
	return func(s *Server, _ *pgxpool.Pool) { s.setupMarks.Use(marks) }
}

// newChatRouting hands out business chat conversations. The workflow engine,
// the automation store and the account row's settings all check plans with it.
func newChatRouting(db *database.DB) inquiries.ChatRouting {
	records := newContactsStore(db).WithShareRequests(contactShareRequests(db.Pool()))
	return inquiries.NewChatRouting(db, records, channelstore.New(db, nil, slog.Default(), installedRbacObjects()), providerLabel, colleagueAuthority(db))
}

// NewChatConversationSettings reads and saves the conversation plans of
// business messaging accounts, as the account row's menu does.
func NewChatConversationSettings(db *database.DB) inquiries.ChatSettings {
	return inquiries.NewChatSettings(db, newChatRouting(db))
}
