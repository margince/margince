// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The voice-build job: the api enqueues one job per created build (inside
// the creating transaction, WithVoiceBuildEnqueue), the worker role claims
// the durable row and drives it snapshot → extract → evaluate → activate.
// The row owns its state: every model failure lands on the build as a
// deferred or failed status, never as a River retry loop.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/providerwait"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// VoiceBuildArgs names one build whose executor owns a session lease.
type VoiceBuildArgs struct {
	ProfileID   string `json:"profile_id"`
	BuildID     string `json:"build_id"`
	RequestedBy string `json:"requested_by"`
}

// Kind is the stable job identifier River persists in river_job.
func (VoiceBuildArgs) Kind() string { return "voice_build" }

// SessionLocked says the worker holds a session lease on the work for the run.
func (VoiceBuildArgs) SessionLocked() {}

// VoiceBuildRetryArgs schedules one deferred-build sweep: re-enqueue every
// budget-deferred build whose next attempt is due.
type VoiceBuildRetryArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (VoiceBuildRetryArgs) Kind() string { return "voice_build_retry" }

// FleetWide marks this a dispatcher: it enumerates and enqueues,
// and does no tenant work of its own (jobs.FleetWide).
func (VoiceBuildRetryArgs) FleetWide() {}

// voiceBuildDeferral is how long a budget-deferred build waits before the
// sweep re-offers it to the (possibly refreshed) budget window.
const voiceBuildDeferral = 6 * time.Hour

// voiceBuildTimeout is the reasoning behind voice_build's declared timeout: one
// builder call plus 15 evaluation drafts and 5 judge calls, each small, with
// validator retry headroom. It is still read at runtime for one thing only —
// reclaimAfter, the grace a replacement worker waits beyond the job's own wall
// clock — so it must not drift below what that wall clock actually is.
//
// api/jobs.yaml carries the value River is actually handed, so moving this
// number alone moves no wall clock; the declaration names this constant in its
// derived timeout and the job census keeps the two equal.
const voiceBuildTimeout = 10 * time.Minute

// The live voice_build row states the worker distinguishes when a claim is
// refused; a terminal row needs no further work.
const (
	voiceRowQueued   = "queued"
	voiceRowDeferred = "deferred"
	voiceRowRunning  = "running"
)

// voiceBuildInsertOpts is what one profile's build is queued with.
//
// ONE attempt, because api/jobs.yaml's fault block for voice_build says River
// is not this kind's retry mechanism: every model failure lands on the build
// row as deferred or failed, and voice_build_retry re-enqueues what is due. A
// second River attempt would re-spend the builder and judge calls for a build
// the worker already concluded.
func voiceBuildInsertOpts() *river.InsertOpts {
	return &river.InsertOpts{
		MaxAttempts: rowOwnedMaxAttempts,
	}
}

// WithVoiceBuildEnqueue makes createVoiceBuild queue the job through the
// insert-only runner inside the creating transaction (the api role never
// builds in-request — the worker role does).
func WithVoiceBuildEnqueue(inserter *jobs.Runner) Option {
	return func(s *Server, pool *pgxpool.Pool) {
		s.voiceHandlers = s.WithVoiceBuildEnqueue(func(ctx context.Context, tx pgx.Tx, build ai.VoiceBuild) error {
			actor, ok := principal.Actor(ctx)
			if !ok {
				return errors.New("compose: voice build enqueue without an acting principal")
			}
			return inserter.EnqueueTx(ctx, tx, VoiceBuildArgs{
				ProfileID:   build.ProfileID.String(),
				BuildID:     build.ID.String(),
				RequestedBy: actor.UserID.String(),
			}, voiceBuildInsertOpts())
		})
	}
}

// voiceBuildWorker drives one claimed build to a terminal state.
type voiceBuildWorker struct {
	pool  *pgxpool.Pool
	store *ai.VoiceStore
	users *identity.Service
	brain completer
	log   *slog.Logger
	now   func() time.Time
}

