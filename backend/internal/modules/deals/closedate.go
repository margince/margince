// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Close-date hygiene (formulas-and-rules §11, DECISIONS A6): the
// deterministic assessment of an open deal's expected_close_date —
// overdue / missing / unrealistic flags, the activity- and
// experience-informed replacement date, and the A6 hybrid risk tier
// that decides whether the replacement is final (🟢), provisional (🟡),
// or a downgrade of a deal that has gone quiet (🔻). Pure over its
// inputs + clock, so a fixed test clock reproduces every branch.

import (
	"math"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/closerisk"
)

// §11 tunables (spec parameter-registry names).
const (
	// CloseDateUnrealisticSoonDays is CLOSE_DATE_UNREALISTIC_SOON_DAYS:
	// an early-stage deal cannot honestly claim to close within it.
	CloseDateUnrealisticSoonDays = 7
	// CloseDateMinHistory is CLOSE_DATE_MIN_HISTORY: won deals required
	// before observed stage pace may support a replacement date.
	CloseDateMinHistory = 20
	// CloseDateAutoApplyEnabled is CLOSE_DATE_AUTOAPPLY, which selects whether
	// a clearly-overdue early-stage date is replaced on the spot (🟢) or left
	// for the human to correct on the 🟡 card.
	//
	// It no longer decides whether the replacement is FINAL. Both tiers write a
	// provisional date and raise the confirm, because both write the same
	// stage-velocity estimate — see CloseDateActionAutoApply in the sweep. The
	// operational stop is deals.MaintenanceWritesEnabled, which is a live
	// setting rather than this compile-time constant.
	CloseDateAutoApplyEnabled = true

	// unrealisticSoonMaxProb bounds the §11 unrealistic_soon flag: at or
	// above 40% the stage is close enough that a near date is credible.
	unrealisticSoonMaxProb = 40
	// lateStageMinProb: at or above it the date is forecast-bearing, so a
	// machine never finalizes it.
	lateStageMinProb = 50
)

// CloseDateFlag is one §11 hygiene finding.
type CloseDateFlag string

const (
	CloseDateOverdue          CloseDateFlag = "overdue"
	CloseDateMissing          CloseDateFlag = "missing"
	CloseDateUnrealisticSoon  CloseDateFlag = "unrealistic_soon"
	CloseDateUnrealisticStale CloseDateFlag = "unrealistic_stale"
	// CloseDateBeyondHorizon is a machine estimate further out than an
	// estimate may now reach.
	CloseDateBeyondHorizon CloseDateFlag = "estimate_beyond_horizon"
)

// CloseDateAction is the A6 hybrid tier chosen for a flagged deal.
type CloseDateAction string

const (
	CloseDateActionAutoApply          CloseDateAction = "auto_apply"
	CloseDateActionProvisionalConfirm CloseDateAction = "provisional_confirm"
	CloseDateActionDowngradeAndReview CloseDateAction = "downgrade_and_review"
)

// CloseDateInput is everything §11 reads about one deal.
type CloseDateInput struct {
	Status         string
	ExpectedClose  *time.Time // date-granular, like the column
	CreatedAt      time.Time
	LastActivityAt *time.Time
	// SeatTouch is SeatTouchSQL for the deal, read with LastActivityAt.
	SeatTouch *time.Time
	WaitUntil *time.Time
	// MeetingAhead is MeetingAheadSQL for the deal, read with LastActivityAt.
	MeetingAhead bool

	// StageWinProbability drives the unrealistic_soon and late-stage
	// judgments; RemainingOpenStages the replacement-date horizon.
	StageWinProbability int
	RemainingOpenStages int

	// Likely: the deal's probability is at or above the Likely threshold, so
	// it counts in full in the forecast a leader is staking on.
	Likely bool

	// StageVelocityDays is the workspace-observed median days-per-stage
	// for won deals in the deal's pipeline; zero means insufficient evidence.
	StageVelocityDays float64
	// EstimateHorizonDays is the furthest ahead an estimated date may land:
	// the installation's SilentCloseDays. A deal silent that long is closed as
	// lost. A guess further out would keep it off the overdue views for longer
	// than a silent deal may stay open.
	EstimateHorizonDays int

	Provenance DateProvenance
	// CustomerMoved: the customer moved the deal after the estimate was set.
	// Read only for an expired machine estimate.
	CustomerMoved bool
}

