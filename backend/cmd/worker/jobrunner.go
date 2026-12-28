// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The worker role's River wiring: the credential custodian and sweep registry
// the scheduled jobs share, the job configuration itself, and the bounded drain
// that stops the runner.
package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	ps "github.com/margince/margince/backend/internal/compose/programsettings"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/certlog"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/dnsread"
	"github.com/margince/margince/backend/internal/platform/geocode"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/vatcheck"
)

// gmailWatchConfig builds the Gmail push-watch maintenance config: the
// watch job runs only where a Pub/Sub topic is configured AND the Gmail
// app is wired (gmailWired); otherwise capture stays on the poll and the
// topic is left empty.
func gmailWatchConfig(cfg workerConfig, gmailWired bool) compose.GmailWatchConfig {
	w := compose.GmailWatchConfig{}
	if gmailWired {
		w.Topic = cfg.gmailPubsubTopic
	}
	return w
}

// graphWatchConfig builds the Microsoft Graph subscription-maintenance config.
//
// Gated on the notification URL alone, where the Gmail twin also asks whether
// the deployment composed the Google app. Deliberately weaker: a Microsoft app
// may arrive at runtime from the stored setting, so the environment cannot
// answer whether this installation has one — and a deployment with no Outlook
// connections has no due rows for the pass to find, which is the same nothing
// the stricter gate would produce.
func graphWatchConfig(cfg workerConfig) compose.GraphWatchConfig {
	return compose.GraphWatchConfig{
		NotificationURL: cfg.graphNotifyURL,
	}
}

// startJobRunner boots the River periodic jobs: River
// gives leader election (one run cluster-wide, so worker replicas never
// double-sweep the close-date and reconcile passes), retries, and graceful
// drain — what the bare tickers lacked. The domain logic (Sweep/Reconcile)
// is unchanged; only the scheduler is River now. The returned stop function
// drains in-flight jobs on shutdown.
func startJobRunner(ctx context.Context, pool *pgxpool.Pool, vault keyvault.Vault, logger *slog.Logger, cfg workerConfig, modelPath compose.ModelPath, lanes workerLanes, weeklyMail compose.WeeklyMailConfig, stdout io.Writer) (func(), error) {
	_, _ = fmt.Fprintln(stdout, weeklyMailBanner(weeklyMail))
	// The sweep registry is always live — the standing IMAP connector needs
	// no deployment config; gmail joins it when the OAuth app is configured.
	// The vault holds every connection's sealed credential (the standing
	// flavors resolve through it), so it is wired here regardless. The SAME
	// vault is the credential custodian of the Telegram getUpdates poll (a
	// bot's sealed token), and it is the boot's, not a second resolution of
	// it; when none is configured it is nil, so an unconfigured deployment
	// never fails worker boot over a poller it has no connection to run.
	// THIS is the role that pulls mailboxes, so the object store a captured
	// file is written to has to reach the config the sync registry and the job
	// lanes are built from. Wired in the api role alone, every inbound
	// attachment would be dropped in production while every test that composes
	// an api server passed.
	cfg.captureConfig.Blob = lanes.blob
	// The deal topic check rides the classify lane: capture asks it before it
	// files a mail on a deal it only suggests.
	cfg.captureConfig.DealTopicBrain = modelPath.CaptureClassify
	// Meeting notes a sync lands queue their reading here, where syncs run.
	notesReading, err := compose.MeetingNotesReading(logger)
	if err != nil {
		return nil, err
	}
	cfg.captureConfig.TranscriptEnqueue = notesReading
	captureReg := compose.CaptureSyncRegistry(pool, vault, compose.GmailConfig{
		ClientID:     cfg.gmailClientID,
		ClientSecret: cfg.gmailClientSecret,
	}, compose.GraphConfig{
		ClientID:       cfg.graphClientID,
		ClientSecret:   cfg.graphClientSecret,
		Tenant:         cfg.graphTenant,
		HistoryFolders: cfg.graphHistory,
	}, cfg.captureConfig, logger)
	watchCfg := gmailWatchConfig(cfg, cfg.gmailAppWired())

	// The extension tier's per-call Runtime, bound before the runner exists
	// rather than beside the Surface-B lane that also binds it. This is the
	// binding the job lane depends on: a composed extension job is a River kind
	// worked HERE, on every worker, including one with no model configured —
	// where startRunnerLane returns at its AgentLoop guard without ever
	// binding. An unbound process is not a crash (every capability answers
	// errExtensionRuntimeUnwired, a clean refusal) but a tick that can only
	// ever refuse is not a working job.
	//
	// Unconditional, and that is the point: a guard here would reintroduce
	// exactly the shape that left the job lane unbound. `vault` is the boot's,
	// already nil where none is configured, and it is the same value
	// startRunnerLane passes — so the two bindings are idempotent.
	cfg.extensions.BindRuntime(pool, vault)
	// The capture pipeline a unit's ingress lands through. Units ingest only from
	// job ticks and subscription deliveries, and both run in this role. It shares
	// cfg.captureConfig with the sweep registry, so both reach one attachment store.
	cfg.extensions.BindCapture(pool, cfg.captureConfig)

	// A failed read starts the worker on the defaults rather than not at all:
	// the watch below reads again every minute and moves what differs.
	schedules, err := compose.ReadSchedules(ctx, pool)
	if err != nil {
		logger.WarnContext(ctx, "schedules: could not read the schedule settings at boot; starting on the defaults until the next check", "err", err)
		schedules = compose.DefaultSchedules()
	}
	if lastRuns, err := compose.ReadLastRuns(ctx, pool); err != nil {
		logger.WarnContext(ctx, "schedules: could not read when each pass last ran; every pass runs at start", "err", err)
	} else {
		schedules.CatchUpFrom(lastRuns)
	}
	runner, err := newJobRunner(ctx, pool, logger, cfg, schedules, captureReg, watchCfg, vault, lanes, modelPath, weeklyMail)
	if err != nil {
		return nil, err
	}
	if err := runner.Start(ctx); err != nil {
		return nil, err
	}
	go schedules.Watch(ctx, pool, runner, logger)
	_, _ = fmt.Fprintln(stdout, jobRunnerBanner(cfg, watchCfg,
		compose.GraphWatchWillRun(captureReg, graphWatchConfig(cfg)), modelPath, vault, lanes.runner))
	return func() { stopJobRunner(ctx, runner, logger, cfg.jobDrainWindow) }, nil
}

