// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companybrief

import (
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestTheBriefInputLeavesOutANoteWhoseChangeWasOverruled(t *testing.T) {
	t.Parallel()
	note := func(overruled bool) commonapi.Activity {
		subject := "Margince updated this deal"
		return commonapi.Activity{
			Id: openapi_types.UUID(ids.NewV7()), Kind: commonapi.ActivityKindNote,
			OccurredAt: clocktest.Now(t), Subject: &subject, ChangeOverruled: &overruled,
		}
	}
	stale, standing := note(true), note(false)
	view := companiesapi.Company360{Activities: &commonapi.ActivityListResponse{Data: []commonapi.Activity{stale, standing}}}
	var in Input
	foldRecent(view, &in)
	if len(in.Recent) != 1 || in.Recent[0].ID != standing.Id.String() {
		t.Fatalf("recent = %+v, want only the note whose change stands", in.Recent)
	}
}
