// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// Shared fixtures for the ranked worklist.

import (
	"context"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func leadReader() context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type:        principal.PrincipalHuman,
		UserID:      ids.MustParse("01a05500-0000-7000-8000-000000000001"),
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll},
	})
}

func kindsOf(row briefapi.WorklistItem) []string {
	out := make([]string, 0, len(row.Because))
	for _, because := range row.Because {
		out = append(out, string(because.Kind))
	}
	return out
}

type inquiryPage struct {
	owner ids.UUID
	leads []commonapi.Lead
}

func (p inquiryPage) ListLeads(_ context.Context, in contacts.ListLeadsInput) ([]commonapi.Lead, storekit.Page, error) {
	if !in.UnplannedWebsiteReply || in.OwnerID == nil || in.OwnerID.UUID != p.owner {
		return nil, storekit.Page{}, nil
	}
	return p.leads, storekit.Page{HasMore: true}, nil
}

func TestAnOwnedInquiryPageSkipsReviewedPitchesAndReportsItsBound(t *testing.T) {
	owner := ids.NewV7()
	ctx := principal.WithActor(leadReader(), principal.Principal{Type: principal.PrincipalHuman, UserID: ids.NewV7(), Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"activity": {Read: true}, "lead": {Read: true}}}})
	buyer := commonapi.Lead{Id: openapi_types.UUID(ids.NewV7()), OwnerId: new(openapi_types.UUID(owner)), ReplyDue: new(true)}
	vendor := buyer
	vendor.Id = openapi_types.UUID(ids.NewV7())
	ApplyLeadAdvice(&vendor, homereview.Decision{ID: "lead:" + vendor.Id.String(), LeadIntent: "vendor"})
	service := Service{taskScope: TasksOwnedBy, taskOwner: owner, websiteLeads: inquiryPage{owner, []commonapi.Lead{vendor, buyer}}}
	rows, more, note := service.websiteReplies(ctx, rankInstant)
	if note != nil || len(rows) != 1 || rows[0].item.Id != buyer.Id.String() || vendor.ReplyDue == nil || *vendor.ReplyDue {
		t.Fatalf("inquiry page: %+v, %+v", rows, note)
	}
	if !service.sourceBounds(briefapi.Attention{}, waitingRead{}, more)[sourceLeadResponse] {
		t.Fatal("an incomplete inquiry page looked complete")
	}
}
