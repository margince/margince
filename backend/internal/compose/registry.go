// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The governed MCP tool surface, assembled: the agents registry over the
// composite datasource provider, with the approvals engine injected as
// the staging/redemption dependency — composed here so agents never
// imports a sibling module (ADR-0054 §9).

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/analyticsquery"
	"github.com/margince/margince/backend/internal/compose/assurancetools"
	"github.com/margince/margince/backend/internal/compose/capturehealth"
	"github.com/margince/margince/backend/internal/compose/dealclosetasks"
	"github.com/margince/margince/backend/internal/compose/loopfault"
	"github.com/margince/margince/backend/internal/compose/partnersteps"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/corefeatures"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// NewRegistry wires the full 🟢/🟡 tool set over the composite provider.
// The admission gate re-derives authority through the shared/ports/authz
// seam, which identity implements — injected here so platform/auth never
// imports a module (ADR-0054 §5).
func NewRegistry(pool *pgxpool.Pool, send SendPath) *agents.Registry {
	return NewRegistryFor(InstallationDB(pool), send)
}

// NewRegistryFor is NewRegistry over a handle whose workspace is already
// decided. A server resolves the installation's singleton, which is what
// NewRegistry does for it. A harness that has seeded no company row names the
// id it means instead. The wiring and the gate are the same.
func NewRegistryFor(db *database.DB, send SendPath) *agents.Registry {
	// The gate resolves seats through identity, and identity binds the same
	// handle: a registry built for a named workspace must not admit through a
	// service that resolves a different one.
	return registryWithGate(db, auth.NewGate(identityServiceFor(db)), nil, send, companyEnricher{}, nil, nil, nil,
		meetingBriefReader(newMeetingBriefService(db)), slog.Default(), registryFeatures{})
}

// registryFeatures are what a server role adds to the tool surface. firstDrafts
// is a pointer to the server's own engines, so options binding a model lane
// after the registry is built still reach draft_email. served is the Server
// whose object store the document tools write to; without one they store nothing.
type registryFeatures struct {
	readFailure  loopfault.Failure
	lists        bool
	coreFeatures corefeatures.Availability
	firstDrafts  *firstMessageEngines
	served       *Server
	// reclaim deletes a retired offer rendering where no Server holds the store.
	reclaim deals.RetiredRendering
	// extensions is the composition whose units' tools join the surface.
	extensions *Extensions
	// queues is what a released approval's stores enqueue through.
	queues *storeQueues
}

func registryWithDraftBrain(pool *pgxpool.Pool, brain completer, send SendPath, features registryFeatures) *agents.Registry {
	db := InstallationDB(pool)
	brief := meetingBriefReader(newMeetingBriefService(db))
	if brain == nil {
		return registryWithGate(db, auth.NewGate(IdentityService(pool)), nil, send, companyEnricher{}, nil, nil, nil, brief, slog.Default(), features)
	}
	return registryWithGate(db, auth.NewGate(IdentityService(pool)), newReplyDrafter(pool, brain, nil, bookingLinkAt(pool, SendOrigin{PublicBaseURL: send.PublicBaseURL, Environment: send.Environment}, send.Calendar, nil)), send, companyEnricher{}, nil, nil, nil, brief, slog.Default(), features)
}

