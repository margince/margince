// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import "testing"

func TestAStageIsReadyOnlyWhenItRequiresSomethingAnActivityCanProve(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		required []CriterionKind
		optional int
		want     StageBlock
	}{
		{"nothing at all", nil, 0, StageBlockNoCriteria},
		{"only optional ones", nil, 2, StageBlockOptionalOnly},
		{"a buyer milestone", []CriterionKind{CriterionBuyerConfirmed}, 0, ""},
		{"a meeting and a custom one", []CriterionKind{CriterionEventHeld, CriterionCustom}, 1, ""},
		{"a signed document among them", []CriterionKind{CriterionCustom, CriterionDocumentSigned}, 0, StageBlockManualOnly},
		{"a named role", []CriterionKind{CriterionRoleIdentified}, 0, StageBlockManualOnly},
		{"legal approval", []CriterionKind{CriterionLegalReviewed}, 0, StageBlockManualOnly},
		{"a kind nobody knows", []CriterionKind{"a_kind_nobody_knows"}, 0, StageBlockManualOnly},
	}
	for _, tc := range cases {
		if got := BlockOfStage(tc.required, tc.optional); got != tc.want {
			t.Errorf("%s: block = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestWhatIsSuggestedAndSeededCanUnblockAStage(t *testing.T) {
	t.Parallel()
	for _, s := range SuggestedCriteria() {
		if !s.Kind.SettledByActivity() {
			t.Errorf("suggested %s is of kind %s, which no activity proves", s.Code, s.Kind)
		}
	}
	required := map[string][]CriterionKind{}
	for _, c := range seededCriteria {
		required[c.stage] = append(required[c.stage], c.kind)
		for _, language := range []string{"en", "de", "vi"} {
			if err := validCriterionLabel(c.label(language)); err != nil {
				t.Errorf("%s label in %s: %v", c.key, language, err)
			}
		}
	}
	var open []StageInput
	for _, stage := range defaultStages {
		if stage.Semantic == string(SemanticOpen) {
			open = append(open, stage)
		}
	}
	for _, stage := range open[:len(open)-1] {
		if block := BlockOfStage(required[stage.Name], 0); block != "" {
			t.Errorf("default stage %s is seeded %q, want ready", stage.Name, block)
		}
	}
}
