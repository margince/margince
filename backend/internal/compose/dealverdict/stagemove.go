// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealverdict

import (
	"time"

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
	if _, blocked := BlockingStage(in, target.ID); blocked {
		return DroppedNoExitCriteria
	}
	met := make([]deals.CriterionCitation, 0, len(in.ExitCriteria))
	var oldestProof time.Time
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
		met = append(met, deals.CriterionCitation{
			CriterionID: criterionID, ActivityID: activityID,
			Asked: deals.CriterionWording{Label: criterion.Label, Kind: criterion.Kind, Hint: criterion.Hint},
		})
		if at := in.activityByID()[cite.ActivityID].provenAt(); oldestProof.IsZero() || at.Before(oldestProof) {
			oldestProof = at
		}
	}
	// A move is only as fresh as its oldest proof: a colleague's later stage
	// choice outranks it, whatever else the model cited.
	change.NewestCitedAt = oldestProof
	change.ToStageID = toStage
	change.CriteriaMet = met
	change.Evidence["to_stage"] = target.Name
	return ""
}

// BlockingStage is the first stage a move to targetID would leave that has no
// required exit criterion, and false when each one asks for something.
func BlockingStage(in Input, targetID string) (string, bool) {
	target, ok := laterStage(in, targetID)
	if !ok {
		return "", false
	}
	if stageBlock(in, in.StagePosition).AsksNothing() {
		return in.Stage, true
	}
	for _, stage := range in.Later {
		if stage.Position < target.Position && stageBlock(in, stage.Position).AsksNothing() {
			return stage.Name, true
		}
	}
	return "", false
}

func stageBlock(in Input, position int) deals.StageBlock {
	var required []deals.CriterionKind
	for _, criterion := range in.ExitCriteria {
		if criterion.StagePosition == position {
			required = append(required, deals.CriterionKind(criterion.Kind))
		}
	}
	return deals.BlockOfStage(required, 0)
}

// askable is what the model is asked about. Where no forward move is possible,
// the stage move is left out, so no call is spent on it.
func askable(in Input) Input {
	if len(in.Later) > 0 && stageBlock(in, in.StagePosition) != "" {
		in.Later, in.ExitCriteria = nil, nil
	}
	return in
}

// LeftOutMove records a move the question left out because the deal's own
// stage asks for nothing. It is nil where nothing is to be recorded.
func LeftOutMove(in Input, state State) *Decision {
	if len(in.Later) == 0 || !stageBlock(in, in.StagePosition).AsksNothing() ||
		!state.SwitchedOn[deals.VerdictStageMoveCorrection] {
		return nil
	}
	return &Decision{Action: Action{Kind: KindMoveStage, StageID: in.Later[0].ID}, Outcome: DroppedNoExitCriteria}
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
	case !kind.SettledByActivity():
		return false
	case kind == deals.CriterionEventHeld:
		return activity.Kind == "meeting" && activity.ShowsProgress
	case kind.BuyerMilestone():
		return activity.Kind == "email" && activity.Direction != "outbound"
	}
	return true
}
