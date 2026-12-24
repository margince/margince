// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	voiceapi "github.com/margince/margince/backend/internal/contracts/voice"
)

func (outcome *VoiceBuildOutcome) appendReviewReason(code, text string) {
	outcome.Reasons = append(outcome.Reasons, voiceapi.VoiceReviewReason{Code: code, Text: text, Values: map[string]float64{}})
}

func (outcome *VoiceBuildOutcome) recordReviewReasons() []string {
	if outcome.Reasons == nil {
		outcome.Reasons = []voiceapi.VoiceReviewReason{}
	}
	texts := make([]string, len(outcome.Reasons))
	for i, reason := range outcome.Reasons {
		texts[i] = reason.Text
	}
	if outcome.Evaluation == nil {
		outcome.Evaluation = map[string]any{}
	}
	outcome.Evaluation["review_reason_details"] = outcome.Reasons
	return texts
}
