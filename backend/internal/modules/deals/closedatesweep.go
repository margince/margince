// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The nightly corrector estimates missing or overdue dates and lowers forecast
// confidence on quiet deals. A recorded future date remains unchanged.
// Every applied change produces
// the morning receipt: the deal's owner is shown what moved and why,
// with a Put back that restores the audit row's before-image. A rep who
// does not want this sets their close-date autonomy to manual or veto
// and the sweep leaves their deals alone.
//
// Follows the retention evaluator's shape: one pass over every live
// workspace, one audited transaction per corrected deal.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/baselanguage"
)

// closeDateBatch bounds how many deals one workspace pass corrects — a
// first run against a migrated backlog drains over successive nights.
const closeDateBatch = 200

// CloseDateCorrector drives the sweep; the worker ticks it nightly.
type CloseDateCorrector struct {
	language baselanguage.Resolver
	said     quietCopy
	// db binds the workspace this store runs for (ADR-0091 §9 step 3).
	db       *database.DB
	policy   CorrectionPolicy
	reviewer QuietReviewReader
	progress BuyerProgressReader
	log      *slog.Logger
	// now is the corrector's clock, and SetClock overrides it. The proposed
	// date is computed from "today", so only this lets a test run TOMORROW's pass.
	now func() time.Time
	// installation answers which zone this sweep computes its dates in. A
	// close date is a DATE, so the zone decides which day a deal is late on.
	installation Installation
}

// NewCloseDateCorrector assembles the sweep over the pool it reads through, the
// policy that says whose deals it may correct unasked, and the seam that
// answers which zone its dates are computed in.
func NewCloseDateCorrector(db *database.DB, policy CorrectionPolicy, reviewer QuietReviewReader,
	progress BuyerProgressReader, log *slog.Logger, inst Installation,
) *CloseDateCorrector {
	return &CloseDateCorrector{
		db: db, policy: policy, reviewer: reviewer, progress: progress, log: log,
		now: time.Now, installation: inst.orRefusing(),
	}
}

// SetClock overrides the "today" the sweep's assessment uses and returns the
// corrector. The candidate query keeps the database clock. Its window reaches
// 60 days ahead, so a test clock a day or two ahead changes which deals are
// flagged, never which are looked at.
func (c *CloseDateCorrector) SetClock(clock func() time.Time) *CloseDateCorrector {
	c.now = clock
	return c
}

// SweepWorkspace is one close-date hygiene pass over the workspace already
// bound in ctx. The fleet fan-out lives in the job layer: each workspace gets
// its own job row, so a failed pass is a failed row rather than a log line
// inside a run River recorded as completed.
func (c *CloseDateCorrector) SweepWorkspace(ctx context.Context) error {
	runner := *c
	runner.said = quietCopyFor(string(c.language.Resolve(ctx)))
	return runner.sweepWorkspace(ctx)
}

// closeDateCandidate is one open deal the SQL pre-filter surfaced; the
// pure §11 assessment decides the truth in Go.
type closeDateCandidate struct {
	id             ids.DealID
	name           string
	createdAt      time.Time
	lastActivityAt *time.Time
	seatTouch      *time.Time
	waitUntil      *time.Time
	meetingAhead   bool
	expectedClose  *time.Time
	provisional    bool
	pipelineID     ids.PipelineID
	// ownerID is whose deal it is, for the policy that says whether the sweep
	// may correct it unasked. Nil where nobody owns it.
	ownerID *ids.UUID
	// override and overrideBy are the deal's own probability columns;
	// stageProbability is its stage's.
	override         *int
	overrideBy       *string
	stageProbability int
	remainingOpen    int
	stageID          ids.UUID
	// horizonDays is the SilentCloseDays the assessment capped its estimate
	// at. The write asks the setting again.
	horizonDays int
	written     dateWriter
	// restsOnProgress is CloseDateHygiene.OnCustomerProgress for this write.
	restsOnProgress bool
}

// winProbability is the candidate's effective probability and its source.
func (c closeDateCandidate) winProbability() (int, Source) {
	return EffectiveWinProbability(c.override, c.overrideBy, c.stageProbability)
}

