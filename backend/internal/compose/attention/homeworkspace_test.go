// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type workspaceCaptureOnly []WorkspaceCapture

func (w workspaceCaptureOnly) OthersCapture(context.Context) ([]WorkspaceCapture, error) {
	return w, nil
}

func (workspaceCaptureOnly) OthersBooking(context.Context) ([]WorkspaceBooking, error) {
	return nil, nil
}

func (workspaceCaptureOnly) OthersAIWork(context.Context, time.Time, int) ([]WorkspaceAIRun, error) {
	return nil, nil
}

func TestAMessagingAccountTheReaderAlreadySeesAsTheirOwnIsListedOnce(t *testing.T) {
	t.Parallel()
	ownSeat, ownAccount, otherSeat, otherAccount, workspaceAccount := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	own := []crmcontracts.HomeSystemIssue{{
		Id: ownSeat.String(), Kind: crmcontracts.HomeSystemIssueKindCapture,
		Fix: crmcontracts.HomeSystemFix{RecordId: new(openapi_types.UUID(ownSeat))},
	}}
	s := (&Service{}).WithWorkspaceHealth(workspaceCaptureOnly{
		{ConnectionID: ownAccount, SeatID: &ownSeat},
		{ConnectionID: otherAccount, SeatID: &otherSeat},
		{ConnectionID: workspaceAccount},
	})

	issues, failed := s.workspaceIssues(context.Background(), time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC), ownCaptureSeats(own))

	if len(failed) != 0 {
		t.Fatalf("failed sources %v, want none", failed)
	}
	got := map[string]bool{}
	for _, issue := range issues {
		got[issue.Id] = true
	}
	if got[ownAccount.String()] {
		t.Error("the account of the reader's own seat is listed a second time")
	}
	if !got[otherAccount.String()] || !got[workspaceAccount.String()] {
		t.Errorf("issues %v, want the colleague's seat account and the workspace account", got)
	}
}
