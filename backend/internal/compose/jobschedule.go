// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The ONE place a dispatcher's schedule is built. A periodic entry answers
// three separate questions — does this kind register at all, on what cadence,
// and is there a cadence to place — and api/jobs.yaml states all three per
// kind. Resolving them here rather than at each wiring site is what stops a
// schedule from being a property of where a call happens to sit: a nested
// guard reads as a rule about the enclosing block, and the rule is the
// declaration's.

import (
	"slices"
	"time"

	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/platform/jobs"
)

// periodicFor is the periodic entry a kind's declaration asks for, and no
// entry at all when it asks for none. The answer depends on the contract and
// this boot's configuration, never on the caller. Moving a wiring site cannot
// move a schedule with it. The first run after a start catches up from the
// kind's last run (jobcatchup.go).
func periodicFor[A declaredJobArgs[A]](cfg JobRunnerConfig, args A) []*river.PeriodicJob {
	spec, declared := jobs.SpecFor(args.Kind())
	if !declared {
		panic("compose: scheduling " + args.Kind() + ", which api/jobs.yaml does not declare")
	}
	if !registers(cfg, spec.Registration) || spec.Cadence.OnDemand {
		return nil
	}
	opts := periodicInsertOpts(args)
	if spec.Cadence.Setting != "" {
		// Built even when its setting holds zero, so the book can add it the
		// moment an admin switches it back on.
		job, runs := schedulesOf(cfg).schedule(spec, args, opts)
		if !runs {
			return nil
		}
		return []*river.PeriodicJob{job}
	}
	if spec.Cadence.Fixed <= 0 {
		panic("compose: " + spec.Kind + " declares no cadence, so it has no schedule to place — only a dispatcher is scheduled here")
	}
	job, _ := schedulesOf(cfg).periodicJob(spec.Kind, "", river.PeriodicInterval(spec.Cadence.Fixed),
		func() (river.JobArgs, *river.InsertOpts) { return args, opts })
	return []*river.PeriodicJob{job}
}

// schedulesOf is the book this wiring schedules from: the one the worker read
// at boot, or the defaults for a wiring built without a database.
func schedulesOf(cfg JobRunnerConfig) *ScheduleBook {
	if cfg.Schedules == nil {
		return DefaultSchedules()
	}
	return cfg.Schedules
}

// periodicInsertOpts is sweepInsertOpts plus an attempt cap for the passes
// nothing else caps.
//
// A kind whose args carry their own InsertOpts is left alone: that number is
// what api/jobs.yaml declares for an opts_owner: args kind, held equal to the
// declaration by TestArgsOwnedAttemptCapsMatchTheirDeclaration, and River reads
// the EXPLICIT opts before the args type's — so supplying one here would
// silently outrank the published cap. Every other scheduled kind is
// opts_owner: caller, and this periodic insert is that caller.
func periodicInsertOpts(args river.JobArgs) *river.InsertOpts {
	opts := sweepInsertOpts()
	opts = jobs.SessionInsertOpts(args, opts)
	// A stale running tick must not suppress later recovery windows.
	if _, admission := args.(CaptureBackfillReconcileArgs); admission {
		opts.UniqueOpts.ByPeriod = time.Second
	}

	if _, owned := args.(river.JobArgsWithInsertOpts); !owned {
		opts.MaxAttempts = periodicPassMaxAttempts
	}
	// A FLEET-WIDE tick carries the sweep tag, because since ADR-0103 this row
	// IS the fleet pass. The tag used to go on the CHILDREN a dispatcher
	// enqueued — one workspace's share each — and the sweep gauges count tagged
	// rows; collapsing the pair left the gauges with nothing tagged to count,
	// and left a one-off enqueue of the same kind indistinguishable from a
	// scheduled pass. Tagging here restores both: what the gauges read is a
	// pass that ran, and an untagged row of a fleet-wide kind is somebody's
	// one-off, which is exactly what it meant before.
	//
	// Only FLEET-WIDE. A periodic kind that owns a tenant, or answers for the
	// installation without walking it, is not a fleet pass and tagging it would
	// put a row in the gauges that covers no workspaces.
	if _, fleet := args.(jobs.FleetWide); fleet {
		opts.Tags = append(slices.Clone(opts.Tags), jobs.SweepTag)
	}
	return opts
}

