// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Capture's job surface, in two halves. How mail gets pulled on a schedule —
// the Gmail dispatch pass, the per-connection sync it fans out to, and the
// push-watch renewal that keeps Gmail notifying us at all — and what then
// happens to a captured message, which is the pipeline the second half wires.
// jobs.go composes every job and is the home of none.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/channelcredentialreap"
	"github.com/margince/margince/backend/internal/compose/chatclarify"
	"github.com/margince/margince/backend/internal/compose/whatsappedge"
	"github.com/margince/margince/backend/internal/compose/zaloedge"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// addGmailCaptureJobs registers every worker that reaches a Google mailbox,
// and registers none of them without the connector registry: each one resolves
// a connection and its credentials through it, so a role with no OAuth app
// configured could only fail whatever it picked up. The push-watch pair takes a
// SECOND condition — a Pub/Sub topic — because a watch registered against no
// topic notifies nobody; a deployment that never opted into push keeps the
// poll, which is the rest of this block.
//
// The dispatchers' schedules stay in the runner's own list, the posture the
// overlay and embed-reindex wiring take: periodicFor resolves them from the
// same declaration this gate reads.
func addGmailCaptureJobs(reg *jobRegistry, pool *pgxpool.Pool, cfg JobRunnerConfig, log *slog.Logger) {
	if cfg.GmailRegistry == nil {
		return
	}
	addDeclaredWorker[GmailSyncArgs](reg, &gmailSyncWorker{pool: pool, registry: cfg.GmailRegistry, log: log})
	// The sync dispatcher scans every registered connector, so a Google
	// Calendar connection (the same Google OAuth app) syncs on the identical
	// per-connection path a mailbox does — there is no gcal-specific job.
	// Per-connection pacing lives in the registry's scheduling sidecar
	// (next_sync_at = success + the mail sync setting), which is why the
	// dispatcher's own cadence can be frequent without meaning frequent
	// provider calls.
	addDeclaredWorker[CaptureSyncArgs](reg, &captureSyncWorker{pool: pool, registry: cfg.GmailRegistry, log: log})
	// Backfill jobs are enqueued by the api (start op); the worker role needs
	// the pager registered, and the nightly reconcile that puts a pager back
	// behind a run whose own was lost (ADR-0063).
	addDeclaredWorker[CaptureBackfillArgs](reg, &captureBackfillWorker{pool: pool, registry: cfg.GmailRegistry, log: log})
	if cfg.GmailWatch.Topic == "" {
		return
	}
	addDeclaredWorker[GmailWatchArgs](reg, &gmailWatchWorker{
		registry: cfg.GmailRegistry, pool: pool, log: log,
	})
	addDeclaredWorker[GmailWatchRenewArgs](reg, &gmailWatchRenewWorker{
		registry: cfg.GmailRegistry, topic: cfg.GmailWatch.Topic,
	})
}

// addCapturePipelineJobs registers what surrounds the pull above: the Telegram
// ingest that admits a message, the passes that read one already captured, and
// the outbound send.
//
// Every gate here is on its own block, which is what tells this half from the
// Gmail half: those workers share one dependency and so are one conditional,
// while these depend on different things and several on nothing at all. The
// two analysis passes that register without a model lane each say below why a
// missing lane is not a reason to leave their work undone.
// addStoredObjectJobs registers the orphaned-object reap, and only for a role
// that composed an object store.
//
// Nil is the honest answer rather than a degraded one: a pass that cannot reach
// the bytes would retire ledger rows for objects still sitting in the bucket,
// which turns a recoverable orphan into one nothing can find. It sits in this
// file because the reap is the same kind of thing the capture purge is — bytes
// a row no longer speaks for — and both need the one collaborator the
// database-only sweeps deliberately do not take.
func addStoredObjectJobs(reg *jobRegistry, pool *pgxpool.Pool, cfg JobRunnerConfig, log *slog.Logger) {
	reaper := storedObjectReaperFor(pool, cfg.Blobstore, log)
	if reaper == nil {
		return
	}
	addDeclaredWorker[StoredObjectReapArgs](reg, reaper)
}

