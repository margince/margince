// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// Wiring the integration lane drives, behind the integration tag so no
// shipped binary carries it.

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/homeoutcome"
	"github.com/margince/margince/backend/internal/compose/loopfault"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/migration"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ActAsImportRunForTest binds the principal an import attempt runs as, through
// the rebuild the import job calls, on a context already bound to the workspace.
func ActAsImportRunForTest(ctx context.Context, pool *pgxpool.Pool, run migration.Run) (context.Context, error) {
	return storedActor{authority: IdentityService(pool)}.actAsRun(ctx, run)
}

// CaptureRegistryWithoutConnectorsForTest is the production registry with no connector.
func CaptureRegistryWithoutConnectorsForTest(pool *pgxpool.Pool, vault keyvault.Vault) *capture.Registry {
	return capture.NewRegistry(InstallationDB(pool), newCaptureSink(pool, CaptureConfig{}), IdentityService(pool), vault)
}

// MailAuthorityForTest is the send pre-flight over registry, with every mail
// provider's app taken as configured, so a seeded grant alone decides.
//
//nolint:ireturn // SendPath takes the seam, and the production type behind it is private to compose.
func MailAuthorityForTest(registry *capture.Registry) activities.SendAuthority {
	return mailboxAuthority{grants: registry, mailAppConfigured: func(context.Context, string) (bool, error) { return true, nil }}
}

// SharedMailboxRouterForTest is the /v1 router over the connector and timeline
// handlers on registry. login stands in for the IMAP server's answer.
func SharedMailboxRouterForTest(pool *pgxpool.Pool, registry *capture.Registry, login func(context.Context, connector.AuthRequest) (connector.Auth, error)) http.Handler {
	srv := Server{
		connectorHandlers:  connectorHandlers{registry: registry, imapAuthenticate: login},
		activitiesHandlers: newActivitiesHandlers(pool),
	}
	return crmcontracts.HandlerFromMuxWithBaseURL(srv, chi.NewRouter(), "/v1")
}

// TaskRecommendationForTest is the accept-time check of a suggested task, over
// the deal status service the product wires, read at now.
func TaskRecommendationForTest(pool *pgxpool.Pool, now func() time.Time) activities.TaskRecommendation {
	return taskRecommendationFrom(newCurrentAdviceService(pool, now))
}

// DealMovesForHomeForTest is the deal advice the Home queue reads, bound to
// the deal status service the way the Worklist wires it.
func DealMovesForHomeForTest(cards *dealstatus.Service) attention.DealMoves { //nolint:ireturn // the seam is public, its type private to compose.
	return attentionDealMoves{cards: cards}
}

// SlippingListerForTest is the seller's slipping-deals list, as the tool reads it.
func SlippingListerForTest(pool *pgxpool.Pool) agents.SlippingLister {
	return slippingLister(pool)
}

// TeamServiceForTest is identity with capture's team seam, as the API wires it.
func TeamServiceForTest(pool *pgxpool.Pool) *identity.Service {
	return IdentityService(pool).WithMailCapture(mailCaptureSeam{})
}

// WithChatProviderAPIsForTest checks WhatsApp numbers, the Meta app and Zalo
// Official Accounts through these clients in place of Meta's and Zalo's own
// hosts. A nil client keeps the real one. It must follow WithChannelSurface and
// the key vault.
func WithChatProviderAPIsForTest(graph *whatsapp.Client, zaloAPI *zalo.Client) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		if graph != nil {
			s.channelHandlers = s.WithWhatsAppGraph(graph)
		}
		if graph != nil && s.connectorAppHandlers.store != nil {
			s.connectorAppHandlers.store = s.connectorAppHandlers.store.WithMetaGraph(graph)
		}
		if zaloAPI != nil {
			s.channelHandlers = s.WithZaloClient(zaloAPI)
		}
	}
}

// WithTelegramAPIForTest confirms Telegram bots through api in place of
// Telegram's own host. It must follow WithChannelSurface.
func WithTelegramAPIForTest(api telegram.API) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.channelHandlers = s.WithBotCheck(capture.ProviderTelegram, capture.TelegramBotCheck{API: api})
	}
}

// WithConsentClockForTest pins the consent store's clock; the store is shared, so option order does not matter.
func WithConsentClockForTest(now func() time.Time) Option {
	return func(s *Server, _ *pgxpool.Pool) { s.consentHandlers = s.WithClock(now) }
}

// WithCallOutcomeClockForTest pins the clock the call outcome write reads.
func WithCallOutcomeClockForTest(now func() time.Time) Option {
	return func(s *Server, pool *pgxpool.Pool) { s.homeOutcomeHandlers = newHomeOutcomeHandlers(pool, now) }
}

// WithRunnerReadFailureForTest refuses selected reads inside the real registry.
func WithRunnerReadFailureForTest(fail loopfault.Failure) RunnerOption {
	return func(s *RunnerService) { s.features.readFailure = fail }
}

// InstallationBindingForTest is the worker middleware the production client
// runs, for a test that works a job through River's test worker.
func InstallationBindingForTest(pool *pgxpool.Pool) *jobs.WorkerBindingPlugin {
	return jobs.WorkerBinding(installationBinding(pool))
}

// DealStatusForHomeReadCost is the deal status service as Home's deal moves
// read it, so the home-read-cost bench times the production wiring.
func DealStatusForHomeReadCost(pool *pgxpool.Pool, now func() time.Time) *dealstatus.Service {
	return newDealMovesStatusService(pool, now)
}

// CallOutcomeServiceForTest is the call outcome write without its HTTP door, for a test that meters its statements.
func CallOutcomeServiceForTest(pool *pgxpool.Pool, now func() time.Time) homeoutcome.Service {
	return newHomeOutcomeService(pool, now)
}
