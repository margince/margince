// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestHomePageRejectsReorderedDeals(t *testing.T) {
	summary := deals.ChangeSummary{Deals: 26}
	for range summary.Deals {
		summary.Bundles = append(summary.Bundles, deals.ChangeBundle{DealID: ids.From[ids.DealKind](ids.NewV7())})
	}
	first, err := changePage(summary, "")
	var page homeChangePage
	if err != nil || json.Unmarshal(first, &page) != nil || len(page.Deals) != 25 || page.Next == "" {
		t.Fatalf("first page %s %v", first, err)
	}
	next, err := changePage(summary, page.Next)
	var last homeChangePage
	if err != nil || json.Unmarshal(next, &last) != nil || len(last.Deals) != 1 || last.Deals[0].Deal != summary.Bundles[25].DealID.String() || last.Next != "" {
		t.Fatalf("last page %s %v", next, err)
	}
	summary.Bundles[0], summary.Bundles[25] = summary.Bundles[25], summary.Bundles[0]
	if _, err := changePage(summary, page.Next); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("reordered page: %v", err)
	}
}
