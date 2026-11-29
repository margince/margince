// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import "github.com/margince/margince/backend/internal/shared/kernel/ids"

// MergeAlternative names the contact a waiting vCard card could be merged
// into instead of being created as a separate contact.
type MergeAlternative struct {
	ContactID   ids.UUID `json:"contact_id"`
	ContactName string   `json:"contact_name"`
	Note        string   `json:"note"`
}

// mergeAlternativeNote is the sentence read_approval puts beside the contact.
const mergeAlternativeNote = "This card can instead be merged into this contact. Approving it creates a separate " +
	"contact; only the colleague you act for can choose the merge, in the app."

// readApprovalResult is what read_approval answers: the staged action, and
// the merge it offers the colleague when it is a vCard card.
type readApprovalResult struct {
	StagedApproval
	MergeAlternative *MergeAlternative `json:"merge_alternative,omitempty"`
}

func withMergeAlternative(staged StagedApproval) readApprovalResult {
	out := readApprovalResult{StagedApproval: staged}
	if staged.MergeCandidate != nil {
		out.MergeAlternative = &MergeAlternative{
			ContactID: staged.MergeCandidate.ContactID, ContactName: staged.MergeCandidate.ContactName, Note: mergeAlternativeNote,
		}
	}
	return out
}
