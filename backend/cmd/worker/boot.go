// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The worker role's boot phases: the debug subcommands that need no database,
// the deployment file this role reads, the event lanes it starts before the job
// runner, and the relay it finally blocks on. main.go keeps the sequence those
// phases run in — this file holds the phases themselves.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/margince/margince/backend/internal/compose"
	ps "github.com/margince/margince/backend/internal/compose/programsettings"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/aiactivity"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/deployconfig"
	"github.com/margince/margince/backend/internal/platform/events"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/originalstore"
	"github.com/margince/margince/backend/internal/platform/providerhealthstore"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// runPreBootSubcommand answers the commands that end before the boot: the
// debug subcommands and the config check. handled is true when one ran.
func runPreBootSubcommand(ctx context.Context, args []string, stdout io.Writer) (handled bool, err error) {
	if handled, err := runDebugSubcommand(ctx, args, stdout); handled {
		return true, err
	}
	checked, err := checkWorkerConfig(workerFlags(args), config.Environ(), stdout)
	return checked || err != nil, err
}

// runDebugSubcommand dispatches the DB-less debug loops — `worker siteread …`
// (siteread.go) and `worker aitask …` (aitask.go) — and reports whether it
// handled the arguments. It runs before the worker flags, which would otherwise
// demand a DSN neither subcommand ever uses.
func runDebugSubcommand(ctx context.Context, args []string, stdout io.Writer) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	switch args[0] {
	case "siteread":
		return true, runSiteReadDebug(ctx, args[1:], stdout)
	case "aitask":
		return true, runAITaskProbe(ctx, args[1:], stdout)
	}
	return false, nil
}

// loadBootstrap reads the seeds from the same files the settings came from:
// the model binding a fresh installation is bound with. A missing file means
// none; a malformed one is a boot error.
func loadBootstrap(cfg workerConfig) (deployconfig.Bootstrap, error) {
	files := cfg.settings.Files()
	return deployconfig.LoadBootstrapFiles(files.Base, files.ConfigFile)
}

// workerModelPathSpec gathers the model-path knobs from where each is
// declared: the routing choice from the process flags, the capture posture from
// the deployment config — the same split cmd/api's modelPathSpecFrom reads, so
// the two roles cannot disagree on whether content capture is on.
func workerModelPathSpec(cfg workerConfig, bootstrap deployconfig.Bootstrap) modelPathSpec {
	return modelPathSpec{
		routingPath:     cfg.routingPath,
		fake:            cfg.fakeBrain,
		seeds:           bootstrap.Seeds,
		capturePayloads: config.Val(cfg.settings, ps.CapturePayloads),
		keys:            compose.RoutingKeys(cfg.settings),
	}
}

// openBus opens this role's bus client and moves every ceiling this process
// holds into the store its replicas count in.
//
// The two are one step because separating them has exactly one outcome and it
// is silent: a worker that reached Redis but left its ceilings in memory paces
// one mailbox at N times the rate the provider was promised, N being however
// many replicas the deployment happens to run, and both ends look correct.
// This role serves no public edge, but the send job's pacing is a ceiling all
// the same.
//
// The ceilings get a separate client. Each event lane holds a bus connection
// in a blocking read, which can leave the bus pool with none free. A ceiling
// on that pool then times out, and every Gmail call fails as unreachable.
func openBus(ctx context.Context, cfg workerConfig) (bus, coordination *redis.Client, err error) {
	bus, err = events.NewClient(ctx, cfg.redisAddr, cfg.redisPassword)
	if err != nil {
		return nil, nil, err
	}
	coordination, err = events.NewClient(ctx, cfg.redisAddr, cfg.redisPassword)
	if err != nil {
		//craft:ignore swallowed-errors best-effort close of the bus client after the coordination client failed — the open error is the one to report
		_ = bus.Close()
		return nil, nil, err
	}
	ratelimit.ShareProcess(coordination)
	ai.ShareProviderHealth(ctx, providerhealthstore.New(coordination))
	return bus, coordination, nil
}

// closeBus releases the Redis clients at shutdown, reporting a close fault
// rather than dropping it. By then there is nobody left to return it to.
func closeBus(logger *slog.Logger, clients ...*redis.Client) {
	for _, rdb := range clients {
		if err := rdb.Close(); err != nil {
			logger.Warn("closing bus client", "err", err)
		}
	}
}