// jobLane is the job runner as SHUTDOWN sees it: two ways to stop, one softer
// than the other. Named as an interface so the escalation between them can be
// driven by a test — a real drain overrun needs a job that will not finish,
// which is the one thing a test cannot arrange without waiting for it.
type jobLane interface {
	Stop(ctx context.Context) error
	StopAndCancel(ctx context.Context) error
}

// jobCancelWindow bounds the wait AFTER the work contexts are cancelled. Short,
// because nothing is being given time to finish here — only to notice it was
// cancelled and return.
const jobCancelWindow = 5 * time.Second

// stopJobRunner ends the job lane before this process closes what the jobs
// write through.
//
// The runner was started under the signal context with SoftStopTimeout set to
// the same drain window, so the signal itself began a SOFT stop: fetching ended
// at once, and every job already running kept its work context. This call is
// the bounded wait on that drain, and it is also what starts the stop on a path
// that never cancelled the run context — a boot that failed after the runner
// started.
//
// The drain is bounded, and River's Stop RETURNS on that deadline rather than
// enforcing it — in-flight job goroutines keep running. Shutdown does not wait
// for them: run() closes the bus and then the pool as its deferred calls
// unwind, so an overrun would leave a job writing into a closed Redis client,
// or reading through a closed pool.
//
// So an overrun escalates rather than proceeding. Cancelling the work contexts
// and waiting again is what actually ends those goroutines; River marks a job
// cancelled this way for retry, so the cost is a job that runs again, not one
// that is lost. River's own soft-stop timer cancels the same contexts at the
// same point; the escalation here is what makes the bound this function's
// rather than a setting's.
//
// If even that overruns, the process closes its connections under live job
// goroutines, and says so at Error with what will fail, rather than leaving it
// to be inferred from a downstream write's complaint.
func stopJobRunner(ctx context.Context, lane jobLane, logger *slog.Logger, drain time.Duration) {
	// The run context is already cancelled at shutdown, so give the
	// drain its own bounded window.
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), drain)
	defer cancel()
	drained := lane.Stop(stopCtx)
	if drained == nil {
		return
	}
	logger.Warn("the job drain did not finish inside its window; cancelling the jobs still in flight so they cannot outlive the bus and the pool this process is about to close",
		"window", drain, "err", drained)
	cancelCtx, cancelHard := context.WithTimeout(context.WithoutCancel(ctx), jobCancelWindow)
	defer cancelHard()
	if err := lane.StopAndCancel(cancelCtx); err != nil {
		logger.Error("job goroutines are STILL running as this process closes the bus and the pool; whatever they write next fails against a closed client, and that failure will look like a shutdown problem rather than this one",
			"window", jobCancelWindow, "err", err)
	}
}

