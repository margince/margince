// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The product calls that depend on how the nightly passes are wired sit here.
// Carrying the replay to another version of the product starts with this file.

import (
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func replayLog(t *testing.T) *slog.Logger {
	return slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelWarn}))
}

// sweepCloseDates runs the close-date sweep as it would run at the given time.
func (r *replayRun) sweepCloseDates(at time.Time) {
	r.t.Helper()
	corrector := NewCloseDateCorrector(r.e.Pool, replayLog(r.t)).SetClock(func() time.Time { return at })
	if err := corrector.SweepWorkspace(principal.SystemActing(r.e.Admin(), closeDateSweepActor)); err != nil {
		r.t.Fatalf("close-date sweep: %v", err)
	}
}

// night runs one night's passes in the order the product runs them.
func (r *replayRun) night(at time.Time) {
	r.t.Helper()
	r.refreshMailbox(at)
	clock := func() time.Time { return at }
	r.sweepCloseDates(at)
	system := principal.SystemActing(r.e.Admin(), closeDateSweepActor)
	closer := newSilentDealCloser(r.e.Pool, replayLog(r.t))
	closer.now = clock
	if _, err := closer.CloseWorkspace(system); err != nil {
		r.t.Fatalf("silent close: %v", err)
	}
	pass := newDealVerdictPass(r.e.Pool, dealVerdictRefs(r.t, r.lane), r.topics, replayLog(r.t))
	pass.now = clock
	if err := pass.RunWorkspace(system, &processorReport{}); err != nil {
		r.t.Fatalf("verdict pass: %v", err)
	}
	r.assure(r.e.Pool, clock)
}

func (r *replayRun) assure(pool *pgxpool.Pool, clock func() time.Time) {
	r.t.Helper()
	worker := &assuranceRunWorker{sweep: &assuranceSweepWorker{
		pool: pool, now: clock, log: replayLog(r.t), activities: activities.NewStore(InstallationDB(pool)),
	}}
	job := &river.Job[AssuranceRunArgs]{Args: AssuranceRunArgs{RequestedBy: r.e.Rep1.String()}}
	if err := worker.Work(boundBackground(r.t), job); err != nil {
		r.t.Fatalf("assurance check: %v", err)
	}
}

// seedLedger records the criteria the buyer's mail meets, standing in for the
// evidence pass that reads mail before the verdict does.
func (r *replayRun) seedLedger(proposals []replayProposal) {
	r.t.Helper()
	for _, proposal := range proposals {
		for label, quote := range proposal.Criteria {
			r.recordMet(r.criteria[label], r.mails[proposal.Cite], replayDated(quote, r.today))
		}
	}
}

func (r *replayRun) recordMet(criterion, activity, quote string) {
	r.t.Helper()
	criterionID, err := ids.ParseAs[ids.ExitCriterionKind](criterion)
	if err != nil {
		r.t.Fatal(err)
	}
	confidence := 0.9
	if _, err := r.e.Deals.RecordStageEvidence(r.e.Admin(), deals.EvidenceInput{
		DealID: ids.From[ids.DealKind](r.deal), CriterionID: criterionID,
		SourceType: deals.SourceActivity, SourceID: ids.MustParse(activity), Snippet: &quote,
		AuthorSide: deals.AuthorBuyer, Commitment: deals.CommitmentAgreed, Met: true,
		Confidence: &confidence, ObservedAt: r.seen, ExtractedBy: stageEvidenceExtractedBy,
	}); err != nil {
		r.t.Fatalf("recording stage evidence: %v", err)
	}
}

// weighedBy is what one correction rests on, as this version reads it.
func (r *replayRun) weighedBy(change string) deals.WeighedEvidence {
	r.t.Helper()
	tx, err := integration.OwnerConn(r.t).Begin(r.t.Context())
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(r.t.Context()); err != nil {
			r.t.Error(err)
		}
	}()
	if _, err := tx.Exec(r.t.Context(), `DELETE FROM deal_correction WHERE deal_id = $1 AND id <> $2`, r.deal, change); err != nil {
		r.t.Fatal(err)
	}
	weighed, err := deals.EvidenceWeighed(r.t.Context(), tx, ids.From[ids.DealKind](r.deal), deals.VerdictProbabilityCorrection)
	if err != nil {
		r.t.Fatal(err)
	}
	return weighed
}