func addCapturePipelineJobs(reg *jobRegistry, pool *pgxpool.Pool, cfg JobRunnerConfig, log *slog.Logger) {
	refile := newCapturedDealRefileWorker(pool, cfg.ClassifyBrain)
	if cfg.Blobstore != nil {
		refile.documents = activities.NewStore(InstallationDB(pool)).WithBlobstore(cfg.Blobstore)
	}
	addDeclaredWorker[CapturedDealRefileArgs](reg, refile)
	addDeclaredWorker[CaptureBackfillReconcileArgs](reg, &captureBackfillReconcileWorker{
		pool: pool, registry: cfg.GmailRegistry, log: log, enrichEnabled: cfg.EnrichBrain != nil,
	})
	addDeclaredWorker[CaptureHistoryNarrowingArgs](reg, &captureHistoryNarrowingWorker{pool: pool, registry: cfg.GmailRegistry})

	// The Telegram ingest job is not periodic — a poll enqueues one per accepted
	// update in the same transaction as the raw capture row; the worker role only
	// needs the worker registered. Registered unconditionally: unlike
	// Gmail/Graph, a channel connection carries its own per-connection
	// credential (no deployment-wide OAuth app to gate on), so there is nothing
	// to check for before wiring it up.
	addDeclaredWorker[TelegramIngestArgs](reg, newTelegramIngestWorker(pool, cfg.CaptureConfig, log))
	addDeclaredWorker[ZaloOAIngestArgs](reg, zaloedge.NewWorker[ZaloOAIngestArgs](pool, newCaptureSink(pool, cfg.CaptureConfig), chatChannelPrincipal(zalo.CapturedBy), log, cfg.ChatMedia.Zalo, cfg.ChannelVault))
	addDeclaredWorker[WhatsAppIngestArgs](reg, whatsappedge.NewWorker[WhatsAppIngestArgs](
		pool, newCaptureSink(pool, cfg.CaptureConfig), chatChannelPrincipal(whatsapp.CapturedBy), log,
		whatsappedge.NewMedia(cfg.ChatMedia.WhatsApp, pool, cfg.ChannelVault)))
	// The captured-company auto-enrich sweep (ADR-0072): always
	// registered, it enqueues system deep reads the site worker applies.
	autoEnrich := newCaptureAutoEnrichSweepWorker(pool, log)
	autoEnrich.skipReservedDomains = cfg.CaptureConfig.SkipReservedDomainProposals
	addDeclaredWorker[CaptureAutoEnrichSweepArgs](reg, autoEnrich)
	// The outbound send is not periodic — the api stages one job per accepted
	// message, in the same transaction as the activity; this role only needs
	// the worker registered.
	if cfg.SendRegistry != nil {
		addDeclaredWorker[SendEmailArgs](reg, newSendWorker(pool, cfg.Extensions, cfg.SendRegistry, cfg.SendBlob, cfg.ControllerRelay, cfg.ControllerVault))
		// The alarm for a message a rep chose to send later. Firing one creates
		// its delivery and its dispatch job, so it registers only where that
		// machinery exists — a role that cannot send cannot fire either.
		if cfg.SendDelivery != nil {
			worker := newScheduledSendWorker(pool, cfg.SendDelivery, cfg.SendBlob, cfg.SendOrigin, cfg.DisabledCoreFeatures...)
			worker.store = worker.store.WithSendAuthority(workerMailAuthority(cfg.SendRegistry, cfg.Extensions))
			addDeclaredWorker[ScheduledSendArgs](reg, worker)
		}
	}

	if cfg.ClassifyBrain != nil {
		addDeclaredWorker[CaptureClassifyArgs](reg, &captureClassifyWorker{
			pool:       pool,
			classifier: NewCaptureClassifier(pool, cfg.ClassifyBrain, log),
			assessment: cfg.MailAssessmentBrain,
		})
	}

	// Existing request verdicts remain actionable when no model is configured.
	//
	// The settler rides the same worker rather than a job of its own: it asks
	// the second half of one question, over candidates the first half produced,
	// and a separate hourly job would read the same rows minutes apart and
	// judge a request the owed pass had not yet recognised. Nil without a model
	// configured for it, and then the pass does what it did before — recognise
	// requests and settle none.
	addDeclaredWorker[TaskComparisonArgs](reg, &taskComparisonWorker{settler: NewRequestSettler(pool, cfg.SettlementBrain, nil, log)})
	addDeclaredWorker[OwedVerdictArgs](reg, &owedVerdictWorker{
		pool:       pool,
		classifier: NewOwedClassifier(pool, cfg.OwedBrain, nil, log),
		settler:    NewRequestSettler(pool, cfg.SettlementBrain, nil, log),
	})

	if cfg.EnrichBrain != nil {
		addDeclaredWorker[CaptureEnrichArgs](reg, &captureEnrichWorker{
			pool:     pool,
			enricher: NewCaptureEnricher(pool, cfg.EnrichBrain, log),
			log:      log,
		})
	}

	// Registered unconditionally: the company-name promotion weighs evidence rows
	// the enrich pass already wrote, so it needs no model. Gating it on a brain
	// would leave an AI-less deployment unable to act on signatures it had
	// already collected.
	addDeclaredWorker[CompanyNamePromotionArgs](reg, &companyNamePromotionWorker{pool: pool, promoter: NewCompanyNamePromoter(pool, log)})

	// Without a model, sender overrides and retention still apply.
	engine := NewCounterpartyVerdictEngine(pool, cfg.VerdictBrain, cfg.CaptureConfig, log).WithBlobstore(cfg.Blobstore)
	purger := capturePurgerFor(pool, cfg.Blobstore, log)
	addDeclaredWorker[CaptureRetentionArgs](reg, &captureRetentionWorker{
		pool: pool, engine: engine, purger: purger, log: log,
		stripper: privateThreadStripperFor(pool, cfg.Blobstore),
	})
	addDeclaredWorker[CounterpartyVerdictArgs](reg, &counterpartyVerdictWorker{
		pool: pool, engine: engine, purger: purger,
		// The stall notice, which is the only thing that tells a seat their
		// backlog stopped moving: an outage refunds the attempt rather than
		// spending it, so nothing retires and nothing else surfaces it.
		backlogNotice: NewBacklogStallNotifier(notices.NewStore(InstallationDB(pool)), pool, time.Now),
		log:           log,
	})
	// The confidentiality verdict, registered unconditionally for a related but
	// distinct reason: a deployment with no model bound holds every thread, and the
	// RETIRING stage is what moves a thread that spent its attempts to a terminal
	// `unsure` instead of leaving it claimable forever. Gating the worker on a
	// brain would leave exactly that deployment with a backlog nothing ends.
	addDeclaredWorker[ConfidentialityVerdictArgs](reg, &confidentialityVerdictWorker{
		pool:     pool,
		engine:   NewConfidentialityVerdictEngine(pool, cfg.ConfidentialityBrain, log).WithObjectStore(cfg.Blobstore),
		receipts: newSweepRecorder(pool),
	})
	// The trace sweep, registered unconditionally and deliberately so: it is
	// what makes the 24-hour retention true, and under the trace_payloads
	// posture that retention is a promise about message content. A deployment
	// that composed capture at all must expire it.
	addDeclaredWorker[CaptureTraceSweepArgs](reg, &captureTraceSweepWorker{pool: pool, purger: NewCapturePurger(pool, NewRetentionServiceFor(InstallationDB(pool), cfg.Blobstore, log))})
	addDeclaredWorker[ChatClarificationSweepArgs](reg, &chatClarificationSweepWorker{sweep: chatclarify.Sweep{
		Pool: pool, Rbac: installedRbacObjects(), Senders: chatclarify.SendersOf(cfg.SendRegistry, cfg.ChannelVault), Now: time.Now, Log: log,
		PublicBaseURL: cfg.SendOrigin.PublicBaseURL,
	}})
	if cfg.ChannelVault != nil {
		addDeclaredWorker[ChannelCredentialReapArgs](reg, &channelCredentialReapWorker{pass: channelcredentialreap.Pass{
			Pool: pool, Vault: cfg.ChannelVault, Log: log,
		}})
	}
}

