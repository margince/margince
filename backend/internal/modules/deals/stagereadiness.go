// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Whether Margince can move a deal out of a stage by itself. The nightly
// verdict, the row-lock recheck and pipeline setup all ask this one rule.

// StageBlock is why Margince cannot move a deal out of a stage. Empty means it can.
type StageBlock string

const (
	// StageBlockNoCriteria is a stage that asks for nothing.
	StageBlockNoCriteria StageBlock = "no_criteria"
	// StageBlockOptionalOnly is a stage whose criteria are all optional.
	StageBlockOptionalOnly StageBlock = "optional_only"
	// StageBlockManualOnly is a stage requiring something no activity proves.
	StageBlockManualOnly StageBlock = "manual_only"
)

// BlockOfStage judges a stage by the kinds of its live required criteria and
// the count of its live optional ones.
func BlockOfStage(required []CriterionKind, optional int) StageBlock {
	if len(required) == 0 {
		if optional > 0 {
			return StageBlockOptionalOnly
		}
		return StageBlockNoCriteria
	}
	for _, kind := range required {
		if !kind.SettledByActivity() {
			return StageBlockManualOnly
		}
	}
	return ""
}

// AsksNothing reports a stage with no required criterion.
func (b StageBlock) AsksNothing() bool {
	return b == StageBlockNoCriteria || b == StageBlockOptionalOnly
}

// SettledByActivity reports whether a mail, meeting or note can settle a
// criterion of this kind for an automatic move. The others are settled by
// their own record, and an unknown kind by nothing.
func (k CriterionKind) SettledByActivity() bool {
	return k == CriterionCustom || k == CriterionEventHeld || k.BuyerMilestone()
}

// SuggestedCriterion is a starting point an admin reviews before saving it.
// Code names it to a client, which words it in the reader's language.
type SuggestedCriterion struct {
	Code string
	Kind CriterionKind
}

// The suggested criteria's codes.
const (
	SuggestBuyerNeed = "buyer_need"
	SuggestNextStep  = "next_step"
)

// SuggestedCriteria are offered on a stage that asks for nothing.
func SuggestedCriteria() []SuggestedCriterion {
	return []SuggestedCriterion{
		{Code: SuggestBuyerNeed, Kind: CriterionBuyerConfirmed},
		{Code: SuggestNextStep, Kind: CriterionCustom},
	}
}
