// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The HTTP mux assembly: contractAPI builds the generated /v1 surface with
// its admission/idempotency/overlay-guard middleware stack, and
// operationalMux mounts that surface next to the operational edges (health
// probes, metrics, the anonymous public paths, the gated remote MCP
// connector, and the provider push webhooks). server.go owns the Server
// inventory and its wiring options; this file owns how those handlers
// become one mux — including the one client-IP rule every throttled edge
// mounted here keys on.

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/readerlocale"
	"github.com/margince/margince/backend/internal/compose/requesttask"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/deployconfig"
	"github.com/margince/margince/backend/internal/platform/events"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// contractAPI builds the generated contract router with the ADR-0055
// admission layer and idempotency wrapped around it (outermost last — see the
// wrap-order note inline).
func contractAPI(srv Server, pool *pgxpool.Pool, identitySvc *identity.Service) *chi.Mux {
	// The SAME meter the tool registry charges: this door refuses on the bound
	// the other door pays into, so a Passport cannot spend its window on one
	// and keep reading on the other.
	gate := auth.NewGate(identitySvc, auth.WithVolumeMeter(srv.volumeMeter))
	// This registry admits REST calls; it never INVOKES a tool — a REST enrich
	// runs scrapeHandlers, not the tool — so the enricher here supplies only the
	// spec's cap and tier, and the ZERO value supplies those. Deliberately not
	// the address of this by-value parameter: that would be a second reference
	// to a pre-option copy, the exact shape the wrap-order note below warns
	// about, and it would read as if something ran through it. The MCP
	// transport invokes tools through srv.toolRegistry, which holds the live
	// server.
	//
	// It DOES carry the volume budget charger, even though it invokes nothing: the two
	// charge points agentGate calls (ChargeAdmittedCall, ChargeEffect) hang off
	// this registry, so a registry built without one would refuse REST calls on
	// a counter it then never paid — the exact half-a-control this change exists
	// to remove.
	registry := registryWithGate(InstallationDB(pool), gate, srv.replyDrafter, srv.send,
		companyEnricher{}, srv.retrievalEmbedder, nil, importsFor(&srv),
		meetingBriefReader(srv.meetingBriefSvc), srv.log, registryFeatures{coreFeatures: srv.coreFeatures, lists: srv.listsEnabled, extensions: srv.extensions, queues: srv.queues},
		agents.WithVolumeCharger(srv.volumeMeter))
	// The ADR-0055 admission layer and the MCP tool surface share one
	// provider seam: agentGate's StageResolver reads exactly what the MCP
	// registry's tools read.
	provider := NewProvider(pool)
	staging := approvalsAdapter{svc: NewApprovalsService(InstallationDB(pool))}
	// Wrap order: the generated router applies the slice left-to-right
	// around the handler, so the LAST entry is outermost — idempotency
	// must sit outside the agent gate so a staged-approval refusal is
	// never recorded as "the" response for a key (the approved retry is
	// the same request under the same key).
	return contractRouter(srv,
		agentGate(registry, srv.extensions, staging, provider, provider, importsFor(&srv), tagSeam(pool), leadDisqualifier{store: newContactsStore(InstallationDB(pool))}, sendStore(pool, srv.send), gate),
		idempotency(pool, replayProbes(staging.svc, contracts.NewStore(InstallationDB(pool), ContractFreezeRate(pool), ContractTimezone()), dealrooms.NewStore(InstallationDB(pool)), deals.NewStore(InstallationDB(pool), DealsInstallation()), srv.reportMetrics, InstallationDB(pool)), chainReplayRestores(schedulingReplayRestore(sendStore(pool, srv.send)), handoverReplayRestore(newAttentionNames(InstallationDB(pool))))),
		// Outermost, so the measurement covers the admission gate and the
		// idempotency replay: a refusal that cost a database read is a slow
		// answer worth seeing. The wrapper applies it after chi has matched,
		// which is what lets chiRoutePattern answer.
		coreFeatureGate(srv.coreFeatures),
		srv.httpMetrics.Measure(chiRoutePattern),
		httpserver.NoteRoute(chiRoutePattern),
	)
}

