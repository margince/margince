// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The open deals no rule will settle, and why. Read apart from the subjects
// statement, which the Home read also runs and which has no room left.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/kernel/viability"
)

// undecidedFacts is what a decision reads besides the close's facts.
type undecidedFacts struct {
	// offerExpired is the day the latest offer ran out, nil when it has not.
	offerExpired *time.Time
	// returnedAt is when the deal was moved back into its pipeline's first stage.
	returnedAt *time.Time
}

// undecidedFactsSQL reads undecidedFacts for the deals in $1. The latest offer
// is the newest one sent; a draft or a replaced revision is not it.
const undecidedFactsSQL = `
	SELECT d.id::text,
	       (SELECT CASE WHEN o.status IN ('sent', 'expired') AND o.valid_until < $2::date THEN o.valid_until
	                    WHEN o.status = 'expired' THEN o.updated_at::date END
	          FROM offer o
	         WHERE o.deal_id = d.id AND o.archived_at IS NULL AND o.status NOT IN ('draft', 'superseded')
	         ORDER BY o.created_at DESC, o.id DESC LIMIT 1),
	       (SELECT CASE WHEN h.to_stage_id = d.stage_id AND was.position > now_in.position
	                     AND NOT EXISTS (SELECT 1 FROM stage st WHERE st.pipeline_id = d.pipeline_id
	                           AND st.semantic = $3 AND st.archived_at IS NULL AND st.position < now_in.position)
	                    THEN h.changed_at END
	          FROM deal_stage_history h
	          JOIN stage was ON was.id = h.from_stage_id
	          JOIN stage now_in ON now_in.id = h.to_stage_id
	         WHERE h.deal_id = d.id
	         ORDER BY h.changed_at DESC, h.id DESC LIMIT 1)
	  FROM deal d WHERE d.id::text = ANY($1)`

func undecidedFactsFor(
	ctx context.Context, tx pgx.Tx, today time.Time, dealIDs []string,
) (map[string]undecidedFacts, error) {
	rows, err := tx.Query(ctx, undecidedFactsSQL, dealIDs, today.Format(time.DateOnly), string(deals.SemanticOpen))
	if err != nil {
		return nil, fmt.Errorf("compose: reading what an undecided deal rests on: %w", err)
	}
	defer rows.Close()
	out := make(map[string]undecidedFacts, len(dealIDs))
	for rows.Next() {
		var deal string
		var f undecidedFacts
		if err := rows.Scan(&deal, &f.offerExpired, &f.returnedAt); err != nil {
			return nil, fmt.Errorf("compose: reading what an undecided deal rests on: %w", err)
		}
		out[deal] = f
	}
	return out, rows.Err()
}

// withUndecided sets each subject's Undecided, for the input check alone.
func withUndecided(
	ctx context.Context, tx pgx.Tx, asOf time.Time, coverage []assurance.SourceCoverage, subjects []assurance.Subject,
) ([]assurance.Subject, error) {
	if len(subjects) == 0 {
		return subjects, nil
	}
	rules, err := closeRulesAt(ctx, tx, asOf)
	if err != nil {
		return nil, err
	}
	assessed, err := judgeCloses(ctx, tx, rules, coverage, subjects, approvals.AutoApplyModeReadTx)
	if err != nil {
		return nil, err
	}
	dealIDs := make([]string, 0, len(subjects))
	for _, s := range subjects {
		dealIDs = append(dealIDs, s.DealID)
	}
	facts, err := undecidedFactsFor(ctx, tx, asOf.In(rules.zone), dealIDs)
	if err != nil {
		return nil, err
	}
	for i := range subjects {
		u := decideUndecided(subjects[i], assessed[i], facts[subjects[i].DealID], rules)
		if u.Reason != "" && subjects[i].AmountMinor != nil {
			weighted, err := values.WeightedValue(*subjects[i].AmountMinor, subjects[i].WinProbability)
			if err != nil {
				return nil, fmt.Errorf("compose: weighting an undecided deal: %w", err)
			}
			u.WeightedMinor = &weighted
		}
		subjects[i].Undecided = &u
	}
	return subjects, nil
}

// decideUndecided names the one reason no rule will settle a deal, or none.
func decideUndecided(
	subject assurance.Subject, judged closeAssessment, facts undecidedFacts, rules closeRules,
) assurance.Undecided {
	assessed, closing := subject.Viability, judged.facts
	if assessed == nil || !closing.mailRead || rules.silenceHeld ||
		slices.Contains(assessed.Reasons, viability.ReasonCoverageUnknown) {
		return assurance.Undecided{Held: true}
	}
	if judged.standing.reason == closeDue || somethingHolds(assessed, closing, rules) {
		return assurance.Undecided{}
	}
	silentDays := min(assessed.SilentDays, daysSince(closing.anyProgressAt, closing.anyProgressDateOnly, rules.now, rules.zone))
	keptDays := daysSince(closing.keptOpenAt(), false, rules.now, rules.zone)
	quietDays := min(assessed.SilentDays, keptDays)
	out := assurance.Undecided{ProgressAt: closing.anyProgressAt}
	switch {
	case slices.Contains(assessed.Reasons, viability.ReasonCustomerDeclined) && !closing.refusalStands():
		out.Reason = assurance.UndecidedRefusedThenContact
	case closing.anyProgressAt == nil && closing.refusalAt == nil && quietDays > deals.StalledThresholdDays &&
		daysSince(facts.returnedAt, false, rules.now, rules.zone) > deals.StalledThresholdDays:
		out.Reason, out.Days = assurance.UndecidedColdOutreach, quietDays
	case offerRanOut(facts, closing, rules) && keptDays > deals.StalledThresholdDays:
		out.Reason = assurance.UndecidedExpiredOffer
		out.Days = daysSince(facts.offerExpired, true, rules.now, rules.zone)
	case !closing.switchedOn && silentDays > rules.threshold && keptDays > rules.threshold &&
		closesWhenSwitchedOn(subject, closing, rules):
		out.Reason, out.Days = assurance.UndecidedSilentCloseOff, silentDays
		// A date only some readers may see is not counted out to all of them.
		if silentDays < assessed.SilentDays || after(closing.anyProgressAt, closing.sharedProgressAt) {
			out.Days = rules.threshold
		}
	}
	return out
}

// somethingHolds reports a fact that says to leave the deal alone for now.
func somethingHolds(assessed *assurance.SubjectViability, facts closeFacts, rules closeRules) bool {
	return facts.legalHold || facts.meetingAhead || facts.replyOwed ||
		after(facts.waitUntil, &rules.now) || after(assessed.AnsweredUntil, &rules.now)
}

// offerRanOut reports an offer expired past the stall window with no customer
// progress since.
func offerRanOut(facts undecidedFacts, closing closeFacts, rules closeRules) bool {
	if facts.offerExpired == nil {
		return false
	}
	expired := daysSince(facts.offerExpired, true, rules.now, rules.zone)
	return expired > deals.StalledThresholdDays &&
		daysSince(closing.anyProgressAt, closing.anyProgressDateOnly, rules.now, rules.zone) >= expired
}

// closesWhenSwitchedOn asks the close rule itself whether only the owner's
// switch keeps the deal open.
func closesWhenSwitchedOn(subject assurance.Subject, facts closeFacts, rules closeRules) bool {
	facts.switchedOn = true
	_, standing := decideClose(subject, facts, rules)
	return standing.reason == closeDue
}