// kindLimits reads how many jobs of one kind run at once, and refuses a bulk
// reserve the pool cannot hold.
func kindLimits(cfg workerConfig, pool *pgxpool.Pool) (compose.KindAdmissionLimits, error) {
	caps, err := compose.ParseDeclaredKindCaps(config.Val(cfg.settings, ps.JobKindCaps))
	if err != nil {
		return compose.KindAdmissionLimits{}, fmt.Errorf("jobs.kind_caps: %w", err)
	}
	reserved := config.Val(cfg.settings, ps.JobBulkReservedConnections)
	if err := bulkReserveFault(reserved, pool.Config().MaxConns); err != nil {
		return compose.KindAdmissionLimits{}, err
	}
	return compose.KindAdmissionLimits{PerKind: config.Val(cfg.settings, ps.JobKindMaxRunning), Caps: caps, Reserved: reserved}, nil
}

// newJobRunner declares every scheduled lane this role runs, and for each the
// deployment condition that turns it on — or the omission that honestly leaves
// it off. One declaration, so no lane can be enabled by one boot phase and
// starved by another.
func newJobRunner(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, cfg workerConfig, schedules *compose.ScheduleBook, captureReg *capture.Registry, watchCfg compose.GmailWatchConfig, vault keyvault.Vault, lanes workerLanes, modelPath compose.ModelPath, weeklyMail compose.WeeklyMailConfig) (*jobs.Runner, error) {
	// Firing a scheduled message stages its delivery and enqueues the dispatch
	// job, through the SAME machinery an immediate send uses. Insert-only, like
	// the api's: this role works what it inserts, and a stager built on the
	// runner being assembled here would need that runner to already exist.
	sendInserter, err := jobs.NewInserter(pool, logger)
	if err != nil {
		return nil, err
	}
	limits, err := kindLimits(cfg, pool)
	if err != nil {
		return nil, err
	}
	return compose.NewJobRunner(pool, logger, compose.JobRunnerConfig{
		Extensions:            cfg.extensions,
		KindLimits:            limits,
		Paused:                workPause(ctx),
		CapturePaused:         capturePause(ctx),
		ModelBound:            modelPath.Bound,
		ListsEnabled:          cfg.listsEnabled,
		DisabledCoreFeatures:  config.Val(cfg.settings, ps.CoreFeaturesDisabled),
		DataTasksPace:         cfg.dataTasksPace,
		UnusedClientRetention: config.Val(cfg.settings, ps.MCPUnusedClientRetention),
		// Every setting-driven schedule, read once here and kept current by
		// the watch startJobRunner starts.
		Schedules: schedules,
		// The signal context the runner starts under is cancelled on SIGTERM;
		// with a drain window, that cancellation stops fetching and leaves the
		// jobs already running their window to finish (stopJobRunner).
		DrainWindow:  cfg.jobDrainWindow,
		SendDelivery: compose.NewDeliveryStager(pool, sendInserter),
		// The send lane reads attachment bytes from the same object store
		// capture writes them to; without it a message carrying files fails at
		// the read rather than going out without them.
		SendBlob: lanes.blob,
		// The installation's own mail is transmitted by the same relay that
		// carries a password reset, and its one-time links are unsealed from
		// the same vault everything else uses. Either one absent leaves a
		// controller delivery parking with a reason that names what is missing,
		// rather than retrying a deployment fact.
		ControllerRelay: compose.ControllerRelayFor(weeklyMail.Mailer),
		ControllerVault: vault,
		// The geocoder, when this deployment has one. Empty leaves it nil, the
		// worker records that it cannot resolve, and radius queries stay
		// unavailable — which is honest for an installation that geocodes
		// nothing, and better than answering from an empty table.
		Geocoder:   geocoderFor(cfg.geocodeBaseURL),
		VatChecker: vatCheckerFor(cfg.vatCheckBaseURL),
		// The technical lookup, when the operator turned it on. Nil leaves the
		// sweep unregistered and the button answering 501 — declared absent
		// rather than a lane that queues into a process that will not read.
		TechnicalEnricher: technicalEnricherFor(cfg, pool),
		// The registry that resolves a staged delivery's mailbox: the SAME
		// sweep registry the capture polls use, so the connector set that
		// syncs a mailbox is the one that transmits from it.
		SendRegistry: captureReg,
		// The origin a fired message builds its unsubscribe link on — the same
		// pair sendPath hands the api's immediate send, so a message scheduled
		// for later carries the link a message sent now would.
		SendOrigin: compose.SendOrigin{PublicBaseURL: cfg.publicBaseURL, Environment: cfg.posture},
		// A nil deliverer (no --webhook-key) registers neither half.
		WebhookRetry: compose.WebhookRetryConfig{Deliverer: lanes.deliverer},
		// A nil service (no declared model) registers neither half.
		AgentScheduler: compose.AgentSchedulerConfig{Service: lanes.runner},
		// Provider-run execution. Both halves are required: an adapter to
		// call and a vault to unseal its credential with. Either absent
		// registers nothing, which is the honest posture for a deployment
		// with no provider configured — nothing can reach a vendor at all
		// (PI-AC-9). lanes.providers is nil unless MARGINCE_PROVIDER_SURFE
		// named a mode.
		ProviderRuns:  compose.ProviderRunsConfig{Registry: lanes.providers, Vault: vault},
		GmailRegistry: captureReg,
		GmailWatch:    watchCfg,
		// Built here rather than threaded in beside watchCfg: it reads only cfg,
		// which this function already holds.
		GraphWatch: graphWatchConfig(cfg),
		// The Telegram ingest worker builds its Sink from this — the same
		// suppression-list config every other capture path shares.
		CaptureConfig: cfg.captureConfig,
		// Telegram ingress pulls, so the WORKER role owns it end to end: the
		// dispatcher and the poll jobs both need the vault that holds each bot's
		// sealed token. Without a configured vault there is no token to unseal
		// and the poller stays off by omission.
		ChannelVault:   vault,
		MessagingGraph: compose.GraphConfig{ClientID: cfg.graphClientID, ClientSecret: cfg.graphClientSecret, Tenant: cfg.graphTenant},
		// The price sweep lists each keyed vendor's models with the key sealed here.
		AIKeyVault: vault,
		// The classify + enrich passes run only where a model is
		// configured; without one both are absent by omission.
		ClassifyBrain:        modelPath.CaptureClassify,
		MailAssessmentBrain:  modelPath.MailAssessment,
		OwedBrain:            modelPath.OwedVerdict,
		SettlementBrain:      modelPath.RequestSettlement,
		DealVerdictBrain:     modelPath.DealVerdict,
		TagSuggestBrain:      modelPath.TagSuggest,
		ChatSummaryBrain:     modelPath.ChatSummary,
		ChatPushMarks:        lanes.pushMarks,
		VerdictBrain:         modelPath.CaptureCounterpartyVerdict,
		ConfidentialityBrain: modelPath.CaptureConfidentialityVerdict,
		EnrichBrain:          modelPath.Enrich,
		SignalExtractBrain:   modelPath.SignalExtract,
		WeeklyReviewBrain:    modelPath.WeeklyReview,
		WeeklyLearningsBrain: modelPath.WeeklyLearnings,
		// The retrospective's outbound channel, resolved in main from the same
		// deployment file cmd/api reads. Zero mails nothing.
		WeeklyMail: weeklyMail,
		// The SAME relay and the same origin the weekly resolved. An operator
		// configures outbound mail once, and deriving the brief's channel here
		// rather than resolving it a second time is what keeps the two from
		// disagreeing about whether this installation can send at all.
		BriefMail: compose.BriefMailConfig(weeklyMail),
		// And the same relay a third time, for the one notice that leaves the
		// product the moment it is raised rather than on a schedule. Converted
		// like the brief's is: three resolutions of one operator setting could
		// disagree about whether this installation can send at all.
		NotificationMail:       compose.NotificationMailConfig(weeklyMail),
		TranscriptProposeBrain: modelPath.TranscriptPropose,
		StageEvidenceBrain:     modelPath.StageEvidenceExtract,
		// How it stands reads with the summarize lane, as every brief does.
		StandingLineBrain:          modelPath.Summarize,
		StandingLineRoutingVersion: modelPath.RoutingVersion,
		// The account scan registers regardless too: a queued scan on a
		// brainless worker settles on the rules' floor with a reason.
		AccountScanBrain:          modelPath.AccountScan,
		AccountScanRoutingVersion: modelPath.RoutingVersion,
		DocumentExtractBrain:      modelPath.DocumentExtract,
		// The deep-read worker registers regardless: without a model path
		// (nil SiteExtract) it fails a picked-up read honestly rather than
		// leaving it queued behind a job no one can work.
		DeepReadBrain:       modelPath.SiteExtract,
		DeepReadFactBrain:   modelPath.SiteFactExtract,
		DeepReadTriageBrain: modelPath.SiteTriage,
		// Same posture for the voice build: the worker registers with or
		// without a model, failing picked-up builds actionably when brainless.
		VoiceBrain: modelPath.VoiceBuild,
		// The FX refresh registers regardless; without a source (empty url) or
		// a model (nil RateExtract) it no-ops honestly.
		FxSourceURL:           cmp.Or(cfg.ratesFx, "https://api.frankfurter.dev/v1/latest"),
		FxBootstrapCurrencies: fxBootstrapCurrencies(cfg.ratesCurrencies),
		FxExtractBrain:        modelPath.RateExtract,
		// The same object store retention purges from: a deep read resolves
		// the company's logo out of the site it just crawled and stores the
		// normalized bytes here. Nil (no blobstore configured) leaves every
		// company on its monogram — the read itself is unaffected.
		Blobstore:        lanes.blob,
		JournalBlobstore: lanes.journal,
		// An import commit reads its upload from the same store, under the
		// upload's own cap.
		ImportUploadCap: cfg.csvImportCap,
		// The embed-reindex worker registers regardless: without an embed
		// lane (nil Embedder) a picked-up job fails clearly rather than
		// sitting queued forever behind a job no one can work — the same
		// posture as DeepReadBrain above.
		Embedder: modelPath.Embedder,
	})
}

