// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"slices"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestEverySeatReachSkipsPagesWithoutTeamBadges(t *testing.T) {
	statuses := []commonapi.EmailAccessStatus{
		commonapi.EmailAccessStatusParticipants,
		commonapi.EmailAccessStatusSelected,
		commonapi.EmailAccessStatusWithheld,
		commonapi.EmailAccessStatusWorkspace,
	}
	page := []commonapi.Activity{{}}
	for _, status := range statuses {
		page = append(page, commonapi.Activity{EmailSummary: &commonapi.EmailSummary{DisplayStatus: status}})
	}
	for _, rows := range [][]commonapi.Activity{nil, {}, page} {
		if err := withEverySeatReach(context.Background(), nil, rows); err != nil {
			t.Fatal(err)
		}
	}
	for i, status := range statuses {
		if got := page[i+1].EmailSummary.DisplayStatus; got != status {
			t.Fatalf("badge=%s, want %s", got, status)
		}
	}
}

func TestEverySeatReachAsksOnlyAboutTheTeamRowsOfAMixedPage(t *testing.T) {
	statuses := []commonapi.EmailAccessStatus{
		commonapi.EmailAccessStatusTeam,
		commonapi.EmailAccessStatusParticipants,
		commonapi.EmailAccessStatusSelected,
		commonapi.EmailAccessStatusTeam,
		commonapi.EmailAccessStatusWithheld,
		commonapi.EmailAccessStatusWorkspace,
	}
	page := []commonapi.Activity{{Id: openapi_types.UUID(ids.NewV7())}}
	var want []ids.UUID
	for _, status := range statuses {
		id := ids.NewV7()
		page = append(page, commonapi.Activity{
			Id:           openapi_types.UUID(id),
			EmailSummary: &commonapi.EmailSummary{ActivityId: openapi_types.UUID(id), DisplayStatus: status},
		})
		if status == commonapi.EmailAccessStatusTeam {
			want = append(want, id)
		}
	}
	rows := teamBadgeRows(page)
	var got []ids.UUID
	for _, row := range rows {
		got = append(got, row.id)
		if ids.UUID(row.summary.ActivityId) != row.id {
			t.Fatalf("row %s pairs the badge of %s", row.id, row.summary.ActivityId)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("asked about %v, want only the Team rows %v", got, want)
	}
}