// GraphWatchConfig configures the Microsoft Graph subscription-renewal pass.
// NotificationURL is the endpoint Microsoft posts change notifications to,
// operator token and all (empty disables the pass entirely — Outlook capture
// stays on the poll). The scan's cadence and how far ahead of a deadline it
// renews are settings (identity/settingsschedules.go).
type GraphWatchConfig struct {
	NotificationURL string
}

// GmailWatchConfig configures the Gmail push-watch maintenance pass. Topic is
// the Pub/Sub topic Gmail publishes change notifications to (empty disables the
// pass entirely — capture stays on the poll). Cadence and renewal margin are
// settings, as for Graph.
type GmailWatchConfig struct {
	Topic string
}

// GmailSyncArgs schedules one DISPATCH pass: scan the fleet for due Gmail
// connections (the sidecar's backoff/pacing gate, ADR-0063) and enqueue one
// CaptureSyncArgs job per connection. The dispatcher never syncs inline —
// per-connection jobs isolate failures and kill head-of-line blocking.
type GmailSyncArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (GmailSyncArgs) Kind() string { return "gmail_sync" }

// FleetWide marks this a dispatcher: it enumerates and enqueues,
// and does no tenant work of its own (jobs.FleetWide).
func (GmailSyncArgs) FleetWide() {}

