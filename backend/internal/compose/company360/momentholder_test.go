// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A task is held by its assignee and a commitment by the colleague who took it
// over. The account card tells the reader's promises from a colleague's by it.
func TestEachPromiseOnTheAccountNamesWhoHoldsIt(t *testing.T) {
	assignee, taker := ids.NewV7(), ids.NewV7()
	tasks := []companiesapi.Company360NextStep{{
		ActivityId: openapi_types.UUID(ids.NewV7()), AssigneeId: new(openapi_types.UUID(assignee)),
	}}
	claims := []contacts.CompanyCommitment{{ID: ids.NewV7(), TakenBy: &taker}, {ID: ids.NewV7()}}

	items := accountPromises(tasks, nil, claims, time.UTC)
	if len(items) != 3 {
		t.Fatalf("owed promises = %d, want the task and both commitments", len(items))
	}
	for i, want := range []ids.UUID{assignee, taker, {}} {
		if items[i].Holder != want {
			t.Errorf("promise %d is held by %s, want %s", i, items[i].Holder, want)
		}
	}
}