// chiRoutePattern reads the route TEMPLATE chi matched -- `/v1/deals/{dealId}`,
// never `/v1/deals/9f3c…`. That distinction is the whole reason this function
// exists rather than r.URL.Path being passed: the path carries ids, and a label
// carrying ids grows a series per record for the life of the process.
//
// The generated server applies its Middlewares as OPERATION middleware, after
// the match, so RouteContext is populated by the time this runs. An empty
// answer means chi matched nothing, and HTTPMetrics folds that into one bucket
// rather than substituting the path.
func chiRoutePattern(r *http.Request) string {
	rc := chi.RouteContext(r.Context())
	if rc == nil {
		return ""
	}
	return rc.RoutePattern()
}

// replayProbes wires the module-owned visibility rules the replay gate borrows
// (API-CC-8). Named rather than inline so a test can assert it covers every
// moduleProbe replayableOperations names: an unwired key fails closed, which
// retires the replay promise for that route silently instead of loudly.
func replayProbes(
	approvalsSvc *approvals.Service, contractsStore *contracts.Store, dealRoomsStore *dealrooms.Store,
	dealsStore *deals.Store, reports *reporting.Service, db *database.DB,
) map[string]replayProbe {
	return map[string]replayProbe{
		// A Deal Room's visibility is its parent deal's, which only its own
		// store evaluates — the generic row-scope helper refuses a table with
		// no owner column.
		probeDealRoom: func(ctx context.Context, id ids.UUID) error {
			_, err := dealRoomsStore.GetRoom(ctx, ids.From[ids.DealRoomKind](id))
			return err
		},
		// A contract's visibility is inherited from its deal or company,
		// which only its own store can evaluate — the generic row-scope helper
		// refuses a table with no owner column.
		probeContract: func(ctx context.Context, id ids.UUID) error {
			_, err := contractsStore.GetContract(ctx, ids.From[ids.ContractKind](id))
			return err
		},
		// A replay of an approval decision is a read of that approval, so it
		// clears the same visibility rule the inbox does, not a copy of it.
		probeApproval: func(ctx context.Context, id ids.UUID) error {
			_, err := approvalsSvc.Get(ctx, ids.From[ids.ApprovalKind](id))
			return err
		},
		// A bulk answer names the records it left alone; replaying it is a read
		// of every one of them.
		probeBulkBatch: func(ctx context.Context, id ids.UUID) error {
			return bulkBatchStillSeen(ctx, db, id)
		},
		// A suggestion is visible only to a reader who may see every piece of
		// its evidence; the deals store holds that rule.
		probeDealSuggestion: func(ctx context.Context, id ids.UUID) error {
			_, err := dealsStore.GetSuggestion(ctx, id)
			return err
		},
		// A plan answer carries the seller's draft and history, which the
		// reporting module alone decides who may read.
		probeSalesGoalPlan: func(ctx context.Context, owner ids.UUID) error {
			return reports.GoalPlanVisible(ctx, owner)
		},
	}
}

