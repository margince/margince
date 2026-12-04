// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/messengeraccounts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// WithChannelSurface must precede WithKeyvault so mutations receive its vault.
func WithChannelSurface() Option {
	return func(s *Server, pool *pgxpool.Pool) {
		s.channelHandlers = capture.NewChannelHandlers(
			capture.NewChannelStore(InstallationDB(pool), nil, telegram.NewAPI(nil, ""), s.log).WithAuthority(messengeraccounts.MemberAuthority).
				WithWhatsAppGraph(whatsapp.NewClient(nil, "", "")).WithZaloClient(zalo.NewClient(nil, "", ""))).
			WithWebhookBaseURL(apiOrigin(s.apiBaseURL, s.send.PublicBaseURL))
	}
}

// WithChatProviderAPIs checks WhatsApp numbers and Zalo Official Accounts
// through these clients in place of Meta's and Zalo's own hosts. A nil client
// keeps the real one. It must follow WithChannelSurface.
func WithChatProviderAPIs(graph *whatsapp.Client, zaloAPI *zalo.Client) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		if graph != nil {
			s.channelHandlers = s.channelHandlers.WithWhatsAppGraph(graph)
		}
		if zaloAPI != nil {
			s.channelHandlers = s.channelHandlers.WithZaloClient(zaloAPI)
		}
	}
}

func chatEventRetry(inserter *jobs.Runner) capture.ChatRetry {
	return func(ctx context.Context, tx pgx.Tx, connection ids.UUID, retained func(ids.UUID, string) (bool, error)) (int, error) {
		return inserter.RetryCaptureJobsTx(ctx, tx, connection, []string{(WhatsAppIngestArgs{}).Kind(), (ZaloOAIngestArgs{}).Kind(), (TelegramIngestArgs{}).Kind()}, retained)
	}
}