// resetFlush builds the cache-drop callback for a reset announcement. The
// worker holds no Server, so its flush is exactly the caches this role built.
func resetFlush(path compose.ModelPath) func(ids.UUID) {
	return func(ws ids.UUID) {
		if path.InvalidateCache != nil {
			path.InvalidateCache(ids.From[ids.WorkspaceKind](ws))
		}
	}
}

// startEventLanes starts the lanes this role runs before the job runner exists
// and resolves what the runner then needs from them, in the order an operator
// reads at boot.
//
// IT DOES NOT OWN THEIR LIFETIME. The context that ends them and the group that
// waits for them are created by run() and passed in, already deferred, before
// this is called — so the first lane cannot start ahead of its own shutdown.
// The obligation is structural rather than remembered.
//
// It used to create both here and return them on a value the caller had to
// remember to join, which worked and could be silently undone: deleting
// `defer lanes.join()`, or hoisting the call above the pool so LIFO reversed,
// left every test in the repository passing. margince/margince#454.
//
// The value it returns is still joinable on every path including the error one,
// and that still matters — the goroutines earlier lanes started are already
// reading the bus and the pool when a later one fails. What changed is that
// nothing has to notice.
func startEventLanes(laneCtx context.Context, background *sync.WaitGroup, cfg workerConfig, pool *pgxpool.Pool, rdb *redis.Client, vault keyvault.Vault, modelPath compose.ModelPath, logger *slog.Logger, stdout io.Writer) (workerLanes, error) {
	lanes := workerLanes{background: background, ctx: laneCtx, logger: logger}

	blob, blobConfigured, err := blobstore.FromConfig(laneCtx, cfg.settings)
	if err != nil {
		return lanes, fmt.Errorf("worker: blobstore: %w", err)
	}
	if blobConfigured {
		_, _ = fmt.Fprintln(stdout, "worker storing site-read logos and erasing attachment objects (blobstore configured)")
	}
	// Before the runner lane: an offer a Surface-B run changes reclaims its
	// retired rendering from this store.
	if err := lanes.bindStores(laneCtx, cfg.settings, blob, stdout); err != nil {
		return lanes, err
	}
	// What a unit's Models and Objects reach on a job tick or a bus delivery.
	cfg.extensions.BindModels(modelPath.ExtensionTasks)
	laneCtx = originalstore.Bind(laneCtx, compose.InstallationDB(pool), blob)
	lanes.ctx = laneCtx

	if err := startRunnerLane(laneCtx, cfg, pool, rdb, vault, modelPath, &lanes, logger, stdout); err != nil {
		return lanes, err
	}
	startProjectionLanes(laneCtx, pool, rdb, modelPath, lanes.background, lanes.inserter, logger, stdout)
	startChatLinkSync(laneCtx, pool, rdb, vault, lanes.inserter, cfg.posture, lanes.background, logger, stdout)
	// Said out loud for the reason the api says it: each role reads its own
	// --config, so an unarmed worker beside an armed api is a purge whose cache
	// flush never reaches this process.
	logger.Info("data reset", "armed", cfg.allowDataReset)
	startResetLane(laneCtx, cfg.allowDataReset, rdb, modelPath, lanes.background, logger)
	logger.Info("test mailbox connector", "armed", cfg.captureConfig.AllowTestMailbox)

	// The adapter registry the provider-run lanes execute through, read from
	// the same variable cmd/api reads: the role that queues a run and the
	// role that executes it must agree about who they are calling.
	providers, providersConfigured, err := compose.ProviderRegistryFor(time.Now, cfg.settings)
	if err != nil {
		return lanes, fmt.Errorf("worker: %w", err)
	}
	if providersConfigured {
		_, _ = fmt.Fprintf(stdout, "worker executing provider enrichment runs (%s)\n", strings.Join(providers.Names(), ", "))
	}
	lanes.providers = providers
	backfillConnectorCredentials(laneCtx, pool, vault, stdout, logger)
	// Automatic enrichment on create, which needs BOTH halves the run lanes
	// need: an adapter to call and the vault that unseals its credential.
	if err := startContactDataEnrich(laneCtx, pool, rdb, providers, vault, lanes.background, logger, stdout); err != nil {
		return lanes, err
	}

	// A company appearing queues its workspace's enrich pass now; the daily
	// sweep stays the reconciler. Beside the enqueuing lanes rather than the
	// projections because a failed inserter must fail the boot.
	if err := startCompanyAutoEnrichTrigger(laneCtx, pool, rdb, lanes.background, logger, stdout); err != nil {
		return lanes, err
	}
	// The same shape for captured mail: a contact who wrote this morning has
	// their signature read now rather than tonight.
	//
	// Only where the pass it queues is REGISTERED. River discards a job whose
	// kind no worker claims — it does not hold it — and discarded is outside
	// the uniqueness states, so an installation with no enrich lane would turn
	// every inbound mail into a discarded row rather than a queue that waits.
	if modelPath.Enrich != nil {
		if err := startCaptureEnrichTrigger(laneCtx, pool, rdb, lanes.background, logger, stdout); err != nil {
			return lanes, err
		}
	}

	// Stage evidence from records that already settle something: a signed
	// contract, a meeting that took place. Ungated for the same reason the
	// vCard import below is — every claim it writes restates what a record
	// says, so no model lane is involved and gating it would delete the
	// feature in an AI-less deployment for a reason that is not its own.
	//
	// The lane it is TOLD about is the model's half: whether this installation
	// can also read what was said. Without one the trigger queues no reading,
	// because River discards a job whose kind no worker claims.
	if err := startStageEvidenceTrigger(laneCtx, pool, rdb,
		modelPath.StageEvidenceExtract != nil, lanes.background, logger, stdout); err != nil {
		return lanes, err
	}
	startDealSeats(laneCtx, pool, rdb, lanes.background, logger, stdout)
	startDealStanding(laneCtx, pool, rdb, lanes.background, logger, stdout)
	if err := startStandingLineTrigger(laneCtx, pool, rdb,
		modelPath.Summarize != nil, lanes.background, logger, stdout); err != nil {
		return lanes, err
	}

	// A card attached to that same mail, imported on arrival — and deliberately
	// NOT gated on the enrich lane, because parsing a .vcf needs no model.
	// Gating it here would delete the feature in an AI-less deployment for a
	// reason that belongs only to the pass above.
	if err := startVCardIngestTrigger(laneCtx, pool, rdb, lanes.background, logger, stdout); err != nil {
		return lanes, err
	}

	if err := startAIBudgetTrigger(laneCtx, pool, rdb, lanes.background, logger); err != nil {
		return lanes, err
	}
	if err := startMeetingDeliveryWake(laneCtx, pool, rdb, lanes.background, logger); err != nil {
		return lanes, err
	}
	announceGeocoding(cfg.geocodeBaseURL, stdout)

	if err := startWebhookLane(laneCtx, cfg, pool, rdb, &lanes, logger, stdout); err != nil {
		return lanes, err
	}
	startWorkflowLane(laneCtx, pool, rdb, modelPath, compose.SendOrigin{PublicBaseURL: cfg.publicBaseURL, Environment: cfg.posture}, lanes.background, logger, stdout)
	return lanes, nil
}

