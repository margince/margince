// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestPlanHomeMailLimitsOnlyTheEmail(t *testing.T) {
	t.Parallel()
	var rows []commonapi.HomeDealRow
	for range morningDealLines + 3 {
		rows = append(rows, commonapi.HomeDealRow{Id: openapi_types.UUID(ids.NewV7()), State: commonapi.HomeDealRowStateActNow, ReaderRole: commonapi.HomeDealRowReaderRoleDealOwner, CountsForToday: true})
	}
	all := homeMailCandidates(rows)
	sent := planHomeMail(rows)
	if len(all.obligations) != len(rows) || len(sent.obligations) != morningDealLines || sent.rest != 3 {
		t.Fatalf("all %d sent %d extra %d", len(all.obligations), len(sent.obligations), sent.rest)
	}
	for i, item := range all.obligations {
		if item.Id != rows[i].Id || i < morningDealLines && item.Id != sent.obligations[i].Id {
			t.Fatalf("order changed at %d", i)
		}
	}
}
