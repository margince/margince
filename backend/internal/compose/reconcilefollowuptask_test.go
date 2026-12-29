// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestFollowUpTaskNamesTheMailItFollows(t *testing.T) {
	proposal := deals.FollowUpProposal{
		DealID:             ids.New[ids.DealKind](),
		DueDate:            "2026-12-20",
		Subject:            "Follow up on Acme",
		EvidenceActivityID: ids.New[ids.ActivityKind](),
	}

	for name, sourceID := range map[string]string{
		"filed by the pass":      followUpSourceID(proposal),
		"filed from an approval": "approval-1",
	} {
		task, err := followUpTaskInput(nil, proposal, sourceID)
		if err != nil {
			t.Fatalf("%s: followUpTaskInput: %v", name, err)
		}
		if task.SourceActivityID == nil || *task.SourceActivityID != proposal.EvidenceActivityID.UUID {
			t.Errorf("%s: SourceActivityID = %v, want the evidence mail %v", name, task.SourceActivityID, proposal.EvidenceActivityID.UUID)
		}
		if task.SourceID == nil || *task.SourceID != sourceID {
			t.Errorf("%s: SourceID = %v, want %q kept for the dedupe", name, task.SourceID, sourceID)
		}
	}
}