func newVoiceBuildWorker(pool *pgxpool.Pool, brain completer, log *slog.Logger) *voiceBuildWorker {
	return &voiceBuildWorker{
		pool: pool, store: ai.NewVoiceStore(InstallationDB(pool)), users: IdentityService(pool),
		brain: brain, log: log, now: time.Now,
	}
}

// voiceBuilder is the build's two principals: the agent derives and activates
// the voice under the requester's grants, and the system keeps the build row.
var voiceBuilder = colleagueJob{work: "agent:voice-builder", books: "system:voice_build"}

// reclaimAfter leaves a grace beyond the work timeout before a replacement
// worker may steal a running row from a dead one.
func (w *voiceBuildWorker) reclaimAfter() time.Duration { return voiceBuildTimeout + time.Minute }

// voiceBuildWorkerCtx binds the build's two principals on a context that already
// carries the installation's workspace,
// both for the requester: visibleProfile admits only the profile owner. work
// is nil when the requester left or lost their seat, and the build is then
// failed through books.
func voiceBuildWorkerCtx(ctx context.Context, users *identity.Service, args VoiceBuildArgs) (books, work context.Context, err error) {
	requester, err := ids.Parse(args.RequestedBy)
	if err != nil {
		return nil, nil, fmt.Errorf("voice_build: requester id: %w", err)
	}
	books, work, err = forColleague(principal.WithCorrelationID(ctx, ids.NewV7()), users, requester, voiceBuilder)
	if err != nil && !workRefused(err) {
		return nil, nil, err
	}
	return books, work, nil
}

func (w *voiceBuildWorker) Work(ctx context.Context, job *river.Job[VoiceBuildArgs]) error {
	// Into their own variables: voiceBuildWorkerCtx returns nils on an error,
	// and assigning over ctx would hand that nil to the fault below.
	bound := ctx
	books, work, err := voiceBuildWorkerCtx(bound, w.users, job.Args)
	if err != nil {
		return jobs.FaultContext(ctx, err)
	}
	ctx = books
	profileID, err := ids.Parse(job.Args.ProfileID)
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("voice_build: profile id: %w", err))
	}
	buildID, err := ids.Parse(job.Args.BuildID)
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("voice_build: build id: %w", err))
	}
	_, err = InstallationDB(w.pool).WithWorkLease(ctx, "voice_build", buildID, w.log, func(owned context.Context) error {
		return w.build(owned, workIn(owned, work), job, profileID, buildID)
	})
	return jobs.FaultContext(ctx, err)
}

