// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealverdict

// The rules in code that decide which of the model's changes may reach a
// deal. The model proposes; nothing here trusts it further than the cited
// evidence goes.

import (
	"slices"
	"strings"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Why an action was not applied. The deal-row recheck adds its own
// (deals.VerdictDropped*).
const (
	OutcomeApply          = "apply"
	DroppedLowConfidence  = "dropped:low_confidence"
	DroppedDateOutOfRange = "dropped:date_out_of_range"
	DroppedHumanEdit      = "dropped:human_edit"
	DroppedHumanSet       = "dropped:human_probability"
	DroppedOfferFixes     = "dropped:accepted_offer"
	DroppedQuoteNotFound  = "dropped:quote_not_found"
	DroppedNoRate         = "dropped:no_rate"
	// DroppedOutOfRange is a converted amount no deal can hold. A new
	// rate is no reason to read the deal again, unlike DroppedNoRate.
	DroppedOutOfRange     = "dropped:amount_out_of_range"
	DroppedSwitchOff      = "dropped:switch_off"
	DroppedUndoHold       = "dropped:undo_hold"
	DroppedUnchanged      = "dropped:unchanged"
	DroppedFutureCitation = "dropped:future_citation"
	DroppedSuperseded     = "dropped:superseded"
	DroppedAmountMismatch = "dropped:amount_not_quoted"
	DroppedDateNotStated  = "dropped:date_not_in_evidence"
	DroppedAboveStage     = "dropped:above_stage"
)

// ConfidenceFloor is the least confidence an action needs. Below it nothing
// is changed and nothing is asked.
const ConfidenceFloor = 0.7

// maxMonthsAhead bounds a close date Margince sets.
const maxMonthsAhead = 18

// Decision is one proposed action and what the rules made of it. Change is
// set only when the outcome is OutcomeApply.
type Decision struct {
	Action  Action
	Outcome string
	Change  *deals.VerdictChange
	// Unplaced is the activities whose words could not be placed on this deal.
	Unplaced []Unplaced
}

// Rates answers what a currency converts to the base currency at.
type Rates interface {
	For(currency string) (deals.FXRate, bool, error)
}

// Decide runs every rule over the model's answer, in the answer's order.
func Decide(in Input, state State, payload Payload, rates Rates) ([]Decision, error) {
	out := make([]Decision, 0, len(payload.Actions))
	for _, action := range payload.Actions {
		decision, err := decideOne(in, state, action, rates)
		if err != nil {
			return nil, err
		}
		out = append(out, decision)
	}
	return out, nil
}

func decideOne(in Input, state State, action Action, rates Rates) (Decision, error) {
	correction := correctionOf(action.Kind)
	drop := func(why string) (Decision, error) { return Decision{Action: action, Outcome: why}, nil }
	switch {
	case float64(action.Confidence) < ConfidenceFloor:
		return drop(DroppedLowConfidence)
	case citesTheFuture(in, action.Cited):
		return drop(DroppedFutureCitation)
	case !state.SwitchedOn[correction]:
		return drop(DroppedSwitchOff)
	case state.Held[correction]:
		return drop(DroppedUndoHold)
	}
	// A later message about another topic cannot renew an old quote.
	var newest time.Time
	var quotedIn []string
	if action.Kind == KindSetAmount || action.Kind == KindSetProbability {
		var found bool
		newest, quotedIn, found = buyerQuoteTime(in, action.Cited, action.QuotedWords)
		if !found {
			return drop(DroppedQuoteNotFound)
		}
	} else {
		newest = newestCited(in, action.Cited)
	}
	if editedAfter(state.HumanEditedAt, correction, newest) {
		return drop(DroppedHumanEdit)
	}
	change := deals.VerdictChange{
		Correction: correction, NewestCitedAt: newest,
		Evidence: map[string]any{"basis": action.Reason, deals.CitedActivitiesEvidenceKey: action.Cited},
	}
	if len(quotedIn) > 0 {
		change.Evidence[deals.QuotedActivitiesEvidenceKey] = quotedIn
		if superseded(in, state.Weighed[correction], quotedIn) {
			return drop(DroppedSuperseded)
		}
	}
	var why string
	var err error
	switch action.Kind {
	case KindSetCloseDate:
		why = decideCloseDate(in, state, action, &change)
	case KindSetProbability:
		why = decideProbability(in, state, action, &change)
	case KindSetAmount:
		why, err = decideAmount(in, state, action, rates, &change)
	case KindMoveStage:
		why = decideMoveStage(in, action, &change)
		if why == "" && editedAfter(state.HumanEditedAt, correction, change.NewestCitedAt) {
			why = DroppedHumanEdit
		}
	}
	if err != nil || why != "" {
		return Decision{Action: action, Outcome: why}, err
	}
	return Decision{Action: action, Outcome: OutcomeApply, Change: &change}, nil
}

func decideCloseDate(in Input, state State, action Action, change *deals.VerdictChange) string {
	date, err := time.Parse(time.DateOnly, action.Date)
	if err != nil || !date.After(in.Today) || date.After(in.Today.AddDate(0, maxMonthsAhead, 0)) {
		return DroppedDateOutOfRange
	}
	if len(action.Cited) != 1 {
		return DroppedDateNotStated
	}
	source := in.activityByID()[action.Cited[0]]
	if !source.AuthenticatedInbound || source.BodyTruncated || !buyerMail(source) {
		return DroppedDateNotStated
	}
	// A late import can arrive after a human edit but describe an earlier decision.
	if editedAfter(state.HumanEditedAt, change.Correction, source.OccurredAt) {
		return DroppedHumanEdit
	}
	// A later reply can withdraw a commitment without giving a new date.
	for _, other := range in.Activities {
		if other.ID == source.ID || !buyerMail(other) {
			continue
		}
		if !other.OccurredAt.Before(source.OccurredAt) || other.ArrivedAt.After(source.ArrivedAt) {
			return DroppedDateNotStated
		}
	}
	quote := DecisionQuote(source.Body, date)
	if quote == "" {
		return DroppedDateNotStated
	}
	change.Evidence[deals.QuotedWordsEvidenceKey] = quote
	if state.Seen.CloseDate != nil && state.Seen.CloseDate.Format(time.DateOnly) == action.Date &&
		!state.Seen.Provisional {
		return DroppedUnchanged
	}
	change.CloseDate = date
	return ""
}

func decideProbability(in Input, state State, action Action, change *deals.VerdictChange) string {
	seen := state.Seen
	if seen.ProbabilitySource != nil && deals.Source(*seen.ProbabilitySource) == deals.SourceHuman {
		return DroppedHumanSet
	}
	if in.Probability == action.Probability {
		return DroppedUnchanged
	}

	if action.Probability > raiseCeiling(in) {
		return DroppedAboveStage
	}
	if state.Weighed[change.Correction].Covers(change.QuotedIn()) {
		return deals.VerdictDroppedWeighed
	}
	change.Evidence[deals.QuotedWordsEvidenceKey] = action.QuotedWords
	change.Probability = action.Probability
	return ""
}

// superseded reports whether the buyer wrote every quoted message before one
// that already moved the field. An older word does not take a newer one back.
func superseded(in Input, weighed deals.WeighedEvidence, quotedIn []string) bool {
	known := in.activityByID()
	newest := func(holds func(id string) bool) time.Time {
		var at time.Time
		for id, activity := range known {
			if holds(id) && activity.OccurredAt.After(at) {
				at = activity.OccurredAt
			}
		}
		return at
	}
	quoted := newest(func(id string) bool { return slices.Contains(quotedIn, id) })
	return newest(func(id string) bool { return weighed[id] }).After(quoted)
}

// raiseCeiling is the highest probability a raise may reach: the stage's own,
// or the deal's current one where that is already higher.
func raiseCeiling(in Input) int {
	return max(in.Probability, in.StageProbability)
}

// editedAfter reports whether a colleague wrote the correction's field after
// the newest evidence the action cites.
func editedAfter(edited map[string]time.Time, correction string, newest time.Time) bool {
	at, ok := edited[correction]
	return ok && at.After(newest)
}

// newestCited is when the newest cited activity arrived on the server.
func newestCited(in Input, cited []string) time.Time {
	known := in.activityByID()
	var newest time.Time
	for _, id := range cited {
		if activity, ok := known[id]; ok && activity.ArrivedAt.After(newest) {
			newest = activity.ArrivedAt
		}
	}
	return newest
}

// citesTheFuture reports whether a cited activity is dated after the read.
func citesTheFuture(in Input, cited []string) bool {
	known := in.activityByID()
	for _, id := range cited {
		if activity, ok := known[id]; ok && activity.OccurredAt.After(in.ReadAt) {
			return true
		}
	}
	return false
}

// quoteFound reports whether the quoted words appear in one cited activity,
// ignoring case and spacing.
func quoteFound(in Input, cited []string, quote string) bool {
	want := deals.QuoteKey(quote)
	if want == "" {
		return false
	}
	known := in.activityByID()
	for _, id := range cited {
		activity, ok := known[id]
		if ok && strings.Contains(deals.QuoteKey(activity.Subject+"\n"+activity.Body), want) {
			return true
		}
	}
	return false
}

func buyerMail(a Activity) bool {
	return a.Kind == string(commonapi.ActivityKindEmail) && a.Direction == string(commonapi.ActivityDirectionInbound) && !a.FromOurSide
}

// provenAt is when the activity can have said what it says. A sender sets the
// date of a mail, so one dated after it arrived counts from its arrival.
func (a Activity) provenAt() time.Time {
	if a.ArrivedAt.Before(a.OccurredAt) {
		return a.ArrivedAt
	}
	return a.OccurredAt
}

// buyerQuoteTime is when the buyer last wrote the quoted words, and every
// cited message that holds them.
func buyerQuoteTime(in Input, cited []string, quote string) (time.Time, []string, bool) {
	want := deals.QuoteKey(quote)
	if want == "" {
		return time.Time{}, nil, false
	}
	var latest time.Time
	var holding []string
	known := in.activityByID()
	for _, id := range cited {
		a := known[id]
		if a.AuthenticatedInbound && buyerMail(a) && strings.Contains(deals.QuoteKey(textlang.OwnWords(a.Body)), want) {
			if at := a.provenAt(); len(holding) == 0 || at.After(latest) {
				latest = at
			}
			holding = append(holding, id)
		}
	}
	return latest, holding, len(holding) > 0
}

func correctionOf(kind string) string {
	switch kind {
	case KindSetCloseDate:
		return deals.VerdictCloseDateCorrection
	case KindSetAmount:
		return deals.VerdictAmountCorrection
	case KindMoveStage:
		return deals.VerdictStageMoveCorrection
	default:
		return deals.VerdictProbabilityCorrection
	}
}