// geocoderFor builds the provider a base URL names, or nil for none.
//
// "public" is spelled out rather than defaulted, so choosing OpenStreetMap's
// free service is a decision somebody made rather than what happens when a
// variable is unset. Its terms hold a recurring client to four requests a
// minute; an installation with real volume points this at its own instance.
//
// technicalEnricherFor builds the three-lane reader, or nil when this
// deployment reads none of it.
//
// All three lanes are wired together or not at all: a partial enricher would
// complete some lanes and never the others, and a lane that never completes
// leaves its facts frozen at whatever the last full run saw — which reads on
// the record exactly like a company that has not changed.
//
//nolint:ireturn // the PORT is the return type: nil means this deployment geocodes nothing, which a concrete type cannot express.
func technicalEnricherFor(cfg workerConfig, pool *pgxpool.Pool) *compose.TechnicalEnricher {
	if cfg.certLogBaseURL == "" {
		return nil
	}
	baseURL := cfg.certLogBaseURL
	if baseURL == baseURLPublic {
		baseURL = certlog.PublicBaseURL
	}
	return compose.NewTechnicalEnricher(
		dnsread.New(dnsread.NewPacer(dnsReadInterval)),
		certlog.NewCrtSh(baseURL, nil),
		contacts.NewStore(compose.InstallationDB(pool)),
		nil,
	)
}

