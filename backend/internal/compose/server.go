// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The contract HTTP surface: module transport handlers, aggregated by embedding
// (the Server struct below is the inventory), together cover every operation
// crmcontracts.ServerInterface declares. The chassis (headers, correlation, panic
// recovery) is platform/httpserver; what lives here is the wiring.

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/briefs"
	"github.com/margince/margince/backend/internal/compose/chatmembers"
	"github.com/margince/margince/backend/internal/compose/coachdeal"
	"github.com/margince/margince/backend/internal/compose/legalreviewdesk"
	"github.com/margince/margince/backend/internal/compose/legalreviewrecords"
	"github.com/margince/margince/backend/internal/compose/vacuumhealth"
	"github.com/margince/margince/backend/internal/compose/weekly"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/aiactivity"
	"github.com/margince/margince/backend/internal/modules/assignments"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/collections"
	"github.com/margince/margince/backend/internal/modules/commissions"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/continuity"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/customfields"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/introductions"
	"github.com/margince/margince/backend/internal/modules/knowledge"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/modules/recordlinks"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/modules/webforms"
	"github.com/margince/margince/backend/internal/modules/weeklyplan"
	"github.com/margince/margince/backend/internal/platform/agentvolume"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/platform/instrument"
)

// Option, readinessChecks, and every With* role-customization function live
// in serveroptions.go — the per-process-role wiring surface, kept separate
// from the struct/router assembly below.

