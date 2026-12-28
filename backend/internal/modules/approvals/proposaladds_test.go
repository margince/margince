// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package approvals

import "testing"

func TestOnlyProposalsThatAddToAConversationAreDecidedOnReadAccess(t *testing.T) {
	activity, deal := objectActivity, tableDeal
	for kind, want := range map[string]bool{
		"send_email": true, "send_message": true, kindHeldDraft: true, KindScheduledSendHeld: true,
		"relink_activity": false, "relink_thread": false, kindArchiveRecord: false, "update_record": false,
	} {
		if got := leavesActivityUnchanged(row{Kind: kind, TargetType: &activity}); got != want {
			t.Errorf("%s on an activity = %t, want %t", kind, got, want)
		}
		if leavesActivityUnchanged(row{Kind: kind, TargetType: &deal}) {
			t.Errorf("%s on a deal is decided on read access", kind)
		}
	}
}
