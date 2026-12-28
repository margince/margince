// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

import (
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestContactAttachRightsGateBookingLoggingAndSendingButLeaveExistingTasksAlone(t *testing.T) {
	ctx := reader(principal.ObjectGrant{Read: true, Create: true, Update: true})
	for _, attachable := range []bool{false, true} {
		moment := commonapi.ContactMoment{
			RecommendedAction: commonapi.ContactMomentAction{
				Kind:        commonapi.ContactMomentActionKindScheduleMeeting,
				State:       commonapi.ContactMomentActionStateAvailable,
				Destination: &commonapi.ContactMomentDestination{Surface: commonapi.ContactMomentDestinationSurfaceBooking},
			},
			SecondaryActions: &[]commonapi.ContactMomentAction{
				{
					Kind: commonapi.ContactMomentActionKindLogActivity, State: commonapi.ContactMomentActionStateAvailable,
					Destination: &commonapi.ContactMomentDestination{Surface: commonapi.ContactMomentDestinationSurfaceActivityLog},
				},
				{
					Kind: commonapi.ContactMomentActionKindDraftReply, State: commonapi.ContactMomentActionStateAvailable,
					Destination: &commonapi.ContactMomentDestination{Surface: commonapi.ContactMomentDestinationSurfaceComposer},
				},
				{
					Kind: commonapi.ContactMomentActionKindCompleteTask, State: commonapi.ContactMomentActionStateAvailable,
					Destination: &commonapi.ContactMomentDestination{Surface: commonapi.ContactMomentDestinationSurfaceTask},
				},
			},
		}
		WithholdContact(ctx, "en", &moment, attachable)
		for _, action := range []commonapi.ContactMomentAction{moment.RecommendedAction, (*moment.SecondaryActions)[0], (*moment.SecondaryActions)[1]} {
			if attachable {
				if action.State != commonapi.ContactMomentActionStateAvailable || action.Destination == nil {
					t.Fatal("an attachable contact lost its action")
				}
			} else if action.State != commonapi.ContactMomentActionStateBlocked || action.Destination != nil || action.BlockedReason == nil {
				t.Fatal("a read-only contact still offers to log, book or send")
			}
		}
		if (*moment.SecondaryActions)[2].State != commonapi.ContactMomentActionStateAvailable {
			t.Fatal("attach rights blocked an existing task")
		}
	}
}
