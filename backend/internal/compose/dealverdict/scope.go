// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealverdict

import (
	"slices"

	"github.com/margince/margince/backend/internal/modules/deals"
)

// Scope is whether a passage is about the deal it would change. The zero
// value is unclear, so a passage nobody judged changes nothing.
type Scope int

// What a judged passage is about.
const (
	ScopeUnclear Scope = iota
	ScopeThisDeal
	ScopeOtherDeal
)

const (
	// DroppedOtherDeal is a change whose words are about other work.
	DroppedOtherDeal = "dropped:other_deal"
	// DroppedUnclearDeal is a change whose words may be about other work.
	DroppedUnclearDeal = "dropped:unclear_deal"
)

// Passage is the words a change rests on, in one activity.
type Passage struct {
	ActivityID string
	Quote      string
}

// Passages lists what each change still standing rests on, once each.
func Passages(decisions []Decision) []Passage {
	var out []Passage
	for _, decision := range decisions {
		for _, passage := range passagesOf(decision) {
			if !slices.Contains(out, passage) {
				out = append(out, passage)
			}
		}
	}
	return out
}

// SettleScope drops every change that rests on a passage about other work, or
// on one whose scope is unclear.
func SettleScope(state State, decisions []Decision, scopes map[Passage]Scope) []Decision {
	out := slices.Clone(decisions)
	for i, decision := range decisions {
		why := scopeDrop(passagesOf(decision), scopes)
		if why == DroppedUnclearDeal && fixedByOffer(state, decision.Change) {
			continue
		}
		if why != "" {
			out[i].Unplaced = unplaced(passagesOf(decision), scopes)
			out[i].Outcome, out[i].Change = why, nil
		}
	}
	return out
}

func scopeDrop(passages []Passage, scopes map[Passage]Scope) string {
	why := ""
	for _, passage := range passages {
		switch scopes[passage] {
		case ScopeThisDeal:
		case ScopeOtherDeal:
			return DroppedOtherDeal
		default:
			why = DroppedUnclearDeal
		}
	}
	return why
}

// Unplaced is an activity whose words are not placed on the deal, and the drop
// its own words call for.
type Unplaced struct {
	ActivityID string `json:"activity_id"`
	Outcome    string `json:"outcome"`
}

// unplaced lists those activities once each, by all the passages of each.
func unplaced(passages []Passage, scopes map[Passage]Scope) []Unplaced {
	var out []Unplaced
	for _, passage := range passages {
		if slices.ContainsFunc(out, func(u Unplaced) bool { return u.ActivityID == passage.ActivityID }) {
			continue
		}
		own := slices.DeleteFunc(slices.Clone(passages), func(p Passage) bool { return p.ActivityID != passage.ActivityID })
		if why := scopeDrop(own, scopes); why != "" {
			out = append(out, Unplaced{ActivityID: passage.ActivityID, Outcome: why})
		}
	}
	return out
}

// fixedByOffer is the price of an accepted offer. The offer is the deal's own
// record, so unclear words do not stop it. Words about other work still do.
func fixedByOffer(state State, change *deals.VerdictChange) bool {
	return change != nil && change.Correction == deals.VerdictAmountCorrection && state.AcceptedOffer != nil
}

// passagesOf is the words one change rests on.
func passagesOf(decision Decision) []Passage {
	change := decision.Change
	if change == nil {
		return nil
	}
	if change.Correction == deals.VerdictStageMoveCorrection {
		return criteriaPassages(decision)
	}
	quote := change.QuotedWords()
	out := make([]Passage, 0, len(change.QuotedIn()))
	for _, id := range change.QuotedIn() {
		out = append(out, Passage{ActivityID: id, Quote: quote})
	}
	return out
}

func criteriaPassages(decision Decision) []Passage {
	out := make([]Passage, 0, len(decision.Change.CriteriaMet))
	for _, met := range decision.Change.CriteriaMet {
		passage := Passage{ActivityID: met.ActivityID.String()}
		if cite, ok := citeFor(decision.Action, met.CriterionID.String()); ok {
			passage.Quote = cite.QuotedWords
		}
		out = append(out, passage)
	}
	return out
}