// build keeps the row under ctx, the bookkeeping, and does the work under
// work. work is nil when the requester can no longer act.
func (w *voiceBuildWorker) build(ctx, work context.Context, job *river.Job[VoiceBuildArgs], profileID, buildID ids.UUID) error {
	input, claimed, err := w.store.ClaimBuild(ctx, profileID, buildID, w.reclaimAfter())
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("voice_build %s: claim: %w", job.Args.BuildID, err))
	}
	if !claimed {
		switch input.Build.Status {
		case voiceRowQueued, voiceRowDeferred, voiceRowRunning:
			// The row is still live but not claimable right now: a rival's
			// fresh claim, a deferred window that has not opened, or a dead
			// worker's row inside its reclaim grace. Succeeding here would
			// strand the build with no job left to work it — come back.
			return river.JobSnooze(2 * time.Minute)
		default:
			// Terminal — the row already owns its outcome.
			return nil
		}
	}
	claimedAt := claimTime(input)
	if work == nil {
		said := voiceCopyFor(identity.BaseLanguageForPrompt(ctx, w.pool))
		return jobs.FaultContext(ctx, w.fail(ctx, buildID, claimedAt, "internal",
			ai.SafeVoiceBuildFailure(apperrors.ErrNotFound, said.Lang())))
	}
	actor, ok := principal.Actor(work)
	if !ok {
		return errors.New("voice build has no requester")
	}
	language := actor.Locale
	if owner := input.Profile.OwnerID; owner != nil && owner.UUID != actor.UserID {
		member, err := authz.MemberPrincipal(ctx, w.users, owner.UUID)
		if err != nil {
			return err
		}
		lang, err := w.users.ReadingLanguage(ctx, member)
		if err != nil {
			return err
		}
		language = string(lang)
	}
	said := voiceCopyFor(language)
	if w.brain == nil {
		return jobs.FaultContext(ctx, w.fail(ctx, buildID, claimedAt, "model_unavailable",
			ai.VoiceBuildUnavailable(said.Lang())))
	}
	err = w.run(ctx, work, buildID, input, said)
	if err == nil {
		return nil
	}
	// The row already holds the outcome that stopped it, so nothing is written.
	if errors.Is(err, ai.ErrVoiceBuildNotRunning) {
		w.log.InfoContext(ctx, "voice build stopped running; the run ends", "build", buildID.String())
		return nil
	}
	if ai.IsDeferral(err) {
		terminal, cancel := terminalCtx(ctx)
		defer cancel()
		if deferErr := w.store.DeferBuild(terminal, buildID, claimedAt,
			voiceDeferralDetail(err),
			w.deferralDeadline(err)); deferErr != nil {
			return jobs.FaultContext(ctx, fmt.Errorf("voice_build %s: defer: %w", job.Args.BuildID, deferErr))
		}
		return nil
	}
	// The row carries only the safe detail; the OPERATOR needs the real
	// cause or a repeated invalid_output is undiagnosable from any log. A
	// request the provider refused is our own defect, so it is an error.
	if errors.Is(err, model.ErrRequestRejected) {
		w.log.ErrorContext(ctx, "voice build error", "build", buildID.String(), "err", err)
	} else {
		w.log.WarnContext(ctx, "voice build error", "build", buildID.String(), "err", err)
	}
	return jobs.FaultContext(ctx, w.fail(ctx, buildID, claimedAt, failureStatusCode(err), ai.SafeVoiceBuildFailure(err, said.Lang())))
}

// claimTime is the claim generation every terminal write fences on.
func claimTime(input ai.VoiceBuildInput) time.Time {
	if input.Build.StartedAt == nil {
		// ClaimBuild always stamps started_at; a nil here would only mean a
		// hand-edited row, and a zero fence simply never matches.
		return time.Time{}
	}
	return *input.Build.StartedAt
}

// predecessorWordCount reads the previous version's corpus size so the
// change timeline can record what a rebuild ADDED, not the whole corpus. A
// missing or malformed stats payload reads as zero — the delta then simply
// reports the full corpus, which is the pre-existing honest fallback.
func predecessorWordCount(predecessor *ai.VoiceProfileVersion) int {
	if predecessor == nil {
		return 0
	}
	words, ok := predecessor.StatsJSON["word_count"].(float64)
	if !ok {
		return 0
	}
	return int(words)
}

// evaluatedPredecessorVersion names the version the evaluation compared
// against, so activation can refuse a comparison that went stale mid-run.
func evaluatedPredecessorVersion(predecessor *ai.VoiceProfileVersion) int {
	if predecessor == nil {
		return 0
	}
	return predecessor.ProfileVersion
}

// voiceDeferralDetail is the line the build row shows while it waits: the
// reader needs to know whether to wait for a month or for the provider.
func voiceDeferralDetail(err error) string {
	if errors.Is(err, ai.ErrProviderDown) {
		return providerwait.Detail
	}
	return "The monthly AI budget is exhausted; the build resumes in the next window."
}

// deferralDeadline honors the router's exact retry moment when the
// error carries one; the fixed fallback serves only a bare sentinel.
func (w *voiceBuildWorker) deferralDeadline(err error) time.Time {
	if until, ok := ai.DeferredUntil(err); ok && until.After(w.now()) {
		return until
	}
	return w.now().Add(voiceBuildDeferral)
}