// sweepWorkspace walks one pass's FROZEN membership, page by page, from
// wherever the last attempt durably reached.
//
// The old shape re-read the live deal table each night — the oldest 200 rows the
// pre-filter admitted — and because a corrected deal stays eligible, that was
// the same 200 rows every time. A workspace with more eligible deals never
// reached the rest of them, and nothing recorded that it had not.
//
// Now membership is decided once (startRun) and the pass drains it: each page
// asks for the members that are still unsettled, so settling one is what moves
// the walk forward. Two consequences the old shape could not offer — a pass
// interrupted by the worker's 5-minute deadline RESUMES rather than restarting
// at the first row, and a run can say how much of its own set it covered.
func (c *CloseDateCorrector) sweepWorkspace(ctx context.Context) error {
	now := c.now().UTC()
	var tzName string
	var run *CloseDateRun

	if err := c.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		if tzName, err = c.installation.TimezoneApplied(ctx, tx); err != nil {
			return fmt.Errorf("read the installation's timezone: %w", err)
		}
		loc, err := installationZone(tzName)
		if err != nil {
			return err
		}
		asOf := storekit.WorkspaceDay(now, loc)

		// A pass already open for this local day is resumed, not duplicated:
		// the retry after a worker deadline is the same pass continuing. No
		// such pass is the ordinary first run of the day, not a fault.
		run, err = c.openRun(ctx, tx)
		if errors.Is(err, apperrors.ErrNotFound) {
			run, err = c.startRun(ctx, tx, asOf, tzName)
		}
		return err
	}); err != nil {
		// Another worker opened the pass between this one finding none and
		// trying to start it. The winner walks the set and the next tick
		// resumes it, so there is nothing for this tick to do and nothing
		// wrong to report.
		if errors.Is(err, errPassAlreadyOpen) {
			return nil
		}
		return err
	}

	loc, err := installationZone(tzName)
	if err != nil {
		return err
	}

	bounds, err := c.passBounds(ctx)
	if err != nil {
		return err
	}
	velocities := map[ids.PipelineID]closeDatePace{}
	for {
		var page []closeDateCandidate
		var members []closeDateMember
		if err := c.db.Tx(ctx, func(tx pgx.Tx) error {
			var err error
			page, members, err = c.nextMembers(ctx, tx, run.ID, closeDateBatch)
			return err
		}); err != nil {
			return err
		}
		if len(members) == 0 {
			break
		}
		live := make(map[ids.DealID]closeDateCandidate, len(page))
		for _, cand := range page {
			live[cand.id] = cand
		}
		for _, m := range members {
			outcome, settleErr := c.settleMember(ctx, live, m, velocities, bounds, now, loc, run.ID)
			if settleErr != nil {
				// One deal's failure is that deal's outcome, not the end of the
				// pass. Recording it and walking on is what keeps a single bad
				// row from starving every deal behind it — the same starvation
				// in a different disguise. The run ends incomplete, and the
				// receipt can name what it could not finish.
				c.log.WarnContext(ctx, "close-date sweep could not settle a deal",
					"deal_id", m.dealID, "run_id", run.ID, "error", settleErr)
				outcome = closeDateMemberFailed
			}
			if err := c.db.Tx(ctx, func(tx pgx.Tx) error {
				return c.settle(ctx, tx, run.ID, m, outcome)
			}); err != nil {
				return err
			}
		}
	}

	return c.db.Tx(ctx, func(tx pgx.Tx) error {
		return c.finishRun(ctx, tx, run.ID)
	})
}

// settleMember assesses one frozen member and reports the outcome its row
// should carry. A member whose deal has closed or been archived since the freeze
// is skipped — it stays in the ledger with a reason rather than vanishing from
// the denominator.
func (c *CloseDateCorrector) settleMember(
	ctx context.Context, live map[ids.DealID]closeDateCandidate, m closeDateMember,
	velocities map[ids.PipelineID]closeDatePace, bounds closeDateBounds, now time.Time, loc *time.Location, runID ids.UUID,
) (string, error) {
	if m.gone {
		return closeDateMemberSkipped, nil
	}
	cand, ok := live[m.dealID]
	if !ok {
		return closeDateMemberSkipped, nil
	}
	velocity, known := velocities[cand.pipelineID]
	if !known {
		var err error
		if velocity, err = c.stageVelocityDays(ctx, cand.pipelineID); err != nil {
			return "", fmt.Errorf("stage velocity for pipeline %s: %w", cand.pipelineID, err)
		}
		velocities[cand.pipelineID] = velocity
	}
	cand.horizonDays = bounds.horizonDays
	hygiene, err := c.assess(ctx, cand, velocity, bounds, now, loc)
	if err != nil {
		return "", fmt.Errorf("close-date assessment of %s: %w", cand.id, err)
	}
	// The outcome is whatever correct actually DID — see closeDateOutcome. A
	// tier that decided to act and then wrote nothing (the switch off, or the
	// deal already holding what it proposed) settles as checked, so the run's
	// counters never claim a correction that did not reach a deal.
	outcome, err := c.correct(ctx, cand, hygiene, velocity, now, loc, runID)
	if err != nil {
		return "", fmt.Errorf("close-date correction on %s: %w", cand.id, err)
	}
	return outcome, nil
}