// registryWithGate composes the tool surface. The volume charger is an option,
// because only the API server has a meter. It is the one role that serves agent
// principals through the MCP and REST doors. The workflow paths run as the human
// or the system that started them. The Surface-B runner acts on a passport and
// is not metered; a scheduled run is held to its step budget and tool allowlist.
//
// embedder is the RETRIEVAL embed lane, and it is a parameter rather than a
// construction detail because it is the composition root's to choose: a role
// with no model path has none. A nil lane is still legal — a role with no
// model path has none, and the offline fake binds no embeddings model — and
// every path that can lose the vector lane says so on the wire rather than
// serving a lexically-ranked page under a semantic label.
func registryWithGate(db *database.DB, gate *auth.Gate, drafter activities.EmailDrafter, send SendPath, enricher agents.CompanyEnricher, embedder search.Embedder, transcriptOnLanding activities.TranscriptReadEnqueue, imports agents.Imports, meetingBrief agents.MeetingBriefReader, log *slog.Logger, features registryFeatures, opts ...agents.RegistryOption) *agents.Registry {
	log = cmp.Or(log, slog.Default())
	pool, provider := db.Pool(), providerWithTranscripts(db, transcriptOnLanding)
	provider = withServerSeams(provider, pool, features)
	// Every mutating tool shares retry claims and replay authorization on every host role.
	opts = append(opts, agents.WithCallAvailability(coreCallAvailability(features.coreFeatures)), withContractTierFloor(), agents.WithToolGate(clientCheckGate(pool, log)),
		agents.WithIdempotency(toolIdempotency(pool)), agents.WithReplayReader(provider), agents.WithRouteRetryKeys(routeRetryKeyVerbs(agentPolicies)),
		agents.WithBaseLanguage(installationLanguage(pool)),
		agents.WithSeatNamer(seatNamer(identityServiceFor(db))), agents.WithActivityListCalendar(activityListCalendar(capturehealth.Registry(db))),
		agents.WithChangeWords(agentChangeWords(db)),
		agents.WithContactCaseMerger(contactCaseMergerSeam(db)),
		agents.WithDealTaskSettler(dealclosetasks.New(activities.NewStore(db), db)),
		agents.WithRecordSidecars(recordSidecars(db)), agents.WithProjectHealth(ProjectsStoreOver(db).CurrentHealth), agents.WithReadRecordFailure(features.readFailure))
	// Approval decisions need the same registered effects as the HTTP path.
	approvalsSvc := decidingApprovalsService(pool, send, log, features.queues)
	registry := agents.NewRegistry(approvalsAdapter{svc: approvalsSvc}, gate, opts...)
	agents.RegisterCoreTools(registry, provider, provider, provider, newConsumerMailSeam(db),
		openDuplicatesFor(pool), tagOfferSeam(db))
	agents.RegisterListTool(registry, provider, provider)
	agents.RegisterRecordPartsTool(registry, recordParts{offers: provider, RecordParts: contacts.NewRecordParts(db)})
	views := coreReadViews(features.coreFeatures)
	agents.RegisterReadViewTool(registry, views, readViewThrough(viewDoorOf(features.served)))
	agents.RegisterReadViewsTool(registry, agents.NewReadViewsResource(views))
	agents.RegisterRouteVerbs(registry, declaredRouteVerbs(agentPolicies), routeThrough(viewDoorOf(features.served)))
	relinker, disqualifier, demoter, advancer := lifecycleSeams(pool)
	agents.RegisterLifecycleTools(registry, provider, relinker, disqualifier, demoter, advancer, partnerSetUpAdapter{store: newContactsStore(db).WithPartnerNextSteps(partnersteps.New(activities.NewStore(db)))})
	agents.RegisterBulkTool(registry, bulkChangeSeam{engine: newBulkEngine(db, gate).withListsIf(features.lists)})
	agents.RegisterEnrichTool(registry, provider, enricher)
	agents.RegisterPipelineTool(registry, pipelineLister(pool))
	agents.RegisterApprovalTools(registry, approvalQueue(approvalsSvc, newContactsStore(db)))
	agents.RegisterReportTool(registry, reportToolRunner(newReportEngine(pool)), reportToolCatalog(features.coreFeatures), reportPlanVocabulary())
	agents.RegisterReportVocabularyTool(registry, agents.NewReportVocabularyResource(reportToolCatalog(features.coreFeatures)))
	agents.RegisterReportingTool(registry, reportingReader(pool))
	agents.RegisterReportDraftTool(registry, reportDrafter(pool))
	agents.RegisterAnalyticsReportTool(registry, analyticsReportComposer(pool, analyticsquery.DefaultFloor))
	// The UI and tools share calculation engines and current-reader disclosure rules.
	agents.RegisterAnalyticsQueryTool(registry, analyticsQueryToolRunner(InstallationDB(pool)))
	agents.RegisterAnalyticsVocabularyTool(registry, analyticsVocabularyReader{db: db})
	agents.RegisterRecordFieldsTool(registry, agents.RecordFieldsResource{})
	agents.RegisterReportBlocksTool(registry, agents.NewReportBlocksResource(reportBlockGrammar()))
	agents.RegisterForecastTool(registry, forecastToolReader(pool))
	agents.RegisterMovementTool(registry, movementToolReader(pool))
	agents.RegisterAssuranceTool(registry, assurancetools.RunReader(assuranceRun(pool)))
	agents.RegisterInputChecksTool(registry, assurancetools.InputChecksReader(assurance.NewStore(InstallationDB(pool)), AssuranceExceptionsIn))
	agents.RegisterCoverageTool(registry, assurancetools.CoverageReader(assurance.NewStore(InstallationDB(pool))))
	// Search references are read back through the governed provider before disclosure.
	agents.RegisterQueryTool(registry, provider,
		queryRunner(pool, embedder))
	agents.RegisterVocabularyTool(registry, search.NewQuerySchemaResource(queryVocabulary(pool)))
	agents.RegisterBriefTool(registry, briefReader(pool))
	agents.RegisterAnnotateBriefTool(registry, briefAnnotator(pool))
	searchRetriever, retriever := registryRetrievers(pool, embedder)
	// One engine ranks search_records and resolves an intent tool's record_name.
	recordSearch := recordSearchSeam(pool)
	agents.RegisterIntentTools(registry, retriever, meetingBrief, recordSearch, provider, meetingReadiness{store: activities.NewStore(db)})
	agents.RegisterChannelProviderTools(registry, channelProviderDirectory{composed: features.extensions})
	agents.RegisterContextSearchTool(registry, provider, retriever)
	agents.RegisterRecordSearchTool(registry, provider, recordSearch)
	agents.RegisterReportEvidenceTool(registry, provider, reportEvidenceSeam{
		db: InstallationDB(pool), floor: analyticsquery.DefaultFloor,
		ranker: searchRetriever, classifier: searchRetriever,
	}.SearchReportEvidence)
	agents.RegisterResolveTool(registry, provider, entityResolver(pool))
	agents.RegisterWhoamiTool(registry, actingIdentity(pool))
	agents.RegisterColleaguesTool(registry, colleagueLister(pool))
	agents.RegisterMemberTools(registry, newMemberManager(db))
	agents.RegisterTagTools(registry, tagSeamFor(db))
	agents.RegisterDuplicateTools(registry, duplicateQueueSeam(db))
	agents.RegisterListTools(registry, newListSeam(pool, features.lists))
	agents.RegisterImportTools(registry, importsOr(imports, db))
	agents.RegisterDocumentTools(registry, documentSeam{srv: features.served, db: db})
	agents.RegisterSlippingTools(registry, slippingLister(pool), followUpDrafter(provider), deals.StalledThresholdDays, runner.SweepQuietDays)
	agents.RegisterCommitmentTool(registry, commitmentLister(pool))
	agents.RegisterHandoffTool(registry, handoffReader(pool))
	agents.RegisterProject360Tool(registry, project360Reader(pool), activities.WriterSide)
	agents.RegisterNetworkTools(registry, whoKnowsLister(pool, newContactsStore(InstallationDB(pool))), coverageReader(pool, newContactsStore(InstallationDB(pool))),
		introPathLister(pool),
		atRiskLister(pool, newContactsStore(InstallationDB(pool))))
	comms := newCommsAdapter(pool, features.extensions, drafter, send)
	comms.firstDrafts = features.firstDrafts
	agents.RegisterCommsTools(registry, comms, provider)
	agents.RegisterMeetingInvitationTool(registry, newCommsAdapter(pool, features.extensions, drafter, send), provider)
	agents.RegisterClientCheckTool(registry, log)
	agents.RegisterRouters(registry)
	registerComposedTools(registry, features.extensions)
	return registry
}