// operationalMux mounts the contract surface next to the operational
// edges: health probes, metrics, the anonymous public paths, and — when the
// deployment declares it — the remote MCP connector.
func operationalMux(srv Server, pool *pgxpool.Pool, log *slog.Logger, identitySvc *identity.Service, api http.Handler) *http.ServeMux {
	// The identity handler set is read off the assembled Server, never taken
	// as a separate parameter: identity.Handlers is a value type whose With*
	// options return a copy, so a second reference to the pre-option set
	// would serve the AS and the discovery documents from stale config while
	// /v1 served the configured one — silently, since both compile.
	authH := srv.authHandlers
	// The session middleware (authH.Middleware) fronts BOTH /v1 and the
	// /oauth/ authorization server; the health probes and discovery
	// documents are unauthenticated by design, and the provider push
	// webhooks verify themselves. /metrics sits beside them: an endpoint whose
	// job is to be scraped is served to whatever reaches the port, and
	// gateMetrics tightens it to a bearer credential for the deployment that
	// configures one.
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", httpserver.Healthz)
	mux.HandleFunc("/readyz", httpserver.Readyz(srv.aiStateOrDefault, srv.readyzEmbedState(), srv.readinessChecks(pool.Ping,
		func(ctx context.Context) error { return AssertRuntimeRole(ctx, pool) }, SchemaAtHead(pool, srv.extensions))...))
	// The claim surface, beside the probes rather than under /v1: the session
	// middleware fronting /v1 resolves the singleton company first and
	// answers 503 when there is none, so an endpoint that exists to run when no
	// company exists cannot live behind it. See handlers_setup.go.
	setupLimit := newSetupLimiter()
	mux.HandleFunc("GET /setup/status", setupStatus(identitySvc, setupLimit))
	mux.HandleFunc("POST /setup/claim", setupClaim(identitySvc, pool, srv.bootstrapSeeds, setupLimit, log))
	mux.HandleFunc("/metrics", gateMetrics(srv.metricsToken, srv.metricsOpen, httpserver.Metrics(httpserver.MetricsInput{
		Pool:      pool,
		Backlog:   func(ctx context.Context) (int64, error) { return events.OutboxBacklog(ctx, pool) },
		Published: events.PublishedTotal,
		Extra:     srv.writeMetricsSections,
		JobStats: fleetSections(
			dataTaskMetricsSection(pool),
			jobMetricsSection(srv.extensions.declaredJobs(), func(ctx context.Context) (jobs.Snapshot, error) { return jobs.Stats(ctx, pool) }),
			backfillFleetSection(backfillFleetReader(pool)),
			threadBacklogSection(threadBacklogReader(pool)),
			holderReviewSection(pool),
			personalReviewSection(pool),
			notRightSection(pool),
		),
	})))
	// The anonymous public edges sit between the session middleware (which
	// lets /v1/public/ through without session or workspace) and the
	// router: each resolves its own token/slug → tenant, throttles, and
	// binds a confined system principal. The preference edge wraps the
	// booking edge — each passes a non-matching path straight through.
	// The composed extension routes sit INSIDE this chain, wrapping the
	// generated router: an extension operation is an authenticated,
	// workspace-scoped call like any other /v1 route, and mounting it on the
	// operational mux instead would win the longest-pattern match against
	// "/v1/" and serve without a session. See extensionEdge.
	publicEdge := publicInstrument(srv.extensions.Units(), newPublicInstrumentLimiter())(
		publicForms(srv.webFormsHandlers)(
			publicConfirm(newPublicConfirmLimiters())(
				publicPreferences(consent.NewStore(InstallationDB(pool)).
					WithRequestTasks(requesttask.Writer{Tasks: activities.NewStore(InstallationDB(pool)), Rbac: srv.extensions.RbacObjects()}), newPublicPreferenceLimiters())(
					publicBooking(activities.NewStore(InstallationDB(pool)), IdentityService(pool), newPublicBookingLimiters(), srv)(
						publicDealRoom(dealrooms.NewStore(InstallationDB(pool)), newPublicDealRoomLimiters(), httpserver.ConfiguredOrigin(srv.send.PublicBaseURL))(
							extensionEdge(srv, log)(api),
						),
					),
				),
			),
		),
	)

	// Which public routes carry a credential in the path — and so must not
	// have it written to any log — is stated once in
	// shared/kernel/capabilitypath, not named at each mount. The booking
	// page's slug is on that list because it is the only admission check on a
	// route that writes.
	// boundByResponseDeadline sits outside the chain: a write deadline must be
	// set before anything writes. The access recorder passes it on via Unwrap.
	if srv.routesForTest != nil {
		publicEdge = srv.routesForTest(publicEdge)
	}
	mux.Handle("/v1/", boundByResponseDeadline(
		privateUnlessStated(publicRecordPreviews(srv, identitySvc)(authH.Middleware(readerlocale.Middleware(pool)(publicEdge))))))
	// The remote MCP connector, mounted as ONE group behind the deployment
	// gate: the A2 transport, the A2 authorization server (ADR-0013) and
	// both discovery documents. They belong together because RFC 9728
	// discovery is a chain rooted at the resource server's 401 — a client
	// that reaches /mcp must reach the metadata and the token endpoint on
	// this same origin — and because gating only the transport would leave
	// unauthenticated client registration and a passport-minting token
	// endpoint live with no way to switch them off. A nil handler IS the
	// gate signal: with the connector off none of these routes is
	// registered, so the mux's own 404 answers all of them identically and
	// nothing tells a prober which gate is closed.
	// One set of limiters serves the transport and the authorization server.
	// They are one surface, so a second set would split its ceilings.
	mcpLimits := newMCPLimiters()
	if mcp := srv.mcpHandler(pool, identitySvc, log, mcpLimits); mcp != nil {
		mux.Handle("/mcp", httpserver.Correlate(httpserver.AccessLog(log, mcpEdge(mcp, mcpLimits, srv.mcpAllowedOrigin))))
		// The AS endpoints live outside the generated resource surface but
		// behind the same workspace and session middleware (whose one exemption
		// is the consent GET — a human arriving without a session gets a screen
		// they can sign in on, not a JSON 401; the consent DECISION still demands
		// one); the discovery documents are static. The limits wrap that
		// middleware rather than sitting inside it, so a refused request costs no
		// session read.
		mux.Handle("/oauth/", httpserver.Correlate(httpserver.AccessLog(log, oauthEdge(authH.Middleware(authH.OAuthRouter()), mcpLimits))))
		mux.HandleFunc("/.well-known/oauth-authorization-server", authH.OAuthServerMetadata)
		mux.HandleFunc("/.well-known/oauth-protected-resource", authH.ProtectedResourceMetadata)
		// Claude probes the path-suffixed form FIRST when a 401 carries no
		// resource_metadata pointer, so serve it too rather than relying on
		// the pointer alone.
		mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", authH.ProtectedResourceMetadata)
	}
	mountProviderPushWebhooks(mux, srv, log)
	mountInbound(mux, srv.extensions, identitySvc, log)
	mountSecurityTxt(mux, srv.securityTxt)
	return mux
}