// advance records the next stage. A build that stopped running ends the run
// before its next model call. Any other failure to record is logged, and the
// run carries on: the stage is display state.
func (w *voiceBuildWorker) advance(ctx context.Context, buildID ids.UUID, claimedAt time.Time, stage string) error {
	err := w.store.SetBuildStage(ctx, buildID, claimedAt, stage)
	if errors.Is(err, ai.ErrVoiceBuildNotRunning) {
		return err
	}
	if err != nil {
		w.log.WarnContext(ctx, "voice build stage update failed", "build", buildID.String(), "err", err)
	}
	return nil
}

// run drives extract → evaluate → activate on a claimed build: the stages
// under books, the work under work. The completing write mints its detached
// context at write time. One minted before the model calls would carry a
// deadline the run already spent, and the build would sit running.
func (w *voiceBuildWorker) run(books, work context.Context, buildID ids.UUID, input ai.VoiceBuildInput, said voiceCopy) error {
	// The work's first act reads under the requester's grants. A requester who
	// may no longer read the profile never has their corpus sent to a model.
	var predecessor *ai.VoiceProfileVersion
	if active, ok, err := w.store.ActiveVersion(work, input.Profile.ID); err != nil {
		return err
	} else if ok {
		predecessor = &active
	}
	heldOut, buildSamples := splitVoiceHeldOut(input.Samples, input.Build.SourceHash)
	if err := w.advance(books, buildID, claimTime(input), "extract"); err != nil {
		return err
	}
	artifact, err := ai.DeriveVoice(work, said.Lang(), w.brain, input.Personality, input.Build.SourceHash, buildSamples)
	if err != nil {
		return err
	}
	if err := w.advance(books, buildID, claimTime(input), "evaluate"); err != nil {
		return err
	}
	evaluated, err := said.evaluateVoiceCandidate(work, w.brain, artifact, input.Personality, heldOut, predecessor)
	if err != nil {
		return err
	}
	// A corpus too small to hold anything out still owes the reader a line to
	// read. The draft is unscored and the version stays unevaluated; only the
	// screen gains something. Its failure is NOT the build's — the profile is
	// complete without it — so it is said out loud and the run carries on
	// rather than losing a built artifact to a missing illustration.
	if len(evaluated.SampleDrafts) == 0 {
		drafts, draftErr := demonstrationDraft(work, w.brain, artifact, input.Personality)
		if draftErr != nil {
			w.log.WarnContext(work, "voice demonstration draft failed",
				"build", buildID.String(), "err", draftErr)
		} else {
			evaluated.SampleDrafts = drafts
		}
	}
	corpusStats := ai.AnalyzeVoice(input.Samples)
	if err := w.advance(books, buildID, claimTime(input), "activate"); err != nil {
		return err
	}
	// The completing write must outlive a job timeout that fires mid-run: a
	// canceled work context must never strand a finished artifact unrecorded.
	terminal, cancel := terminalCtx(books)
	defer cancel()
	_, err = w.store.CompleteBuild(terminal, buildID, claimTime(input), ai.VoiceBuildOutcome{
		Language:     said.Lang(),
		Artifact:     artifact,
		Evaluation:   evaluated.Evaluation,
		SampleDrafts: evaluated.SampleDrafts,
		// Guidance and the stored stats read the WHOLE corpus, held-out
		// included — the nudge must never ask for a register the user
		// already supplied, and the profile screen counts everything.
		Guidance:             voiceGuidance(corpusStats),
		CorpusStats:          corpusStats,
		PredecessorWords:     predecessorWordCount(predecessor),
		EvaluatedPredecessor: evaluatedPredecessorVersion(predecessor),
		Classification:       evaluated.Classification,
		Action:               evaluated.Action,
		StatusCode:           evaluated.StatusCode,
		Reasons:              evaluated.Reasons,
		ModelProvider:        "routed",
		ModelName:            modelNameOrUnrecorded(artifact.ModelName),
	})
	return err
}