// gmailSyncWorker is the dispatcher: due-scan, then one insert per
// connection. Waiting jobs coalesce, and the connection lease prevents concurrent pulls.
type gmailSyncWorker struct {
	pool     *pgxpool.Pool
	registry *capture.Registry
	log      *slog.Logger
}

func (w *gmailSyncWorker) Work(ctx context.Context, _ *river.Job[GmailSyncArgs]) error {
	var enumErr error
	for _, desc := range w.registry.Connectors() {
		due, err := w.registry.DueConnections(ctx, desc.Name)
		if err != nil {
			enumErr = errors.Join(enumErr, err)
		}
		for _, d := range due {
			if err := dispatchOne(ctx, w.pool, CaptureSyncArgs{
				ConnectionID: d.ID.String(),
				Provider:     desc.Name,
			}, nil); err != nil {
				// A refused enqueue means this connection is never synced, so
				// it fails the DISPATCHER — the same posture as the watch
				// dispatcher below, which this one is the mirror of.
				enumErr = errors.Join(enumErr, fmt.Errorf("enqueueing the sync for connection %s: %w", d.ID, err))
			}
		}
	}
	return jobs.FaultContext(ctx, enumErr)
}

// CaptureSyncArgs names one connection whose registry owns the execution lease.
type CaptureSyncArgs struct {
	ConnectionID string `json:"connection_id"`
	Provider     string `json:"provider"`
}

// Kind is the stable job identifier River persists in river_job.
func (CaptureSyncArgs) Kind() string { return "capture_sync" }

// SessionLocked says the worker holds a session lease on the work for the run.
func (CaptureSyncArgs) SessionLocked() {}

// Push and scheduled syncs use the same connection lease inside SyncOnce.
func pushSyncOpts() *river.InsertOpts {
	return jobs.QueuedAs[CaptureSyncArgs](oneOffChildOpts(CaptureSyncArgs{}.Kind()))
}

// captureSyncWorker runs one SyncOnce under the connection's workspace. A
// sync failure returns nil after the registry has recorded it: the sidecar's
// backoff owns the retry cadence (ADR-0063) — a River retry would bypass it.
type captureSyncWorker struct {
	pool     *pgxpool.Pool
	registry *capture.Registry
	log      *slog.Logger
}

func (w *captureSyncWorker) Work(ctx context.Context, job *river.Job[CaptureSyncArgs]) error {
	conn, err := ids.Parse(job.Args.ConnectionID)
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("capture_sync: connection id: %w", err))
	}
	wsCtx := ctx
	if err := w.registry.SyncOnce(wsCtx, conn); err != nil {
		if _, snoozed := errors.AsType[*river.JobSnoozeError](err); snoozed {
			return jobs.FaultContext(ctx, err)
		}
		// A member whose role cannot capture is a setting an admin chose, not
		// a fault, and it repeats on every tick until they change it.
		if _, refused := errors.AsType[*capture.RoleCannotCaptureError](err); refused {
			w.log.InfoContext(ctx, "capture connection sync refused for the member's role",
				"connection", job.Args.ConnectionID, "provider", job.Args.Provider)
			return nil
		}
		w.log.WarnContext(ctx, "capture connection sync failed", "connection", job.Args.ConnectionID,
			"provider", job.Args.Provider, "err", err, rateLimitAttr(err))
	}
	return nil
}