// startWorkflowLane starts the cg:workflows dispatcher. It needs nothing the job
// runner builds, so it belongs with the other event lanes rather than after it.
func startWorkflowLane(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, modelPath compose.ModelPath, origin compose.SendOrigin, background *sync.WaitGroup, logger *slog.Logger, stdout io.Writer) {
	workflows := compose.NewWorkflowEngineWithReplyDraft(compose.InstallationDB(pool), modelPath.DraftReply, origin)
	_, _ = fmt.Fprintln(stdout, "worker dispatching workflows (cg:workflows)")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:workflows", workflows.HandleEvent, logger, 0) })
}

// startResetLane subscribes this role to the reset control channel. The
// worker holds its own copies of every in-process cache, and no HTTP call
// reaches this process. The reset channel is the only path by which a reset
// performed in the api invalidates what this role cached.
//
// Unlike the lanes above, this is not an events.md consumer group: pub/sub,
// no envelope, no dedupe wrapper, no consumer group to reclaim from. It is
// also unauthenticated — the channel carries no signature, so whoever reaches
// the bus can publish — which is why the gate matters here and not only on the
// api. An installation that did not arm the reset has no announcement to wait
// for (the endpoint 404s before auth), and subscribing anyway would leave an
// unauthenticated publisher able to force cache misses on it indefinitely.
func startResetLane(ctx context.Context, allowed bool, rdb *redis.Client, modelPath compose.ModelPath, background *sync.WaitGroup, logger *slog.Logger) {
	if !allowed {
		return
	}
	flush := resetFlush(modelPath)
	background.Go(func() { events.SubscribeReset(ctx, rdb, logger, flush) })
}