// registers answers whether a kind is wired at all under this boot's
// configuration. A declaration's When is a CONJUNCTION, so one absent field
// decides — and what it decides is the declared posture:
//
//   - registers nothing — a row nothing here could work is never queued at all;
//   - registers anyway — the kind stays wired, so a row that IS picked up
//     fails with an actionable message instead of rotting queued.
//
// The two are not interchangeable, and the SAME field takes opposite postures
// on different kinds, so the answer is never a property of the field alone.
func registers(cfg JobRunnerConfig, r jobs.Registration) bool {
	supplied := configDependencies(cfg)
	for _, path := range r.When {
		present, answered := supplied[path]
		if !answered {
			panic("compose: api/jobs.yaml gates a kind on JobRunnerConfig." + path +
				", which configDependencies does not answer — add it there")
		}
		if !present {
			return r.AbsentRegistersAnyway
		}
	}
	return true
}

// configDependencies is what this boot SUPPLIED, keyed by the JobRunnerConfig
// field path api/jobs.yaml names. Each entry spells its own presence test,
// because presence is not one rule: a credential custodian is a nil check and
// a Pub/Sub topic is an empty string. Named fields rather than reflection, so
// renaming one below fails the build here instead of a boot elsewhere; the
// other direction — a declared path with no entry — is a fitness test.
func configDependencies(cfg JobRunnerConfig) map[string]bool {
	return map[string]bool{
		"OwedBrain":              cfg.OwedBrain != nil,
		"AgentScheduler.Service": cfg.AgentScheduler.Service != nil,
		// The part sweep proves an attachment's bytes are durable before it
		// removes them from the provider original, so a role with no object
		// store has nothing to prove with and no business reading the table.
		"Blobstore":        cfg.Blobstore != nil,
		"JournalBlobstore": cfg.JournalBlobstore != nil,
		"ChannelVault":     cfg.ChannelVault != nil,
		"ClassifyBrain":    cfg.ClassifyBrain != nil,
		"DeepReadBrain":    cfg.DeepReadBrain != nil,
		"AccountScanBrain": cfg.AccountScanBrain != nil,
		"Embedder":         cfg.Embedder != nil,
		"EnrichBrain":      cfg.EnrichBrain != nil,
		"GmailRegistry":    cfg.GmailRegistry != nil,
		// The registry OFFERING graph, not merely existing. The Gmail registry
		// is the same object for both vendors, so "a registry is present" is
		// true on a worker that has Gmail credentials and no Microsoft ones —
		// and scheduling under that while the workers gate on the connector
		// leaves rows nothing can claim.
		"GmailRegistry.OffersGraph":  cfg.GmailRegistry != nil && registryOffers(cfg.GmailRegistry, providerGraph),
		"GmailWatch.Topic":           cfg.GmailWatch.Topic != "",
		"GraphWatch.NotificationURL": cfg.GraphWatch.NotificationURL != "",
		"SendDelivery":               cfg.SendDelivery != nil,
		"SendRegistry":               cfg.SendRegistry != nil,
		"TranscriptProposeBrain":     cfg.TranscriptProposeBrain != nil,
		"StageEvidenceBrain":         cfg.StageEvidenceBrain != nil,
		"StandingLineBrain":          cfg.StandingLineBrain != nil,
		"TagSuggestBrain":            cfg.TagSuggestBrain != nil,
		"Geocoder":                   cfg.Geocoder != nil,
		"VatChecker":                 cfg.VatChecker != nil,
		"TechnicalEnricher":          cfg.TechnicalEnricher != nil,
		"DocumentExtractBrain":       cfg.DocumentExtractBrain != nil,
		"VoiceBrain":                 cfg.VoiceBrain != nil,
		"WebhookRetry.Deliverer":     cfg.WebhookRetry.Deliverer != nil,
		"ProviderRuns.Registry":      cfg.ProviderRuns.Registry != nil,
		"ProviderRuns.Vault":         cfg.ProviderRuns.Vault != nil,
	}
}