// mountInbound mounts the composed units' session-less edges beside the
// provider push receivers — the same posture and the same reason: the caller is
// nobody this installation authenticated, and the verification lives inside.
//
// It sits on the operational mux rather than under /v1/ deliberately. ServeMux
// prefers the longest match, so a /v1/ext/ registration here would win over the
// /v1/ entry that carries the session middleware, and the extension REST surface
// would quietly stop requiring a session. This is a different prefix, not a
// relocation of that one.
func mountInbound(mux *http.ServeMux, composed *Extensions, identitySvc *identity.Service, log *slog.Logger) {
	exts := composed.Units()
	if len(exts) == 0 || identitySvc == nil {
		return
	}
	routes := MountInboundEndpoints(mux, exts, identitySvc.InstallationWorkspace, composed.binding(), log)
	if len(routes) == 0 {
		return
	}
	// Named, not counted. Every other route in this product is reached by
	// somebody the installation authenticated; these are reached by a party
	// holding a URL and a secret, so an operator reading a boot log should see
	// exactly which paths those are.
	patterns := make([]string, 0, len(routes))
	for _, route := range routes {
		patterns = append(patterns, route.Pattern)
	}
	log.Info("composed extension inbound edges mounted", "patterns", strings.Join(patterns, " "))
}

// mountProviderPushWebhooks mounts the provider push receivers:
// unauthenticated by nature (the provider is the caller), each verified by
// its own mechanism inside the handler; mounted only when configured — the
// route is absent otherwise.
func mountProviderPushWebhooks(mux *http.ServeMux, srv Server, log *slog.Logger) {
	if srv.gmailPush != nil {
		mux.Handle("/webhooks/gmail", httpserver.Correlate(httpserver.AccessLog(log, srv.gmailPush)))
	}
	if srv.graphPush != nil {
		mux.Handle("/webhooks/graph", httpserver.Correlate(httpserver.AccessLog(log, srv.graphPush)))
	}
}

