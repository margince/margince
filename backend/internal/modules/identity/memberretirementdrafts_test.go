// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"slices"
	"testing"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A draft the caller could not move is named in the removal preview, so the
// removal does not fail after the admin confirmed it.
func TestAnUnmovableDraftBlocksTheRemovalInItsPreview(t *testing.T) {
	receiver := ids.NewV7()
	left := retirementMember{Status: userStatusDeactivated}
	for name, transferable := range map[string]int{"movable": 1, "unmovable": 0} {
		work := MemberWorkInspection{
			Owned:        identityapi.HandoverCounts{MailDraft: 1},
			VisibleOwned: identityapi.HandoverCounts{MailDraft: 1},
			Transferable: identityapi.HandoverCounts{MailDraft: transferable},
		}
		var out identityapi.MemberRetirementPreview
		applyRetirementWork(&out, work, left, Identity{}, &receiver, false)
		if blocked := slices.Contains(out.Blockers, "work_not_transferable"); blocked != (transferable == 0) {
			t.Errorf("%s draft: blockers %v", name, out.Blockers)
		}
	}
}