// startRunnerLane builds the Surface-B runner and starts the subscriber that
// resumes its approved runs. Without a declared brain there is no runner and
// lanes.runner stays nil, which is what leaves the scheduler unregistered.
func startRunnerLane(ctx context.Context, cfg workerConfig, pool *pgxpool.Pool, rdb *redis.Client, vault keyvault.Vault, modelPath compose.ModelPath, lanes *workerLanes, logger *slog.Logger, stdout io.Writer) error {
	// The Surface-B runner is this role's sending lane, and it stages through
	// the SAME delivery machinery the api does — built before the lane so it
	// cannot be composed without one. Insert-only, like the api's: the staged
	// job is worked by this role's own River runner (startJobRunner), and
	// a lane that staged onto the runner it is itself being wired into would
	// need the runner to exist before the lanes do.
	sendInserter, err := jobs.NewInserter(pool, logger)
	if err != nil {
		return err
	}
	// Carried BEFORE the model guard below, and that placement is the point: the
	// approval-notify lane stages its mail through this same insert-only client,
	// and it runs on every worker — including one with no model configured,
	// where this function returns two lines down. Resolved past the guard, a
	// brainless worker would announce every decision on screen and mail none of
	// them, which reads exactly like an installation with no relay.
	lanes.inserter = sendInserter
	send := sendPath(cfg, compose.NewDeliveryStager(pool, sendInserter))
	if modelPath.AgentLoop == nil {
		return nil
	}
	grounding := search.NewRetriever(search.NewStore(compose.InstallationDB(pool)), modelPath.Embedder)
	// The pool and custodian back the extension tier's per-call Runtime:
	// a Surface-B run invokes governed extension tools through the runner's
	// registry, so this role serves them and must bind what they reach the
	// installation through. Bound here rather than at RegisterExtensions
	// because a declaration is inert and needs neither.
	//
	// This is NOT the role's only binding, and it is not the load-bearing one.
	// It sits behind the AgentLoop guard above, so a worker with no model
	// configured never reaches it — and that worker still runs the job lane,
	// whose extension ticks need the same handle. startJobRunner binds too, and
	// that second call is what covers the job lane; this one only shortens the
	// window for a Surface-B run that arrives before the runner is wired.
	//
	// Both pass the SAME two values, so the calls are idempotent whichever
	// order the boot reaches them in: one pool, and the boot's one vault,
	// which is already nil on a deployment that configured none.
	cfg.extensions.BindRuntime(pool, vault)
	runnerSvc := compose.NewRunnerService(pool, modelPath.AgentLoop, modelPath.DraftReply, grounding, logger, send,
		compose.WithHomeReviewer(modelPath.HomeReview), compose.WithRunnerExtensions(cfg.extensions), compose.WithRunnerLists(cfg.listsEnabled), compose.WithRunnerDisabledCoreFeatures(config.Val(cfg.settings, ps.CoreFeaturesDisabled)), compose.WithRunnerBlobstore(lanes.blob))
	_, _ = fmt.Fprintln(stdout, "worker resuming approved Surface-B runs (cg:overnight-agent)")
	lanes.runner = runnerSvc
	lanes.background.Go(func() { runResumeSubscriber(ctx, rdb, runnerSvc, logger) })
	return nil
}