// gateMetrics serves the metrics exposition to a scrape presenting the
// configured bearer credential, to anyone when the deployment explicitly opened
// it, and to nobody otherwise.
//
// CLOSED IS THE DEFAULT. This listener is the one /v1 is served on, which is
// the one an ingress routes to the internet, and the exposition is fleet-wide:
// every route pattern the api serves, pool and outbox gauges, job-runtime
// telemetry labelled by workspace id, the declared-catalogue info metric. A
// default that served it openly made every installation that forgot a setting
// disclose all of that to whoever reached the port, which is the ordinary
// deployment rather than the careless one.
//
// Two settings open it, and they answer different deployments:
//
//   - --metrics-token: a scraper that can carry a credential presents it as a
//     bearer. Checked in constant time, the same comparison the connector-state
//     CSRF nonce uses (connectors_csrf.go), so a scrape's authorization header
//     cannot be timed byte-by-byte against the configured value, and read
//     through httpserver.BearerToken — the one reading of an Authorization
//     header this process uses — rather than a second parse that could drift.
//   - --metrics-access=open: a Prometheus that discovers its targets by
//     annotation reads a target's address and path off the Kubernetes API and
//     has nowhere to carry a credential. Where the port is already contained —
//     a private listener, a NetworkPolicy, an ingress that does not route
//     /metrics — the operator says so explicitly, and cmd/api logs the open
//     posture at boot. That is cmd/worker's posture behind --observe-addr,
//     which is a listener nothing routes to by default.
//
// With neither, the refusal is the same 401 a wrong token gets. It must be an
// explicit branch rather than the comparison: an empty configured token and an
// absent header compare EQUAL in constant time, which would serve the exposition
// to every caller who presents nothing.
func gateMetrics(token string, open bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if open {
			next(w, r)
			return
		}
		presented := httpserver.BearerToken(r.Header.Get("Authorization"))
		if token == "" || subtle.ConstantTimeCompare([]byte(presented), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
			httperr.Unauthorized(w, r, "invalid or missing metrics token")
			return
		}
		next(w, r)
	}
}

// WithMetricsToken sets the shared secret /metrics requires. Called
// unconditionally at boot; an empty string configures no credential, which
// leaves the exposition refusing every scrape unless WithOpenMetrics opened it
// — see gateMetrics.
func WithMetricsToken(token string) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.metricsToken = token
	}
}

// WithTrustedProxies names the reverse proxies whose X-Forwarded-For this
// process believes when it keys a per-IP limit — see
// httpserver.ResolveClientIP. Called unconditionally at boot; the empty set
// keys every limit on the TCP peer.
func WithTrustedProxies(trusted httpserver.TrustedProxies) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.trustedProxies = trusted
	}
}

// WithOpenMetrics serves /metrics to any caller that reaches the port, for the
// deployment whose network boundary already contains it and whose scraper
// cannot carry a credential. cmd/api applies it only for an explicit
// --metrics-access=open, and refuses to boot with a token as well, because the
// two settings describe contradictory postures.
func WithOpenMetrics() Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.metricsOpen = true
	}
}

// WithBootstrapSeeds carries the deployment file's `seeds` section to the claim
// route, so an installation provisioned by claim gets the same module defaults
// as one provisioned from bootstrap_admin. Without it a claim would silently
// seed the built-in defaults while the configured path honoured the file.
func WithBootstrapSeeds(seeds deployconfig.Seeds) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.bootstrapSeeds = seeds
	}
}