// assess applies §11 to one candidate. The sweep and the preview share it.
func (c *CloseDateCorrector) assess(
	ctx context.Context, cand closeDateCandidate, pace closeDatePace, bounds closeDateBounds, now time.Time, loc *time.Location,
) (CloseDateHygiene, error) {
	probability, _ := cand.winProbability()
	in := CloseDateInput{
		Status:              string(DealOpen),
		ExpectedClose:       cand.expectedClose,
		CreatedAt:           cand.createdAt,
		LastActivityAt:      cand.lastActivityAt,
		WaitUntil:           cand.waitUntil,
		MeetingAhead:        cand.meetingAhead,
		SeatTouch:           cand.seatTouch,
		StageWinProbability: cand.stageProbability,
		RemainingOpenStages: cand.remainingOpen,
		Likely:              probability >= bounds.likelyThreshold,
		StageVelocityDays:   pace.days,
		EstimateHorizonDays: bounds.horizonDays,
		Provenance:          closeDateProvenance(cand.provisional, cand.expectedClose, cand.written),
	}
	if in.Provenance == CloseDateMachineEstimated && cand.written.at != nil && cand.expectedClose != nil &&
		CloseIsOverdue(*cand.expectedClose, now, loc) {
		if err := c.db.Tx(ctx, func(tx pgx.Tx) error {
			var err error
			in.CustomerMoved, err = c.progress.CustomerMovedSince(ctx, tx, cand.id, *cand.written.at, now)
			return err
		}); err != nil {
			return CloseDateHygiene{}, fmt.Errorf("deals: reading the customer's progress: %w", err)
		}
	}
	return CloseDateAssessment(in, now, loc), nil
}

// closeDateBounds are the settings one pass reads once and judges every deal by.
type closeDateBounds struct {
	likelyThreshold int
	horizonDays     int
}

func (c *CloseDateCorrector) passBounds(ctx context.Context) (closeDateBounds, error) {
	likely, err := c.policy.LikelyThreshold(ctx)
	if err != nil {
		return closeDateBounds{}, err
	}
	var horizon int
	if err := c.db.Tx(ctx, func(tx pgx.Tx) error {
		var readErr error
		horizon, readErr = config.StoredApplyTx(ctx, tx, config.Bound(ctx), SilentCloseDays)
		return readErr
	}); err != nil {
		return closeDateBounds{}, fmt.Errorf("deals: reading the silent close days the estimate stops at: %w", err)
	}
	return closeDateBounds{likelyThreshold: likely, horizonDays: horizon}, nil
}

type closeDatePace struct {
	days     float64
	wonDeals int
}

// stageVelocityDays is §11's experience-informed pace: the workspace
// median duration of completed stage stints across won deals of the
// pipeline. Below the CLOSE_DATE_MIN_HISTORY floor the observation is
// insufficient evidence, so the fold leaves the date unchanged.