// placedSchedules names the base worker schedules. Each declaration decides
// whether its cadence and dependencies permit placement.
func placedSchedules(cfg JobRunnerConfig) []*river.PeriodicJob {
	return slices.Concat(
		periodicFor(cfg, AssuranceSweepArgs{}),
		periodicFor(cfg, CloseDateSweepArgs{}),
		periodicFor(cfg, MeetingProfileRetractSweepArgs{}),
		periodicFor(cfg, TranscriptAudienceSweepArgs{}),
		periodicFor(cfg, PromiseKeptSweepArgs{}),
		periodicFor(cfg, FollowUpReconcileArgs{}),
		periodicFor(cfg, ForecastSnapshotSweepArgs{}),
		periodicFor(cfg, InitiativeEnrolmentSweepArgs{}),
		periodicFor(cfg, ReportScheduleSweepArgs{}),
		periodicFor(cfg, RiskVerdictSweepArgs{}),
		periodicFor(cfg, TimeScanArgs{}),
		periodicFor(cfg, VoiceBuildRetryArgs{}),
		periodicFor(cfg, AIBudgetResumeArgs{}),
		periodicFor(cfg, IdempotencyRetentionArgs{}),
		periodicFor(cfg, StoredObjectReapArgs{}),
		periodicFor(cfg, SuppressionJournalArgs{}),
		periodicFor(cfg, AgentTaskRetentionArgs{}),
		periodicFor(cfg, AIActivityReconcileArgs{}),
		periodicFor(cfg, AIActivityRetentionArgs{}),
		periodicFor(cfg, MailDraftRetentionArgs{}),
		periodicFor(cfg, RequestProofExpiryArgs{}),
		periodicFor(cfg, WaitingHorizonRefreshArgs{}),
		periodicFor(cfg, DealStandingSweepArgs{}),
		periodicFor(cfg, DealStandingDueSweepArgs{}),
		periodicFor(cfg, EvidenceAuthorshipArgs{}),
		periodicFor(cfg, ApprovalExpiryArgs{}),
		periodicFor(cfg, PastActivityClockRefoldArgs{}),
		periodicFor(cfg, ApprovalNoticeReconcileArgs{}),
		periodicFor(cfg, IntroExpiryArgs{}),
		periodicFor(cfg, ApprovalAutoApplyArgs{}),
		periodicFor(cfg, CaptureAutoEnrichSweepArgs{}),
		periodicFor(cfg, CaptureClassifyArgs{}),
		periodicFor(cfg, OwedVerdictArgs{}),
		periodicFor(cfg, CaptureEnrichArgs{}),
		periodicFor(cfg, CounterpartyVerdictArgs{}),
		periodicFor(cfg, CaptureRetentionArgs{}),
		periodicFor(cfg, ConfidentialityVerdictArgs{}),
		periodicFor(cfg, CaptureTraceSweepArgs{}),
		periodicFor(cfg, ChatClarificationSweepArgs{}),
		periodicFor(cfg, ChannelCredentialReapArgs{}),
		periodicFor(cfg, CapturedDealRefileSweepArgs{}),
		periodicFor(cfg, CompanyNamePromotionArgs{}),
		periodicFor(cfg, CaptureBackfillReconcileArgs{}),
		periodicFor(cfg, CaptureHistoryNarrowingArgs{}),
		periodicFor(cfg, BriefGenerateArgs{}),
		periodicFor(cfg, NotificationDigestArgs{}),
		periodicFor(cfg, WeeklyReviewGenerateArgs{}),
		periodicFor(cfg, GmailSyncArgs{}),
		periodicFor(cfg, GmailWatchArgs{}),
		periodicFor(cfg, GraphWatchArgs{}),
		periodicFor(cfg, AuthzDisagreementArgs{}),
	)
}