// dnsReadInterval paces this installation's resolver queries.
//
// Public resolvers are far more tolerant than a certificate log, so this is a
// throughput floor rather than a policy one: fast enough that a company's
// handful of lookups is not the slow part, slow enough that a fleet sweep is
// not a burst anybody notices.
const dnsReadInterval = 200 * time.Millisecond

// baseURLPublic is the word an operator writes to mean "the free public
// service", for whichever lane the flag belongs to.
const baseURLPublic = "public"

// vatCheckerFor builds the VAT-register client, or nil for a deployment that
// checks nothing. The requester is not the client's: each check names it, from
// the installation's own confirmed company-profile VAT ID.
//
//nolint:ireturn // the PORT is the return type: nil means this deployment checks no VAT numbers, which a concrete type cannot express.
func vatCheckerFor(baseURL string) vatcheck.Checker {
	if !vatcheck.Configured(baseURL) {
		return nil
	}
	if baseURL == baseURLPublic {
		return vatcheck.NewVIES(vatcheck.PublicBaseURL, nil)
	}
	return vatcheck.NewVIES(baseURL, nil)
}

// geocoderFor builds the geocoding client, or nil for a deployment that
// geocodes nothing.
//
//nolint:ireturn // the PORT is the return type: nil means this deployment geocodes nothing, which a concrete type cannot express.
func geocoderFor(setting string) geocode.Client {
	baseURL, on := geocode.Resolve(setting)
	if !on {
		return nil
	}
	return geocode.NewNominatim(baseURL, nil)
}

// bulkReserveFault refuses a reserve that leaves mailbox history and CSV import
// jobs fewer than the two pooled connections one job can hold. The boot and the
// config check both apply it.
func bulkReserveFault(reserved int, maxConns int32) error {
	if reserved > 0 && int64(reserved) > int64(maxConns)-2 {
		return fmt.Errorf("jobs.bulk_reserved_connections is %d, which leaves fewer than two connections of the pool's %d for mailbox history and CSV import jobs", reserved, maxConns)
	}
	return nil
}
