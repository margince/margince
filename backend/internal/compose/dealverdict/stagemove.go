// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealverdict

import (
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Why a stage move was not applied.
const (
	DroppedNotForward     = "dropped:stage_not_forward"
	DroppedCriterionUnmet = "dropped:criterion_unmet"
	// DroppedNoExitCriteria is a move across a stage that asks for nothing.
	DroppedNoExitCriteria = deals.VerdictDroppedNoCriteria
)

// decideMoveStage lets a move through only to a later open stage. Each stage
// the deal leaves needs required exit criteria. Each one must rest on a cited
// activity that holds the quoted words and fits the criterion's kind.
func decideMoveStage(in Input, action Action, change *deals.VerdictChange) string {
	target, ok := laterStage(in, action.StageID)
	if !ok {
		return DroppedNotForward
	}
	toStage, err := ids.ParseAs[ids.StageKind](target.ID)
	if err != nil {
		return DroppedNotForward
	}
	if !everyStageLeftAsks(in, target) {
		return DroppedNoExitCriteria
	}
	met := make([]deals.CriterionCitation, 0, len(in.ExitCriteria))
	for _, criterion := range in.ExitCriteria {
		if criterion.StagePosition >= target.Position {
			continue
		}
		cite, ok := citeFor(action, criterion.ID)
		if !ok || !criterionMet(in, criterion, cite) {
			return DroppedCriterionUnmet
		}
		criterionID, err := ids.Parse(criterion.ID)
		if err != nil {
			return DroppedCriterionUnmet
		}
		activityID, err := ids.Parse(cite.ActivityID)
		if err != nil {
			return DroppedCriterionUnmet
		}
		met = append(met, deals.CriterionCitation{CriterionID: criterionID, ActivityID: activityID})
	}
	change.ToStageID = toStage
	change.CriteriaMet = met
	change.Evidence["to_stage"] = target.Name
	return ""
}

// everyStageLeftAsks reports whether the deal's stage and each stage the move
// skips has at least one required exit criterion.
func everyStageLeftAsks(in Input, target StageOption) bool {
	asking := map[int]bool{}
	for _, criterion := range in.ExitCriteria {
		asking[criterion.StagePosition] = true
	}
	if !asking[in.StagePosition] {
		return false
	}
	for _, stage := range in.Later {
		if stage.Position < target.Position && !asking[stage.Position] {
			return false
		}
	}
	return true
}

func laterStage(in Input, id string) (StageOption, bool) {
	for _, stage := range in.Later {
		if stage.ID == id && stage.Position > in.StagePosition {
			return stage, true
		}
	}
	return StageOption{}, false
}

func citeFor(action Action, criterionID string) (CriterionCite, bool) {
	for _, cite := range action.Criteria {
		if cite.CriterionID == criterionID {
			return cite, true
		}
	}
	return CriterionCite{}, false
}

// criterionMet is the first look at one citation. The quoted words must be in
// the cited activity, and the activity of the kind the ledger rule reads. The
// row lock then applies that rule (deals.Store.activitySettlesCriterion).
// A kind settled by its own record, or one not known, never passes. A mail
// with no direction stays in: only outbound rules the buyer out without a
// sender (deals.AuthorSideOf).
func criterionMet(in Input, criterion ExitCriterion, cite CriterionCite) bool {
	activity, ok := in.activityByID()[cite.ActivityID]
	if !ok || !quoteFound(in, []string{cite.ActivityID}, cite.QuotedWords) {
		return false
	}
	kind := deals.CriterionKind(criterion.Kind)
	switch {
	case kind == deals.CriterionCustom:
		return true
	case kind == deals.CriterionEventHeld:
		return activity.Kind == "meeting" && activity.ShowsProgress
	case kind.BuyerMilestone():
		return activity.Kind == "email" && activity.Direction != "outbound"
	}
	return false
}