// reportToolRunner adapts the engine to the tool seam: decode the
// plan arguments, run, re-encode the contract-shaped result.
func reportToolRunner(engine *reportEngine) agents.ReportRunner {
	return func(ctx context.Context, report string, planArgs json.RawMessage) (json.RawMessage, error) {
		var req reportRequest
		if len(planArgs) > 0 {
			// STRICT: a plan argument this engine does not serve is refused by
			// name, not dropped. A lenient decode would answer a request for
			// something this engine cannot do — a historical snapshot, say —
			// with current state and no warning, and a silent wrong answer is
			// worse than a refusal because nothing tells the caller to look
			// again.
			// The unserved key is named BEFORE the shape refusal. The strict
			// decode alone answers "a plan argument is not the shape this tool
			// takes" and then describes the arguments the caller did not send,
			// so a caller who sent one unserved key is told to re-check shapes
			// that were never wrong, and can loop on it. Which key is unserved
			// is a question this package answers exactly.
			if unserved := unservedPlanArguments(planArgs); len(unserved) > 0 {
				return nil, httperr.Validation("arguments", "malformed_json",
					"this tool does not take "+strings.Join(unserved, ", ")+
						"; its plan arguments are `"+slotFilters+"`, `"+slotGroupBy+"` and `"+slotAggregates+"`")
			}
			if err := strictDecodeReportPlan(planArgs, &req); err != nil {
				// Server-authored. The REST twin forwards the decoder's own text
				// under the field `body`, which is wrong here twice over: this tool
				// has no `body` argument, and the Go decoder names internal types
				// (`compose.reportRequest`) an agent can neither read nor act on.
				//
				// The field is `arguments` — what the MCP surface actually calls the
				// object the caller supplied — because the decoder cannot say WHICH
				// of the three plan arguments is misshapen, and naming one would
				// point at an argument that may well be correct. The message carries
				// all three shapes, which is the part a caller acts on.
				return nil, httperr.Validation("arguments", "malformed_json",
					"a plan argument is not the shape this tool takes: `filters` is an object, "+
						"`group_by` an array of strings, `aggregates` an array of {fn, field, as} objects")
			}
		}
		outcome, err := engine.Run(ctx, report, req)
		if err != nil {
			return nil, err
		}
		result := map[string]any{
			"report":  outcome.Report,
			"plan":    outcome.Plan,
			"columns": outcome.Columns,
			// Never null: every other list-shaped answer on this surface
			// normalizes, because a model reads null as "unknown" where an
			// empty array says "none matched". reportOutcome.Rows guarantees
			// it, so this is the shape both transports already agree on.
			"rows":         outcome.Rows,
			"total_rows":   outcome.TotalRows,
			"generated_at": outcome.GeneratedAt,
			// The frame, same as the HTTP envelope carries. A number without
			// the zone that cut its days and the month its year opens is not
			// placeable, and a model reading it will place it wrongly rather
			// than ask.
			"as_of":                   outcome.GeneratedAt,
			"timezone":                outcome.Timezone,
			"base_currency":           outcome.BaseCurrency,
			"fiscal_year_start_month": outcome.FiscalYearStartMonth,
		}
		// A field mask shrank this run's row set: say so, exactly like the
		// HTTP envelope does — a reduced total with no signal is the
		// ambiguity the field exists to prevent, and a model acts on it.
		if outcome.ExcludedByPermission != nil {
			result["excluded_by_permission"] = *outcome.ExcludedByPermission
		}
		// The owner narrowing too: a model reading a per-rep breakdown with no
		// signal would report it as every rep's.
		if outcome.PopulationNarrowed != "" {
			result["population_narrowed"] = outcome.PopulationNarrowed
		}
		return json.Marshal(result)
	}
}

// decidingApprovalsService adds send-dependent releases to tool decisions.
// Its logger retains failures that happen after a decision commits.
func decidingApprovalsService(pool *pgxpool.Pool, send SendPath, log *slog.Logger, queues *storeQueues) *approvals.Service {
	svc := approvalsServiceTelling(pool, &siteLeadNoticeLane{}, queues)
	registerLateApprovalEffects(svc, pool, send)
	if log != nil {
		svc = svc.WithLogger(log)
	}
	return svc
}

// providerWithTranscripts is the provider over db, starting a transcript read
// when one lands if the role wired a reader for it.
func providerWithTranscripts(db *database.DB, onLanding activities.TranscriptReadEnqueue) *Provider {
	provider := NewProviderFor(db)
	if onLanding != nil {
		provider = provider.WithTranscriptEnqueue(onLanding)
	}
	return provider
}

func registryRetrievers(pool *pgxpool.Pool, embedder search.Embedder) (*search.Retriever, riskAwareRetriever) {
	retriever := search.NewRetriever(search.NewStore(InstallationDB(pool)), embedder)
	return retriever, riskAwareRetriever{pool: pool, inner: retriever}
}
