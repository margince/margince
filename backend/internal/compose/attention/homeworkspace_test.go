// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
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

func TestAMessagingAccountIsNamedAndFixedOnItsRow(t *testing.T) {
	t.Parallel()
	account := ids.NewV7()
	issue := captureIssue(WorkspaceCapture{ConnectionID: account, Messaging: messagingOf(capture.MessagingConcern{
		ConnectionID: account, Provider: "zalo_oa", Concern: capture.MessagingPermissionMissing,
	})})

	if issue.Kind != crmcontracts.HomeSystemIssueKindMessaging || issue.Fix.Screen != crmcontracts.HomeSystemFixScreenMessagingAccounts {
		t.Errorf("kind %q screen %q, want messaging on the Messaging accounts page", issue.Kind, issue.Fix.Screen)
	}
	if issue.Fix.RecordId == nil || ids.UUID(*issue.Fix.RecordId) != account {
		t.Errorf("record %v, want the account %s", issue.Fix.RecordId, account)
	}
	if issue.Messaging == nil || issue.Messaging.Provider != crmcontracts.HomeSystemMessagingProviderZaloOa ||
		issue.Messaging.Concern != crmcontracts.HomeSystemMessagingConcernPermissionMissing {
		t.Errorf("messaging %+v, want Zalo OA with a missing permission", issue.Messaging)
	}
}

func TestAChannelOffTheMessagingAccountsPageStaysACaptureIssue(t *testing.T) {
	t.Parallel()
	issue := captureIssue(WorkspaceCapture{ConnectionID: ids.NewV7(), Messaging: messagingOf(capture.MessagingConcern{
		Provider: string(crmcontracts.ChannelConnectionProviderSlack), Concern: capture.MessagingStopped,
	})})

	if issue.Kind != crmcontracts.HomeSystemIssueKindCapture || issue.Messaging != nil {
		t.Errorf("kind %q messaging %+v, want a plain capture issue", issue.Kind, issue.Messaging)
	}
}

func TestEveryMessagingConcernIsOneHomeNames(t *testing.T) {
	t.Parallel()
	for _, concern := range capture.MessagingConcernKinds {
		if !crmcontracts.HomeSystemMessagingConcern(concern).Valid() {
			t.Errorf("System health counts %q, which HomeSystemMessaging.concern does not declare", concern)
		}
	}
}