// CloseDateHygiene is the §11 per-deal output.
type CloseDateHygiene struct {
	Flags   []CloseDateFlag
	Flagged bool
	// ProposedClose retains a valid date or estimates a missing/overdue one;
	// nil when nothing is flagged.
	ProposedClose *time.Time
	Action        CloseDateAction
	// Provisional: the written date is a guess a human must confirm — the
	// deal stays out of Commit/Best-case until then.
	Provisional bool
	// Downgrade: the deal has gone quiet; its owner is asked whether it is
	// still alive instead of the date being pushed optimistically forward.
	Downgrade bool
	// MissedEstimate: an estimate ran out with nothing from the customer. No
	// new date is written, and the owner is asked once.
	MissedEstimate bool
	// OnCustomerProgress: an expired estimate is replaced only because the
	// customer moved the deal, so the write reads that again.
	OnCustomerProgress bool
}

// CloseDateAssessment evaluates §11 for one deal at one instant. "Today"
// buckets in the workspace zone (data-semantics §2 r4); everything else
// is date arithmetic on that day.
func CloseDateAssessment(in CloseDateInput, now time.Time, workspaceTZ *time.Location) CloseDateHygiene {
	if in.Status != "open" {
		return CloseDateHygiene{} // won/lost deals are never flagged
	}
	today := dateAt(now, workspaceTZ)

	findings := closeDateFindings{
		stalled: IsStalled(in.Status, in.CreatedAt, in.LastActivityAt, in.SeatTouch, in.WaitUntil, in.MeetingAhead, now),
		paused:  in.WaitUntil != nil && now.Before(*in.WaitUntil),
	}

	var out CloseDateHygiene
	if in.ExpectedClose == nil {
		findings.missing = true
		out.Flags = append(out.Flags, CloseDateMissing)
	} else {
		expected := dateOnly(*in.ExpectedClose)
		findings.overdue = CloseIsOverdue(*in.ExpectedClose, now, workspaceTZ)
		if findings.overdue {
			out.Flags = append(out.Flags, CloseDateOverdue)
		}
		// A pause is the customer's own timing, so it is left to stand.
		findings.beyondHorizon = in.Provenance == CloseDateMachineEstimated && !findings.paused &&
			expected.After(today.AddDate(0, 0, max(7, in.EstimateHorizonDays)))
		if findings.beyondHorizon {
			out.Flags = append(out.Flags, CloseDateBeyondHorizon)
		}
		// The soon window judges a CLAIMED FUTURE date; a past one already
		// reads overdue — §11's own worked example treats an overdue
		// early-stage (20%) deal as clear_overdue, i.e. the 🟢 tier.
		findings.unrealisticSoon = !findings.overdue &&
			!expected.After(today.AddDate(0, 0, CloseDateUnrealisticSoonDays)) &&
			in.StageWinProbability < unrealisticSoonMaxProb
		if findings.unrealisticSoon {
			out.Flags = append(out.Flags, CloseDateUnrealisticSoon)
		}
		// unrealistic_stale rides is_stalled, so a non-null future
		// wait_until suppresses it (an explicitly-paused deal is not
		// "gone dark") — but never the overdue flag above.
		if findings.stalled && !expected.After(today.AddDate(0, 0, StalledThresholdDays)) {
			out.Flags = append(out.Flags, CloseDateUnrealisticStale)
		}
	}
	out.Flagged = len(out.Flags) > 0
	if !out.Flagged {
		return out
	}

	if findings.overdue && in.Provenance == CloseDateMachineEstimated && !in.CustomerMoved {
		missed := dateOnly(*in.ExpectedClose)
		out.ProposedClose, out.Action = &missed, CloseDateActionDowngradeAndReview
		out.Downgrade, out.MissedEstimate = true, true
		return out
	}

	out.OnCustomerProgress = findings.overdue && in.Provenance == CloseDateMachineEstimated

	var proposed time.Time
	// Quietness changes confidence, not an already recorded future date.
	if in.ExpectedClose != nil && !findings.overdue && !findings.beyondHorizon {
		proposed = dateOnly(*in.ExpectedClose)
	} else {
		proposed = proposedCloseDate(today, in.RemainingOpenStages, in.StageVelocityDays, in.EstimateHorizonDays)
		if proposed.IsZero() {
			return out
		}
	}
	out.ProposedClose = &proposed
	out.Action = closeDateAction(findings, in, CloseDateAutoApplyEnabled)
	out.Downgrade = out.Action == CloseDateActionDowngradeAndReview
	// Only a replacement is an estimate; retaining a human date cannot make it provisional.
	out.Provisional = findings.overdue || findings.missing || findings.beyondHorizon
	return out
}