// startProjectionLanes starts the lanes that maintain derived read models: the
// retrieval embeddings a declared embed lane feeds, and the two deterministic
// projections that need no model at all.
func startProjectionLanes(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, modelPath compose.ModelPath, background *sync.WaitGroup, inserter *jobs.Runner, logger *slog.Logger, stdout io.Writer) {
	if modelPath.Embedder != nil {
		gen := search.NewEmbedGen(search.NewStore(compose.InstallationDB(pool)), modelPath.Embedder)
		_, _ = fmt.Fprintln(stdout, "worker maintaining retrieval embeddings")
		// Quiet until a model is bound: an unbound embed lane refuses every event.
		embed := func(ctx context.Context, env kevents.Envelope) error {
			if !modelPath.Bound() {
				return nil
			}
			return gen.HandleEvent(ctx, env)
		}
		background.Go(func() { runSubscriber(ctx, rdb, "cg:context-graph", embed, logger, 0) })
	}
	// The interaction-edge projection (ADR-0078). Unlike embeddings it needs no
	// model, so it runs on every worker rather than only where a provider is
	// configured — a deployment without AI still answers "who on our team knows
	// this contact", which is a deterministic question about our own mail.
	edges := compose.NewGraphEdgeConsumer(pool)
	_, _ = fmt.Fprintln(stdout, "worker maintaining interaction edges")
	// Coalesced: a capture burst names the same colleagues event after event,
	// and one refold per read does their shared pairs once (graphedgebatch.go).
	background.Go(func() {
		runCoalescingSubscriber(ctx, rdb, "cg:graph-edge", edges.HandleEvent, edges.HandleBatch, logger)
	})

	// The audience-change corrector: a Limit on an already-summarised message
	// narrows the derived signals citing it and makes the thread due for a
	// re-read, so yesterday's workspace-visible summary follows today's
	// audience. Deterministic like the edge projection, so it runs everywhere.
	rescope := compose.NewAudienceRescopeGen(pool)
	_, _ = fmt.Fprintln(stdout, "worker re-scoping derived models on audience changes")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:audience-rescope", rescope.HandleEvent, logger, 0) })

	// A voice sample read from sent mail follows its mail: archived,
	// restricted, narrowed or marked confidential, the sample is emptied.
	voiceCopies := compose.NewVoiceCopyRecheckGen(pool)
	_, _ = fmt.Fprintln(stdout, "worker emptying voice samples whose mail stopped being learnable")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:voice-copy-recheck", voiceCopies.HandleEvent, logger, 0) })

	// The LinkedIn ghost matcher (ADR-0078 §8b): a ghost attaches the moment
	// its contact exists, whoever created them. Deterministic like the edge
	// projection above, so it runs on every worker.
	matcher := compose.NewLinkedInMatchGen(pool, contacts.NewStore(compose.InstallationDB(pool)), compose.IdentityService(pool), logger)
	_, _ = fmt.Fprintln(stdout, "worker matching LinkedIn connections as contacts appear")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:linkedin-match", matcher.HandleEvent, logger, 0) })

	// A contact's captured mail finds them however late they arrive: the ensure
	// links only the message it ran for, so every message captured before the
	// contact existed needs the cohort repair this consumer runs.
	dealRefiler := compose.NewDealRefileGen(pool, inserter, time.Now)
	background.Go(func() { runSubscriber(ctx, rdb, "cg:deal-refile", dealRefiler.HandleEvent, logger, 0) })
	cohort := compose.NewCohortPromoteGen(pool, contacts.NewStore(compose.InstallationDB(pool)), logger)
	_, _ = fmt.Fprintln(stdout, "worker repairing captured cohorts as contacts appear")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:cohort-promote", cohort.HandleEvent, logger, 0) })

	// Telling the seats that could decide a staged approval that it is waiting
	// on them. Deterministic like the projections above, so it runs on every
	// worker: an installation whose lane is not running has an inbox that reads
	// empty, which is indistinguishable from nobody being asked for anything.
	//
	// The inserter is how a seat who asked for that class by mail gets one: the
	// job is staged in the same transaction as the notice, so a message is never
	// staged about a line that was never written.
	notify := compose.NewApprovalNotify(pool, compose.InstallationDB(pool), inserter)
	_, _ = fmt.Fprintln(stdout, "worker telling seats when a decision is waiting on them")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:approval-notify", notify.HandleEvent, logger, 0) })

	startCommissionAccrual(ctx, pool, rdb, background, logger, stdout)
	startPartnerActivation(ctx, pool, rdb, background, logger, stdout)

	startIntroAdvance(ctx, pool, rdb, background, logger, stdout)
	startApprovalNoticeRetract(ctx, pool, rdb, background, logger, stdout)
	startScheduledSendStop(ctx, pool, rdb, background, logger, stdout)
	startNoticeCaseOpen(ctx, pool, rdb, background, logger, stdout)

	startDealRoomTimeline(ctx, pool, rdb, background, logger, stdout)
	startCommitmentSettle(ctx, pool, rdb, background, logger, stdout)
	startAssuranceFreshness(ctx, pool, rdb, background, inserter, logger, stdout)

	// What the AI is doing for one contact, projected into the table the UI
	// reads. Deterministic like the projections above, so it runs on every
	// worker: an installation whose lane is not running has a rail that is not
	// wrong so much as frozen, and a frozen rail reads as an idle one.
	//
	// The default reclaim window is right here, unlike the resume lane's: this
	// handler is one guarded upsert, so a consumer that looks slow really is
	// stuck and a peer should take the entry.
	projection := aiactivity.NewConsumer(aiactivity.NewStore(compose.InstallationDB(pool)), logger)
	_, _ = fmt.Fprintln(stdout, "worker projecting AI activity for the rail")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:ai-activity", projection.HandleEvent, logger, 0) })

	// Filling a contact from what their employer's site already published, and
	// from public search metadata when a provider is bound. Same trigger as the
	// matcher above and the same reason: matching only at write time means every
	// later arrival is a match nobody will ever make.
	startContactAutoEnrich(ctx, pool, rdb, background, logger, stdout)
}