// New wires the modules and returns the ready http.Handler: contract
// routes under /v1, health probe, session middleware, panic recovery.
func New(pool *pgxpool.Pool, log *slog.Logger, exts *Extensions, opts ...Option) http.Handler {
	// The fieldcatalog seam for deals (newContactsHandlers carries the full
	// note): active cf_* deal columns ride deal payloads on both surfaces.
	dealsH := deals.NewHandlers(InstallationDB(pool), DealsInstallation()).
		WithFieldCatalog(customfields.NewService(pool, nil)).
		WithSuggestionEffects(dealSuggestionEffects{}).
		WithSettings(StoredConfig(pool)).
		WithStageMoveOwnerSwitch(ownerMovesStages).
		WithLocks(loadedLocks).
		WithLegalReviewDocuments(legalReviewDocuments{store: activities.NewStore(InstallationDB(pool))}).
		WithLegalReviewDesk(legalreviewdesk.Desk{Approvals: NewApprovalsService(InstallationDB(pool)), Notices: notices.NewStore(InstallationDB(pool))}).
		WithLegalReviewRecords(legalreviewrecords.New(contracts.NewStore(InstallationDB(pool), ContractFreezeRate(pool), ContractTimezone()), activities.NewStore(InstallationDB(pool))))
	// Bootstrap happens at boot from deployment configuration
	// (EnsureInstallation, A107/ADR-0061) — the HTTP surface only ever
	// serves the already-bound singleton company.
	// The login path reads the enforced-SSO policy fresh per attempt, so an
	// admin turning the mode on or off takes effect without a restart. A
	// dedicated settings-store handle rather than the one the settings HANDLERS
	// hold: both are stateless readers over the same rows, and the login service
	// is composed here while that store is assembled elsewhere.
	authPolicy := identity.NewInstallationSettings(InstallationDB(pool), NewSettingsStore(pool), StoredConfig(pool))
	identitySvc := IdentityService(pool).
		WithConfig(StoredConfig(pool)).
		WithRequireSSO(authPolicy.SSOEnforced).
		WithAdmissionSettings(authPolicy.AdmissionSettings).
		WithGroupRoleMap(authPolicy.GroupRoleMap).
		WithMailCapture(mailCaptureSeam{}).
		WithLeadForms(webforms.FormsClaimedByTx)
	// The standing-grant edge: identity mints the credential, agents/runner
	// stores the answer, and neither may import the other. Both halves of one
	// fact, committed in one transaction — agentgrantseam.go says why.
	anchor := newContactsStore(InstallationDB(pool))
	authH := identity.NewHandlers(identitySvc).
		WithAgentGrants(agentGrantStore{store: runner.NewStore(InstallationDB(pool))}, grantableAgentNames()).
		WithCompanyChatAccounts(chatmembers.CompanyAccounts(InstallationDB(pool))).
		WithInstallationDescribed(installationDescribed(anchor)).
		WithInstallationBrand(installationBrand(anchor)).
		WithEntityMembership(anchor.AssignLegalEntityMemberTx)

	// The transport directory, loaded on the REAL assembly path rather than in
	// newServer: route-level tests construct that one directly with a pool that
	// was never dialled, and a struct constructor is the wrong place to reach a
	// database anyway. Every role that serves /v1 comes through here.
	if exts == nil {
		exts = &Extensions{}
	}
	loadChannelProviderDirectoryOrLog(pool, exts, log)
	// Said once, where an operator reads it: whether this build knows what the
	// law requires it to keep.
	announceStatutoryFloorFrom(pool, log)

	srv := newServer(pool, log, exts, authH, dealsH)
	srv.views = &viewDoor{}
	for _, opt := range opts {
		opt(&srv, pool)
	}
	srv.bindExtensions()
	srv.applySendPath(pool)
	srv.publishCoreFeatures()
	srv.publishListsAvailability(pool)
	srv.customfieldsHandlers = srv.WithChoiceRemovers(CustomFieldChoiceRemovers())
	srv.authHandlers = srv.WithAnalyticsStartup(srv.analyticsStartup)
	// After the lists switch, so /me probes list_id through the resolvers the deal and lead lists hold.
	srv.authHandlers = srv.WithRefusedDealFilters(srv.RefusedListFilters).WithRefusedLeadFilters(srv.RefusedLeadFilters)
	// Built once, after the last option, on the Server that is served. So the
	// tools reach every engine an option installed, in any option order.
	srv.buildToolRegistry(pool)
	srv.authHandlers = srv.WithReachableAreas(reachableAreasOf(srv.toolRegistry))
	// Bound here for the same reason, and on the same Server: deactivation has
	// to be able to destroy the provider secrets it withdrew.
	installCaptureCredentialReaper(&srv, log)
	// After the options too, because WithBlobstore decides whether a picture
	// has anywhere to live.
	installAvatarPictures(&srv, pool, log)
	// Wired unconditionally, not inside WithKeyvault: a role composed with no
	// vault still serves /installation/setup (every step reads "not
	// configured"), and the anonymous capabilities probe must report the same
	// first_run for it rather than only for a role that wired one. Reuses
	// identitySvc — see its own comment below for why the process holds one.
	srv.authHandlers = srv.WithFirstRunFn(srv.firstRunAnswer(identitySvc))
	srv.publishClientRegistration(pool, identitySvc)
	// After the option loop, because the two bases and the trusted proxies
	// arrive by options in any order.
	agentOrigin := agentAPIOrigin{api: srv.apiBaseURL, public: srv.send.PublicBaseURL, proxies: srv.trustedProxies}
	srv.agentBundleHandlers = newAgentBundleHandlers(agentOrigin, srv.connectorURL(), log)
	srv.authHandlers = srv.WithAgentAPIBase(agentOrigin.baseFor)
	// The meter pointer WithAgentVolume rebound, so the list reads the counters
	// the gate charges.
	srv.authHandlers = srv.WithPassportUsage(srv.volumeMeter)
	srv.afterSave = srv.volumeMeter.ForgetPolicy
	// After the option loop, so /me's answer and the endpoints' gate resolve one
	// rollout value whether or not WithCompanyContextRollout ran.
	srv.publishCompanyContextAvailability()

	api := contractAPI(srv, pool, identitySvc)
	srv.views.api = api
	ceiling := bodyCeilingFor(uploadCeilings(srv.uploadLimits), api)
	srv.views.ceiling = ceiling
	// ONE identity.Service for the whole process: contractAPI's admission
	// gate and the connector's authenticate closure share this instance, so
	// they share its singleton cache and its clock.
	mux := operationalMux(srv, pool, log, identitySvc, api)

	// noStoreOnCredentialPaths wraps the MUX, not the /v1 mount inside it.
	// ServeMux answers a path needing canonicalization ("//token", "a/../b")
	// with its own 307 before any registered handler runs, and that redirect
	// echoes the cleaned path — credential segment and all — into a Location
	// header. Mounted deeper, the middleware never saw those answers.
	//
	// ResolveClientIP sits just inside the panic guard and outside everything
	// else, so every per-IP limiter behind it — /v1, /oauth, /mcp, the
	// webhooks, the extension inbound routes — keys on the one address it
	// decided rather than on whichever proxy the request happened to arrive by.
	//
	// instrument.HTTP wraps everything inside the panic guard. A unit's HTTP
	// hook therefore sees no principal on the context.
	// r.RemoteAddr is still the proxy (before ResolveClientIP). The body is
	// not yet capped (before LimitBodies).
	// TraceContract sits outside the panic guard, so every /v1 answer (its 500
	// and a mux redirect included) carries X-Request-Id and an access line.
	settingsPolicy := identity.NewInstallationSettings(InstallationDB(pool), NewSettingsStore(pool), StoredConfig(pool))
	handler := servingConfig(srv.config, originalStorageHTTP(pool, srv.blob, httpserver.TraceContract(log, httpserver.RecoverPanics(log, instrument.HTTP(
		httpserver.ResolveClientIP(srv.trustedProxies,
			httpserver.LimitBodies(ceiling,
				httpserver.SecureHeaders(countingOwnSends(srv.ownSendCounts, capture.NewZaloDomainFile(InstallationDB(pool), noStoreOnCredentialPaths(mux)))))))))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(httpserver.WithAccessPolicy(r.Context(), settingsPolicy.LogRequests)))
	})
}