// fail records the terminal failure on the row; the job itself succeeds —
// the row owns retry policy, not River. The write runs on its own detached
// context so it lands even when the work context is already dead.
func (w *voiceBuildWorker) fail(ctx context.Context, buildID ids.UUID, claimedAt time.Time, statusCode, detail string) error {
	terminal, cancel := terminalCtx(ctx)
	defer cancel()
	if err := w.store.FailBuild(terminal, buildID, claimedAt, statusCode, detail); err != nil {
		return fmt.Errorf("voice_build %s: record failure: %w", buildID.String(), err)
	}
	w.log.WarnContext(ctx, "voice build failed", "build", buildID.String(), "status_code", statusCode, "detail", detail)
	return nil
}

// failureStatusCode maps a build error class onto the row vocabulary: a
// missing or unbound model lane is model_unavailable, malformed or
// unverifiable model output is invalid_output, everything else is internal.
func failureStatusCode(err error) string {
	// By sentinel and FIRST, because the fake's rejection is also a rejection:
	// its text matches the invalid_output markers below, and classifying an
	// installation with no provider as bad model output is what makes the row
	// say "try again" to somebody whose every retry is already failing.
	if errors.Is(err, ai.ErrUnconfiguredModel) {
		return "model_unavailable"
	}
	// Also by sentinel and before the markers, because both carry the
	// provider's own words: a lane that declined has no answer to give, and a
	// request it refused is our own fault whatever the vendor's sentence says.
	if errors.Is(err, model.ErrOutputWithheld) {
		return "model_unavailable"
	}
	if errors.Is(err, model.ErrRequestRejected) {
		return "internal"
	}
	text := err.Error()
	for _, marker := range []string{"no model path", "no bound", "not bound", "unbound"} {
		if strings.Contains(text, marker) {
			return "model_unavailable"
		}
	}
	for _, marker := range []string{"invalid JSON", "cited unknown sample", "is not verbatim", "output", "is empty"} {
		if strings.Contains(text, marker) {
			return "invalid_output"
		}
	}
	return "internal"
}

func modelNameOrUnrecorded(name string) string {
	if name == "" {
		return "unrecorded"
	}
	return name
}

// voiceBuildRetryWorker re-offers abandoned builds and due budget deferrals.
type voiceBuildRetryWorker struct {
	pool  *pgxpool.Pool
	store *ai.VoiceStore
	log   *slog.Logger
}

func (w *voiceBuildRetryWorker) Work(ctx context.Context, _ *river.Job[VoiceBuildRetryArgs]) error {
	due, enumErr := w.store.DueDeferredBuilds(ctx)
	for _, ref := range due {
		if ref.RequestedBy == nil {
			// The requester was deleted (ON DELETE SET NULL): nobody can own
			// this run anymore — the row stays deferred and visible rather
			// than running under an unattributable principal.
			w.log.WarnContext(ctx, "voice build skipped: requester deleted", "build", ref.BuildID.String())
			continue
		}
		if err := dispatchOne(ctx, w.pool, VoiceBuildArgs{
			ProfileID:   ref.ProfileID.String(),
			BuildID:     ref.BuildID.String(),
			RequestedBy: ref.RequestedBy.String(),
			// voice_build declares opts_owner: caller, so the opts are passed
			// in and the tag is added to a COPY of them here. It never goes
			// into voiceBuildInsertOpts, which the user-initiated build path
			// shares: a build someone asked for is not one workspace's share
			// of a fleet pass, and counting it as one is precisely what the
			// tag exists to prevent.
		}, voiceBuildInsertOpts()); err != nil {
			w.log.WarnContext(ctx, "voice build retry enqueue failed", "build", ref.BuildID.String(), "err", err)
		}
	}
	return jobs.FaultContext(ctx, enumErr)
}
