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
	"github.com/margince/margince/backend/internal/modules/forecasting"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/viability"
)

// undecidedFacts is what a decision reads besides the close's facts.
type undecidedFacts struct {
	// offerExpired is the day the latest offer ran out, nil when it has not.
	offerExpired *time.Time
	// returnedAt is when the deal was moved back into its pipeline's first stage.
	returnedAt *time.Time
	// sharedRefusalAt is the newest refusal every member may read.
	sharedRefusalAt *time.Time
	// affirmedAt is the newest customer progress judged to be about this deal.
	affirmedAt *time.Time
	// baseMinor is the amount in the base currency, nil with no amount or rate.
	baseMinor *int64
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
	         ORDER BY h.changed_at DESC, h.id DESC LIMIT 1),
	       (SELECT max(a.occurred_at) FROM activity a JOIN activity_link al ON al.activity_id = a.id
	         WHERE al.deal_id = d.id AND a.archived_at IS NULL AND %[1]s),
	       (SELECT max(a.occurred_at) FROM activity a JOIN activity_link al ON al.activity_id = a.id
	         WHERE al.deal_id = d.id AND a.archived_at IS NULL AND %[2]s),
	       %[3]s
	  FROM deal d WHERE d.id::text = ANY($1)`

func undecidedFactsFor(
	ctx context.Context, tx pgx.Tx, rules closeRules, baseCurrency string, dealIDs []string,
) (map[string]undecidedFacts, error) {
	query := fmt.Sprintf(undecidedFactsSQL, customerRefusalSQL("a", "al.deal_id", "$4"),
		customerProgressAnyAudienceSQL("a", relstrength.DealProgressSQL("a", "al.deal_id"), "$4"),
		deals.BaseValueSQL("$4", "$5", "d"))
	rows, err := tx.Query(ctx, query, dealIDs, rules.now.In(rules.zone).Format(time.DateOnly),
		string(deals.SemanticOpen), rules.now, baseCurrency)
	if err != nil {
		return nil, fmt.Errorf("compose: reading what an undecided deal rests on: %w", err)
	}
	defer rows.Close()
	out := make(map[string]undecidedFacts, len(dealIDs))
	for rows.Next() {
		var deal string
		var f undecidedFacts
		if err := rows.Scan(&deal, &f.offerExpired, &f.returnedAt, &f.sharedRefusalAt, &f.affirmedAt, &f.baseMinor); err != nil {
			return nil, fmt.Errorf("compose: reading what an undecided deal rests on: %w", err)
		}
		out[deal] = f
	}
	return out, rows.Err()
}

// withInputCheckFacts sets what only the input check's rules read: each
// subject's unmet exit criteria and its Undecided.
func withInputCheckFacts(
	ctx context.Context, tx pgx.Tx, asOf time.Time, coverage []assurance.SourceCoverage, subjects []assurance.Subject,
) ([]assurance.Subject, error) {
	if len(subjects) == 0 {
		return subjects, nil
	}
	if err := countUnmetCriteria(ctx, tx, subjects); err != nil {
		return nil, err
	}
	rules, err := closeRulesAt(ctx, tx, asOf)
	if err != nil {
		return nil, err
	}
	autoOn, err := approvals.AutoApplyEnabledTx(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("compose: reading whether automatic changes are on: %w", err)
	}
	rules.autoOff = !autoOn
	assessed, err := judgeCloses(ctx, tx, rules, coverage, subjects, approvals.AutoApplyModeReadTx)
	if err != nil {
		return nil, err
	}
	dealIDs := make([]string, 0, len(subjects))
	for _, s := range subjects {
		dealIDs = append(dealIDs, s.DealID)
	}
	baseCurrency, err := identity.BaseCurrencyOf(ctx, tx)
	if err != nil {
		return nil, err
	}
	facts, err := undecidedFactsFor(ctx, tx, rules, baseCurrency, dealIDs)
	if err != nil {
		return nil, err
	}
	for i := range subjects {
		u := decideUndecided(subjects[i], assessed[i], facts[subjects[i].DealID], rules)
		if u.Reason != "" {
			weighted, counted, err := forecastWeighted(ctx, tx, rules, subjects[i], facts[subjects[i].DealID].baseMinor)
			if err != nil {
				return nil, err
			}
			if counted {
				// A finding stores an amount and its currency together or neither.
				u.WeightedMinor, u.Currency = &weighted, baseCurrency
			}
		}
		subjects[i].Undecided = &u
	}
	return subjects, nil
}

// forecastWeighted is what the quarter a deal is due in counts for it, as the
// forecast computes it. A past quarter, no close date or no rate counts nothing.
func forecastWeighted(
	ctx context.Context, tx pgx.Tx, rules closeRules, subject assurance.Subject, baseMinor *int64,
) (weighted int64, counted bool, err error) {
	if subject.ExpectedClose == nil || baseMinor == nil {
		return 0, false, nil
	}
	// Noon keeps the calendar day in every zone.
	period, _, err := ForecastPeriodAt(ctx, tx, forecasting.PeriodQuarter, subject.ExpectedClose.Add(12*time.Hour))
	if err != nil {
		return 0, false, err
	}
	if period.EndDate.Format(time.DateOnly) < rules.now.In(rules.zone).Format(time.DateOnly) {
		return 0, false, nil
	}
	readings, err := forecasting.Compute(period, []forecasting.Deal{{
		ID: subject.DealID, AmountMinor: subject.AmountMinor, BaseMinor: baseMinor, Currency: subject.Currency,
		ExpectedCloseDate: subject.ExpectedClose, StageProbability: subject.WinProbability,
	}}, forecasting.Rules{})
	if err != nil {
		return 0, false, fmt.Errorf("compose: weighting an undecided deal: %w", err)
	}
	for _, c := range readings.Contributions {
		if c.InOpen {
			return c.WeightedMinor, true, nil
		}
	}
	return 0, false, nil
}

// decideUndecided names the one reason no rule will settle a deal, or none.
func decideUndecided(
	subject assurance.Subject, judged closeAssessment, facts undecidedFacts, rules closeRules,
) assurance.Undecided {
	assessed, closing := subject.Viability, judged.facts
	if unjudged(assessed, closing, rules) {
		return assurance.Undecided{Held: true}
	}
	// A deal just moved back is where its owner put it, whatever reason fits.
	justReturned := daysSince(facts.returnedAt, false, rules.now, rules.zone) <= deals.StalledThresholdDays
	if judged.standing.reason == closeDue || justReturned || somethingHolds(assessed, closing, rules) {
		return assurance.Undecided{}
	}
	out := assurance.Undecided{ProgressAt: facts.affirmedAt}
	silentDays, keptDays, hidesDate := closing.silences(assessed, rules)
	switch {
	case closing.unanswered && min(silentDays, keptDays) > rules.threshold:
		// No day count: the request may be in a thread only some may read.
		out.Reason = assurance.UndecidedUnansweredRequest
	case refusedThenContact(facts, closing):
		out.Reason = assurance.UndecidedRefusedThenContact
	case coldOutreach(closing, min(silentDays, keptDays)):
		out.Reason = assurance.UndecidedColdOutreach
		out.Days = shownDays(min(silentDays, keptDays), hidesDate || keptDays < silentDays, deals.StalledThresholdDays)
	case offerRanOut(facts, closing, rules) && keptDays > deals.StalledThresholdDays:
		// No day count: it would tell the offer's date to a reader without offers.
		out.Reason = assurance.UndecidedExpiredOffer
	case min(silentDays, keptDays) > rules.threshold && onlyTheOwnersSwitch(subject, closing, rules):
		out.Reason, out.Days = assurance.UndecidedSilentCloseOff, shownDays(silentDays, hidesDate, rules.threshold)
	}
	return out
}

// shownDays is the day count every reader gets. A count that would give away a
// date only some of them may see is replaced by the threshold that passed.
func shownDays(days int, hidden bool, threshold int) int {
	if hidden {
		return threshold
	}
	return days
}

// unjudged reports a deal whose mail was not read far enough to say anything.
func unjudged(assessed *assurance.SubjectViability, closing closeFacts, rules closeRules) bool {
	return assessed == nil || !closing.mailRead || rules.silenceHeld ||
		slices.Contains(assessed.Reasons, viability.ReasonCoverageUnknown)
}

// coldOutreach reports a deal no customer ever answered, quiet past the stall window.
func coldOutreach(closing closeFacts, quietDays int) bool {
	return !closing.unanswered && closing.anyProgressAt == nil && closing.refusalAt == nil && quietDays > deals.StalledThresholdDays
}

// onlyTheOwnersSwitch asks the close rule whether the owner's switch alone keeps
// the deal open. Changes turned off for everyone are not the owner's choice.
func onlyTheOwnersSwitch(subject assurance.Subject, facts closeFacts, rules closeRules) bool {
	if facts.switchedOn || rules.autoOff {
		return false
	}
	facts.switchedOn = true
	_, standing := decideClose(subject, facts, rules)
	return standing.reason == closeDue
}

// refusedThenContact reports a readable refusal that contact or work about this
// deal answered. Doubtful contact holds the close back but claims nothing here.
func refusedThenContact(facts undecidedFacts, closing closeFacts) bool {
	return facts.sharedRefusalAt != nil && !closing.refusalStands() &&
		(after(facts.affirmedAt, closing.refusalAt) || after(closing.keptOpenAt(), closing.refusalAt))
}

// somethingHolds reports a fact that says to leave the deal alone for now.
func somethingHolds(assessed *assurance.SubjectViability, facts closeFacts, rules closeRules) bool {
	return facts.legalHold || facts.meetingAhead || facts.replyOwed || facts.unanswered && facts.requestPrivate ||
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