// newServer assembles the module handler sets. Every cross-module edge is
// injected here, or in the assembly step this calls for it
// (serverassembly.go) — never as a sibling import (ADR-0054).
// NewPrivacyHandlers wires every seam the privacy surface needs at construction.
func NewPrivacyHandlers(pool *pgxpool.Pool) privacy.Handlers {
	return privacy.NewHandlers(InstallationDB(pool), StoredConfig(pool)).WithLocks(loadedLocks).
		WithCountry(identity.CountryForDecision).WithExtensions(ExtensionData()).
		WithRawCapturePurger(RawCapturePurgerFor(InstallationDB(pool))).
		WithLegalHoldWriter(NewLegalHoldSeam(pool)).WithEdgeInvalidator(search.RecomputeEdgesForActivities).WithEdgeWithdrawal(search.RecomputeEdgesForWithdrawnActivities).
		WithRecordLabeler(newAttentionNames(InstallationDB(pool)))
}

func newServer(pool *pgxpool.Pool, log *slog.Logger, exts *Extensions, authH authHandlers, dealsH dealsHandlers) Server {
	// The compiled-in ceilings, taken from the deployment-config defaults rather
	// than restated here: one place resolves a default, so no composition can
	// disagree with the file about what "unconfigured" means.
	limits := DefaultUploadLimits()
	// ONE introductions store for the two surfaces that read it: the ask's own
	// handlers, and the Network tab asking which routes are already spoken
	// for. Two stores would be two clocks, and an ask could be born already
	// due on one of them.
	introStore := introductions.NewStore(InstallationDB(pool), time.Now)
	srv := Server{
		extensions: exts,
		queues:     &storeQueues{},
		// Built here rather than behind an option: an endpoint's own request
		// rate is not a feature a deployment opts into, and every role that
		// serves /v1 comes through this constructor.
		httpMetrics:      httpserver.NewHTTPMetrics(),
		uploadLimits:     limits,
		authHandlers:     authH,
		contactsHandlers: newContactsHandlers(pool, exts.CompanyTypes()).WithUploadLimit(limits.LinkedInImport),
		dealsHandlers:    dealsH,
		projectsHandlers: projects.HandlersOver(ProjectsStore(pool)),
		contractsHandlers: contracts.NewHandlers(InstallationDB(pool), ContractFreezeRate(pool), ContractTimezone()).
			WithFieldCatalog(customfields.NewService(pool, nil)),
		dealroomsHandlers:   dealrooms.NewHandlers(InstallationDB(pool)).WithCompanyName(identity.InstallationNameOf),
		commissionsHandlers: commissions.NewHandlers(InstallationDB(pool)),
		activitiesHandlers:  newActivitiesHandlers(pool).WithUploadLimit(limits.Attachment),
		// The ranking lane is the one read a page limit does not bound.
		// search_tsv is built with the 'simple' configuration and keeps
		// stopwords, so a high-frequency token matches nearly every row of
		// every admitted branch, and the score ORDER BY cannot be served by
		// the GIN index — Postgres ranks the whole corpus per branch, and the
		// limit bounds the rows RETURNED rather than the rows visited.
		//
		// CallerPredicateBudget because the shape of the SQL is ours and its
		// selectivity is the reader's, and because somebody is watching a box:
		// a glance that takes five seconds has already failed at being a
		// glance. The background stores built from the same module — the graph
		// reconcile, the drift sweep, the reindex pass — answer nobody and are
		// deliberately left unbounded here.
		searchHandlers: search.NewHandlers(
			rankedSearchDB(pool),
			collections.CountTagReachBatch, searchEmailSummaries, contacts.LivePartnerCompaniesBatch,
			contacts.CompanyLogoURLsBatch),
		// Constructed, not merely embedded: the handler carries no nil-pool
		// branch, so the zero value would panic on the first authenticated
		// read rather than answer anything at all.
		jobHealthHandlers:             jobHealthHandlers{pool: pool},
		captureHealthHandlers:         captureHealthHandlers{pool: pool, now: utcNow},
		extensionIngestHealthHandlers: extensionIngestHealthHandlers{pool: pool, now: utcNow},
		automaticWorkHandlers:         automaticWorkHandlers{pool: pool, now: utcNow},
		Endpoint:                      vacuumhealth.NewEndpoint(pool, utcNow),
		extensionSettingsHandlers:     extensionSettingsHandlers{store: NewSettingsStore(pool)},
		extensionsHandlers:            extensionsHandlers{pool: pool},
		recoveryHealthHandlers: recoveryHealthHandlers{
			ledger: continuity.NewStore(InstallationDB(pool)),
			now:    func() time.Time { return time.Now().UTC() },
		},
		consentHandlers:     newConsentHandlers(pool),
		collectionsHandlers: newCollectionsHandlers(pool),
		// The warm room ranks its contact edges by the §4 relationship
		// strength owned by contacts; injected through the adapter below so
		// signals never imports its sibling.
		financeHandlers: newFinanceHandlers(pool),
		// No adapter is registered by default, which is the supported
		// "no provider connected" configuration (PI-AC-9): every surface
		// answers honestly and nothing can reach the network. WithProvider
		// is what registers one.
		integrationsHandlers: newIntegrationsHandlers(pool, nil, nil, nil),
		signalsHandlers:      signals.NewHandlers(InstallationDB(pool), signalStrength{contacts: newContactsStore(InstallationDB(pool))}, signalSummaryWords),
		// The reversal seam is wired at construction rather than as an option:
		// undoability is part of what the history surface MEANS, and a server
		// that served the history without it would render buttons that answer
		// 404.
		// The raw-capture purger is wired at CONSTRUCTION rather than as an
		// option, for the reason the reversal seam above is: a controller's
		// release is an erasure, and an eraser that cannot reach the provider
		// original destroys the parsed text while an Art. 15 export serves the
		// verbatim copy back. Left to an option, a role that forgot it would
		// answer success to a release that erased half a record.
		// The hold seam is wired HERE and not left to an option for the reason
		// the purger above is not: a role that forgot it would answer 404 to a
		// controller placing a litigation hold, which reads as "no such record"
		// rather than as "this installation cannot hold one".
		privacyHandlers: NewPrivacyHandlers(pool),
		// The fieldcatalog seam lets renewal_reminder's preview validate a
		// draft/stored (object, date_field) pair against the workspace's own
		// live custom-field catalog before ever building SQL around it — the
		// same edge dealsH wires above.
		// The retry engine is the SAME registry the worker dispatches off
		// (NewWorkflowEngine), built here because retrying is an HTTP call and
		// the API server holds no engine otherwise. It carries no background
		// loop — nothing here starts dispatching; the handler drives one run
		// through it on demand, exactly as the time scan drives one on a tick.
		automationHandlers: newAutomationHandlers(pool),
		voiceHandlers: ai.NewHandlers(InstallationDB(pool), NewSeatBudget(pool)).WithLocks(loadedLocks).
			WithVoiceKnownSpeakers(voiceKnownSpeakers(pool)).WithVoiceSentMail(voiceSentMail(pool)).
			WithRoutingSettings(StoredConfig(pool)),
		// The names seam is the WEB surface's: a reader reading "explain this
		// number" meets the deals by name, while the MCP provider leaves it
		// unwired because a tool answers in ids.
		reportHandlers: reportHandlers{
			engine: newReportEngine(pool).WithNames(newAttentionNames(InstallationDB(pool))),
		},
		// The Morning Brief always serves on the deterministic §10.1 floor;
		// the L2 re-order is opt-in via WithBrief (the api role's model path).
		Handlers: briefs.NewHandlers(briefs.NewBriefEngine(pool, newContactsStore(InstallationDB(pool))).WithWinChances(chances.WinChances)),
		// The membership seam decides which team's week a lead may open: the
		// team id arrives from the request, and nothing on the row narrows it
		// to the reader.
		weeklyHandlers: weekly.NewHandlers(newWeeklyEngine(pool)),
		// ONE spelling of "which Monday": the plan and the review beside it must
		// be about the same seven days, and weekly owns that answer. A module
		// may not import compose, so it takes the function.
		weeklyPlanHandlers: weeklyplan.NewHandlers(
			WeeklyPlanStore(pool), func() time.Time { return time.Now().UTC() },
		),
		recordLinksHandlers: recordlinks.NewHandlers(recordlinks.NewStore(InstallationDB(pool))),
		// The forecast owns its arithmetic and nothing about deals, so the deal
		// rows and the fiscal window arrive as seams. Row scope is applied in
		// ForecastDeals, where the caller's authority already sits.
		// The assurance surface reads what last night's pass found. Its scan
		// is a job rather than a request, so the handler set is a read.
		assuranceHandlers: assurance.NewHandlers(
			assurance.NewStore(InstallationDB(pool)).WithSignalDecision(DecideAssuranceSignal), AssuranceExceptionsIn,
			func() time.Time { return time.Now().UTC() },
		).WithRun(assuranceRun(pool)),
		// One assembler, shared with the test that drives this handler: the
		// tab greys out a route the duplicate guard would refuse, so the rep
		// learns the door is taken before writing the ask rather than from the
		// 409 after it.
		Reads:                  NewContactGraphReads(pool, InstallationDB(pool)),
		companyRollupHandlers:  companyRollupHandlers{pool: pool, now: time.Now},
		companyOfferedHandlers: companyOfferedHandlers{store: newContactsStore(InstallationDB(pool))},
		receiptHandlers: receiptHandlers{
			contacts: newContactsStore(InstallationDB(pool)), pool: pool, now: time.Now,
		},
		access: NewRecordAccessReads(pool),
		// The schema-change pool is boot-optional; nil
		// here means Create/SetOptions stay their generated 501 until the
		// api role's WithSchemaPool rebuilds this over the real pool.
		customfieldsHandlers: customfields.NewHandlers(pool, nil),
		module:               knowledge.NewHandlers(InstallationDB(pool)).WithUploadLimit(limits.KnowledgeDocument),
		// Plain time.Now, not UTC: the store bounds "today" at midnight in the
		// clock's location, so a UTC clock names the wrong day near midnight.
		aiActivityHandlers: aiactivity.NewHandlers(aiactivity.NewStore(InstallationDB(pool)), time.Now),
		noticesHandlers:    notices.NewHandlers(notices.NewStore(InstallationDB(pool)), coachdeal.Reach(newTeammatesSeam(pool), pool, deals.NewStore(InstallationDB(pool), DealsInstallation()))),
		assignmentHandlers: assignments.NewHandlers(assignments.NewStore(InstallationDB(pool))),
		// One clock, passed to both halves: the store stamps when each move
		// happened and the transport works out when an unanswered ask goes
		// stale, so two clocks here would let an ask be born already due.
		introductionHandlers: introductions.NewHandlers(introStore, time.Now),
		// The accept-write needs no option to wire: it resolves the reading a
		// human was already shown (RD-AC-N-5) rather than producing one, so it
		// works wherever the readings do. An attachment that has never been read
		// simply has no grounded field to accept, and the accept says so.
		accept: NewExtractionAccept(pool),
		file:   NewChatCaptureFile(pool, nil),
		// A review joins two modules' halves, so the seam is constructed here
		// rather than either module owning the other.
		reviews:    NewOutcomeReviews(pool),
		activities: activities.NewStore(InstallationDB(pool)),
		// Outbound webhooks (E10/S-E10.6): the read surface works
		// unconditionally; create/rotate/replay need a deployment signing
		// key, wired by WithWebhookSigningKey (the api role sources it from
		// the environment). Without it those paths answer an honest 503.
		webhooksHandlers: newWebhookHandlers(pool, nil, log),
		// Website forms: browser forms work everywhere; a signed sender needs
		// the secret store WithKeyvault binds.
		webFormsHandlers: newWebFormHandlers(pool, log),
		log:              log,
		dealsStore:       deals.NewStore(InstallationDB(pool), DealsInstallation()),
		// Fail-closed until WithAgentVolume rebinds it. A role serving the agent surface
		// with no Redis cannot tell whether an agent passed its ceilings, so it says yes.
		volumeMeter: agentvolume.New(nil, agentvolume.Limits{}, agentvolume.DefaultWindow),
	}
	// After the literal, because the decision path takes the SAME meter pointer
	// the gate and the registry take: a step-up refused against one counter and
	// released into another would read, from the human's side, as an approval
	// that did nothing.
	srv.approvalsHandlers, srv.siteLeadNotices = approvalsHandlersWithEffects(pool, connectionReleaser{meter: srv.volumeMeter, pool: pool}, log, srv.queues)
	srv.wireSurfaces(pool, log)
	// toolRegistry backs ListAgentTools AND the MCP tool transport.
	//
	// The tool registry is NOT built here: newServer returns by value and New
	// applies the options to its own copy, so a registry built on this one
	// would hold a Server that WithScrape and WithDeepRead never reach — an
	// enrich tool answering "not configured" while its REST twin works. New
	// builds it after the option loop, where the Server is the one served.
	return srv
}

var _ crmcontracts.ServerInterface = Server{}