// WithUploadLimits carries the deployment file's `uploads` section to every
// place one number has to be the same number (OPS-CFG-12): the chassis ceiling
// a route rides, the cap its handler parses under, and the figure the
// installation read publishes so a client can refuse an oversize file before
// sending it.
//
// All three are set from ONE value here rather than resolved separately, which
// is the only arrangement in which they cannot disagree. Without the option the
// compiled-in defaults stand — the composition is still fully bounded, it just
// was never told about a deployment file.
func WithUploadLimits(limits UploadLimits) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.uploadLimits = limits
		s.activitiesHandlers = s.activitiesHandlers.WithUploadLimit(limits.Attachment)
		s.contactsHandlers = s.contactsHandlers.WithUploadLimit(limits.LinkedInImport)
		s.knowledgeHandlers = knowledgeWithUploadLimit(s.knowledgeHandlers, limits.KnowledgeDocument)
		s.uploadLimit = limits.CSVImport
		s.maxUploadBytes = limits.Attachment
		s.maxKnowledgeDocumentBytes = limits.KnowledgeDocument
	}
}

// extensionEdge builds the composed extension router and returns it as an edge
// around the generated /v1 surface: a request matching a declared extension
// route is served by that router, and everything else falls straight through.
//
// The fall-through is a "/" pattern on the extension mux, not a lookup-then-
// dispatch: ServeMux already resolves longest-pattern-wins, so registering next
// as the catch-all makes it decide.
//
// A method mismatch on a declared route therefore answers 404, not 405, and that
// is worth stating because the obvious reading is the other one: ServeMux only
// synthesises a 405 when the path matches patterns that differ from the request
// solely by method AND nothing else matches, and the "/" catch-all here always
// matches — so a POST to a declared GET route reaches the core router and 404s
// there. This was invisible while every extension operation was a POST; now that
// the method is part of what a unit declares, it is a routine answer, and a
// client generated from the merged contract will see 404 for a verb it did not
// generate. Fixing it would mean this edge deciding for itself whether a path is
// one of ours before delegating, which is the lookup-then-dispatch the line above
// deliberately avoids.
//
// A boot with no declared operations (the vanilla tree) returns next
// unchanged — no mux, no allocation, and no route that could shadow a core one.
// A registry that is not wired yet returns next too, because a route that
// answered "no registry" would be worse than a 404: it would tell a client the
// operation exists and is broken, when what is true is that this ROLE does not
// serve it.
func extensionEdge(srv Server, log *slog.Logger) func(http.Handler) http.Handler {
	verbs := srv.extensions.Verbs()
	if len(verbs) == 0 || srv.toolRegistry == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		mux := http.NewServeMux()
		mux.Handle("/", next)
		// servedVerbs is this composition's served set, keyed by (unit, tool):
		// the verbs a unit shipped a Handle for, attributed to the unit that
		// shipped them. A declared verb outside it is mounted and answers 501
		// rather than reaching a registry that never heard of it, or worse
		// reaching another unit's handler; see MountExtensionRoutes.
		routes, err := MountExtensionRoutes(mux, verbs, srv.extensions.servedVerbs(), srv.toolRegistry.Invoke)
		if err != nil {
			// A composed set that reached here invalid means RegisterExtensions
			// accepted something this mounting cannot serve, which is a wiring
			// defect in the composition rather than a runtime condition — and
			// serving the core surface with the extension routes silently
			// missing would publish a contract nothing honours. Same posture as
			// the composition's other boot-time refusals: fail loudly.
			panic("compose: mounting the composed extension routes: " + err.Error())
		}
		implemented := 0
		for _, route := range routes {
			if route.Implemented {
				implemented++
			}
		}
		// Both counts, because their difference is the contract-only set — the
		// operations this installation publishes and answers 501 for. An
		// operator seeing a 501 in the access log should find the number here
		// rather than reading it as a fault.
		log.Info("extensions: routes mounted", "routes", len(routes), "implemented", implemented)
		return mux
	}
}