func (c *CloseDateCorrector) stageVelocityDays(ctx context.Context, pipelineID ids.PipelineID) (closeDatePace, error) {
	var wonDeals int
	var medianSeconds *float64
	err := c.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			WITH stints AS (`+wonStintsSQL+`)
			SELECT count(DISTINCT deal_id), percentile_cont(0.5) WITHIN GROUP (ORDER BY secs)
			FROM stints`, pipelineID).Scan(&wonDeals, &medianSeconds)
	})
	if err != nil {
		return closeDatePace{}, err
	}
	if wonDeals < CloseDateMinHistory || medianSeconds == nil || *medianSeconds <= 0 {
		return closeDatePace{}, nil
	}
	return closeDatePace{days: *medianSeconds / 86400, wonDeals: wonDeals}, nil
}

// apply runs one tier's write shape: re-verify the deal is still open
// and live under a row lock, patch it, audit with the exact before/after
// diff (the reversibility the 🟢 tier promises), and emit deal.updated —
// all in one transaction. Returns the row's post-write version so a 🟡
// staging can bind to exactly what the human will see.
// Returns the row's post-write version and whether a domain write actually
// happened — the caller records the latter in the run's ledger, because a tier
// that decided to correct and then wrote nothing must not be counted as one.
func (c *CloseDateCorrector) apply(ctx context.Context, cand closeDateCandidate, correction string, evidence CorrectionEvidence, runID ids.UUID, build func(*storekit.Patch, lockedDeal), extra map[string]any, missed bool) (bool, error) {
	var version int64
	var wrote bool
	err := c.db.Tx(ctx, func(tx pgx.Tx) error {
		// The owner first, before any row lock: the bind waits for
		// authorization changes, and removing a member locks the deals that
		// member owns. Their grants and switch as they stand now stop a write
		// a suspension, lost role or switch turned off since the page forbids.
		actor, mayWrite, err := c.ownerAllows(ctx, tx, cand.ownerID)
		if err != nil {
			return err
		}
		// The candidate scan and this write are separate transactions:
		// a deal closed or archived in between must not be re-dated.
		lock, err := storekit.LockRow(ctx, tx, dealTable, cand.id.UUID, storekit.LiveOnly)
		if errors.Is(err, apperrors.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		row, err := readLockedDeal(ctx, tx, cand.id)
		if err != nil {
			return err
		}
		if DealStatus(row.status) != DealOpen {
			return nil
		}
		version = row.version
		if !mayWrite {
			return nil
		}
		// A deal edited or handed over since the page was read waits for the
		// next pass to judge it again. So does a changed horizon.
		if same, err := cand.stillAssessed(ctx, tx, row); err != nil || !same {
			return err
		}
		if stands, err := c.evidenceStands(ctx, tx, cand); err != nil || !stands {
			return err
		}
		// The kill switch is read here rather than once per pass. An operator
		// who switches maintenance off mid-sweep stops the next deal's write.
		// A halted write is not a failure; the pass carries on assessing.
		on, err := maintenanceMayWrite(ctx, tx)
		if err != nil {
			return err
		}
		if !on {
			return nil
		}
		patch := storekit.NewPatch()
		build(patch, row)
		if missed {
			if asked, err := missedEstimateAsked(ctx, tx, cand.id, evidence.StandingCloseDate, cand.ownerID); err != nil || asked {
				return err
			}
		} else if patch.Empty() {
			// The tier fired but the deal already holds everything it proposes —
			// a quiet deal re-flagged on a night its velocity date has not moved.
			// There is no write to make, and no audit row or event to raise about
			// one.
			return nil
		}
		auditEvidence := map[string]any{CloseDateCorrectionKind: correction}
		maps.Copy(auditEvidence, extra)
		changedFields := map[string]any{CloseDateCorrectionKind: correction}
		maps.Copy(changedFields, extra)
		if _, err := commitCorrection(actor, tx, lock, correctionWrite{
			deal: cand.id, correction: correction, patch: patch, auditEvidence: auditEvidence,
			changedFields: changedFields, evidence: evidence, runID: &runID,
		}); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT version FROM deal WHERE id = $1`, cand.id).Scan(&version); err != nil {
			return err
		}
		wrote = true
		return nil
	})
	return wrote, err
}

func dateString(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}

// ownerAllows binds who a correction on a deal writes as, and reports whether
// it may write. An owned deal is written by the owner's agent, with the
// owner's grants and close-date switch as they stand in tx. An owner who left,
// lost the deal grant or switched corrections off answers false.
//
// An unowned deal has nobody to ask and nobody to leave alone, so the sweep
// writes it as itself. A date nobody maintains is the one that goes stale.
func (c *CloseDateCorrector) ownerAllows(ctx context.Context, tx pgx.Tx, owner *ids.UUID) (context.Context, bool, error) {
	if owner == nil {
		return ctx, true, nil
	}
	actor, held, err := actAsOwnerNow(ctx, tx, c.policy.ActForOwner(*owner), requireDealUpdate)
	if err != nil || !held {
		return nil, false, err
	}
	allowed, err := c.policy.CorrectsWithoutAsking(actor, tx, *owner)
	if err != nil || !allowed {
		return nil, false, err
	}
	return actor, true, nil
}

// sameOwner reports whether a deal is still held by the member the candidate
// page named. Both sides are nullable, since owner_id is ON DELETE SET NULL,
// and two unowned deals have the same owner.
func sameOwner(before, now *ids.UUID) bool {
	if before == nil || now == nil {
		return before == nil && now == nil
	}
	return *before == *now
}

// WithBaseLanguage resolves the language before recording a shared correction.
func (c *CloseDateCorrector) WithBaseLanguage(language baselanguage.Resolver) *CloseDateCorrector {
	configured := *c
	configured.language = language
	return &configured
}