// TaskComparisonArgs pins the evidence so a later edit invalidates the verdict.
type TaskComparisonArgs struct {
	ActivityID ids.UUID `json:"activity_id"`
	Stamp      string   `json:"stamp"`
}

// Kind gives ambiguous matches a queue separate from request settlement.
func (TaskComparisonArgs) Kind() string { return "task_comparison" }

// InsertOpts coalesces retries only for the same evidence.
func (TaskComparisonArgs) InsertOpts() river.InsertOpts {
	return *jobs.QueuedAs[TaskComparisonArgs](&river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByArgs: true}})
}

func enqueueTaskComparison(ctx context.Context, tx pgx.Tx, mail ids.ActivityID, stamp string) error {
	q, err := callerTxJobs()
	if err != nil {
		return err
	}
	return q.EnqueueTx(ctx, tx, TaskComparisonArgs{ActivityID: mail.UUID, Stamp: stamp}, nil)
}

const (
	// The pass that judges threads runs every ten minutes by default.
	threadVerdictWait = 15 * time.Minute
	// A question stays open for good once its mailbox stops being classified. After the
	// quick tries fail, the next one comes a day or more later.
	threadVerdictWaitMax = 24 * time.Hour
)

// awaitsVerdict is whether err says a mail's thread verdict is still to land and a
// job queued at created should ask again after threadVerdictWait.
func awaitsVerdict(err error, created, now time.Time) bool {
	return errors.Is(err, activities.ErrThreadVerdictPending) && now.Sub(created) < threadVerdictWaitMax
}

type taskComparisonWorker struct{ settler *RequestSettler }

func (w *taskComparisonWorker) Work(ctx context.Context, job *river.Job[TaskComparisonArgs]) error {
	if w.settler.brain == nil {
		return nil
	}
	ctx = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: activities.RequestSettlementActor, Permissions: principal.Permissions{RowScope: principal.RowScopeAll}})
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	mail := ids.From[ids.ActivityKind](job.Args.ActivityID)
	err := w.settler.store.CompareAnswers(ctx, mail, job.Args.Stamp, func(rows []activities.ComparisonRow) (map[ids.UUID]bool, error) {
		return w.settler.compareTasks(ctx, rows)
	})
	if awaitsVerdict(err, job.CreatedAt, w.settler.now()) {
		return river.JobSnooze(threadVerdictWait)
	}
	if errors.Is(err, activities.ErrThreadVerdictPending) {
		return nil
	}
	return jobs.FaultContext(ctx, err)
}

func (s *RequestSettler) compareTasks(ctx context.Context, rows []activities.ComparisonRow) (map[ids.UUID]bool, error) {
	mail := rows[0]
	if len([]rune(mail.Body)) > extractBodyLimit {
		return map[ids.UUID]bool{}, nil
	}
	answer := threadMessage{ID: mail.ID, Subject: mail.Subject, Body: mail.Body, Direction: ownerOutbound, Attachments: mail.Files}
	done := map[ids.UUID]bool{}
	for tasks := rows[1:]; len(tasks) > 0; {
		n := min(len(tasks), settleBatchSize)
		batch := make([]settleCandidate, 0, n)
		for _, task := range tasks[:n] {
			request := threadMessage{ID: task.ID, Direction: ownerInbound, Body: task.Subject + "\n" + task.Body}
			batch = append(batch, settleCandidate{Request: activities.RepliedRequest{RequestID: task.ID, NewestAnswerID: mail.ID}, Messages: []threadMessage{request, answer}})
		}
		verdicts, err := s.ask(ctx, batch)
		if err != nil {
			return nil, err
		}
		for _, v := range verdicts.results {
			if v.Verdict == activities.RequestSettled && v.Confidence >= settleConfidenceFloor {
				for _, task := range tasks[:n] {
					if task.ID.String() == v.ID {
						done[task.ID] = true
					}
				}
			}
		}
		tasks = tasks[n:]
	}
	return done, nil
}