// closeDateFindings are the §11 predicates the tier policy folds over.
type closeDateFindings struct {
	stalled         bool
	paused          bool // future wait_until: explicitly deferred, not gone dark
	overdue         bool
	missing         bool
	unrealisticSoon bool
	beyondHorizon   bool
}

// closeDateAction is the DECISIONS A6 hybrid policy fold, parameterized
// on the CLOSE_DATE_AUTOAPPLY switch so both positions are testable.
func closeDateAction(f closeDateFindings, in CloseDateInput, autoApply bool) CloseDateAction {
	if f.stalled {
		// Gone dark: never push the date forward on a deal nobody is
		// touching — that is how zombie deals stay forecast-fresh.
		return CloseDateActionDowngradeAndReview
	}
	// §11 edge case: a paused deal (future wait_until) is not "gone dark",
	// but its past date is corrected on the 🟡 path — the customer said
	// wait, so a stage-velocity guess is never silently finalized.
	clearOverdue := f.overdue && !f.missing && !f.unrealisticSoon
	lateStage := in.StageWinProbability >= lateStageMinProb
	if autoApply && clearOverdue && !f.paused && !in.Likely && !lateStage {
		return CloseDateActionAutoApply
	}
	return CloseDateActionProvisionalConfirm
}

// A missing or overdue date gets whole weeks of observed remaining-stage pace,
// at least seven days and at most horizonDays. The cap stops a median inflated
// by long stints from inventing a date years ahead. The caller requires
// observed pace.
func proposedCloseDate(today time.Time, remainingOpenStages int, velocityDays float64, horizonDays int) time.Time {
	if velocityDays <= 0 {
		return time.Time{}
	}
	days := math.Ceil(float64(StagesToGo(remainingOpenStages))*velocityDays/7) * 7
	return today.AddDate(0, 0, max(7, int(min(days, float64(horizonDays)))))
}

// StagesToGo is how many stage-worths of pace the guess is built from: the
// deal's remaining open stages, and never fewer than one — a deal sitting in
// the last open stage still needs time to clear it.
//
// The rejection memory keys on this same number rather than on the date it
// produces, so the clamp has to be one function: were it spelled twice, deals
// with zero and one stage left would be offered the identical date while
// counting as different questions, and a rep's refusal of one would be
// forgotten the moment the other came round.
func StagesToGo(remainingOpenStages int) int {
	return max(1, remainingOpenStages)
}

// CloseIsOverdue answers whether an expected close date has passed, and it is
// the ONE place that comparison is made.
//
// A close date is a calendar date a human picked, so "has it passed" is a
// question about the day it is where they work — the INSTALLATION's zone, not
// the server's. Asked in UTC by a caller east of it, a date that is yesterday
// locally is still today, and the same record then reads overdue on the deal
// and on time in the tool that re-derived it — for the whole working morning,
// every day.
//
// Strict <: a deal legitimately closing today is not late.
func CloseIsOverdue(expectedClose time.Time, now time.Time, workspaceTZ *time.Location) bool {
	if workspaceTZ == nil {
		workspaceTZ = time.UTC
	}
	return closerisk.Overdue(expectedClose, now, workspaceTZ)
}

// dateAt reduces an instant to its calendar date in the given zone,
// represented (like every scanned date column) as UTC midnight.
func dateAt(now time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// dateOnly strips any time-of-day a date column round-trip left behind.
func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