// startWebhookLane starts the cg:webhooks delivery consumer, whose deliverer is
// also the one the River retry sweep re-attempts through — which is why it is
// built here and travels to the runner rather than being built twice. Without a
// signing key neither lane exists and lanes.deliverer stays nil.
func startWebhookLane(ctx context.Context, cfg workerConfig, pool *pgxpool.Pool, rdb *redis.Client, lanes *workerLanes, logger *slog.Logger, stdout io.Writer) error {
	if cfg.webhookKey == "" {
		return nil
	}
	deliverer, err := compose.NewWebhookDeliverer(pool, cfg.webhookKey, cfg.publicBaseURL, logger)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}
	_, _ = fmt.Fprintln(stdout, "worker delivering outbound webhooks (cg:webhooks)")
	lanes.deliverer = deliverer
	lanes.background.Go(func() {
		runSubscriber(ctx, rdb, "cg:webhooks", compose.WebhookEventHandler(pool, deliverer), logger, 0)
	})
	return nil
}

// relayUntilSignal ships outbox rows until the process is signalled. Unshipped
// rows wait durably in the outbox for the next boot — shutdown loses no events.
// Lane shutdown is not this function's job: run() defers the one join.
func relayUntilSignal(ctx context.Context, cfg workerConfig, pool *pgxpool.Pool, rdb *redis.Client, logger *slog.Logger, stdout io.Writer) {
	_, _ = fmt.Fprintf(stdout, "worker relaying outbox events to %s\n", cfg.redisAddr)
	events.NewRelay(pool, rdb, logger).WithPause(workPause(ctx)).Run(ctx)
}

// backfillConnectorCredentials migrates any legacy capture_connection rows
// whose credential still lives in the auth bytea column onto the keyvault.
// It runs once at boot when a vault is configured and is
// idempotent — a row already carrying a credential_ref is skipped — so
// re-running every boot is safe and a no-op once every row is migrated.
// Without a vault it is skipped: the legacy auth column still resolves
// credentials until one is provisioned.
//
// It cannot fail the boot, and now says so by returning nothing. A malformed
// root key was the only failure it ever passed up, and that is the boot's own
// vault resolution to refuse, before any lane starts. What is left is a
// mid-backfill failure, which is logged and non-fatal — capture keeps resolving
// from the auth column and the next boot retries.
func backfillConnectorCredentials(ctx context.Context, pool *pgxpool.Pool, vault keyvault.Vault, stdout io.Writer, logger *slog.Logger) {
	if vault == nil {
		return
	}
	migrated, err := compose.NewCaptureRegistry(pool, vault, compose.CaptureConfig{}).BackfillCredentials(ctx)
	if err != nil {
		logger.Error("connector-credential backfill did not complete; capture continues from the legacy column and the next boot retries", "err", err)
		return
	}
	_, _ = fmt.Fprintf(stdout, "worker keyvault configured; migrated %d legacy connector credential(s) onto the vault\n", migrated)
}
