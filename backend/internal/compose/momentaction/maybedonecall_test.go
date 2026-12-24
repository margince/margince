// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

import (
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

func TestTheDoneQuestionKeepsTheCallOfAPromiseFiledFromACall(t *testing.T) {
	call := commonapi.ContactMomentAction{Kind: commonapi.ContactMomentActionKindCall, Label: "Call them", State: commonapi.ContactMomentActionStateAvailable}
	write := commonapi.ContactMomentAction{Kind: commonapi.ContactMomentActionKindDraftReply, Label: "Write to them", State: commonapi.ContactMomentActionStateWillConfirm}
	for _, tc := range []struct {
		name     string
		lead     commonapi.ContactMomentAction
		wantCall bool
	}{
		{"a card that led with the call", call, true},
		{"a card that led with writing", write, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plain := commonapi.ContactMoment{
				Rule:              commonapi.ContactMomentRuleOpenPromise,
				Evidence:          []commonapi.ContactMomentEvidence{{Type: commonapi.ContactMomentEvidenceTypeTask, Label: "Call Dana back"}},
				RecommendedAction: tc.lead,
			}
			sent := activities.PromiseFollowUp{EmailID: ids.NewV7(), At: time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC), Precision: "instant"}

			got := AskTaskDone(langcopy.For("en"), time.UTC, plain, ids.NewV7(), TaskAsked{Sent: sent, Key: "k", Fingerprint: "f"})

			if got.RecommendedAction.Kind != commonapi.ContactMomentActionKindCompleteTask {
				t.Fatalf("lead = %q, want Done", got.RecommendedAction.Kind)
			}
			hasCall := got.SecondaryActions != nil && len(*got.SecondaryActions) == 1 &&
				(*got.SecondaryActions)[0].Kind == commonapi.ContactMomentActionKindCall
			if hasCall != tc.wantCall {
				t.Errorf("second actions = %v, want call = %v", got.SecondaryActions, tc.wantCall)
			}
		})
	}
}
