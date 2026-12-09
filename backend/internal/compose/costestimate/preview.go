// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package costestimate

import (
	"context"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// SharedYields reads a shared mailbox's yields by the id its mailbox carries.
type SharedYields struct{ Registry *capture.Registry }

// BackfillYields reads the yields of the shared mailbox the mailbox names.
func (y SharedYields) BackfillYields(ctx context.Context, mailbox capture.Mailbox, _ ids.UserID, windowMonths int) (capture.BackfillYields, error) {
	return y.Registry.SharedBackfillYields(ctx, mailbox.ID, windowMonths)
}

// ApplyTo writes the estimate onto a backfill preview's wire fields, so a
// member's preview and a shared mailbox's preview show the same cost.
func (c BackfillCost) ApplyTo(preview *crmcontracts.BackfillPreview) {
	tokens := int(c.InputTokens)
	preview.EstimatedAiTokens = &tokens
	quality := crmcontracts.BackfillPreviewEstimateQuality(c.Quality)
	preview.EstimateQuality = &quality
	// Nothing priced leaves the cost absent: a silent 0 is the worst number a
	// consent surface can show. A local $0 prices with HasCost set.
	if c.HasCost {
		costMinor := int(c.CostMinor)
		preview.EstimatedCostMinor = &costMinor
		preview.Currency = &c.Currency
	}
}

// FolderCounts names each folder a preview counted; nil when it counted none.
func FolderCounts(in []connector.FolderCount) *[]crmcontracts.BackfillFolderCount {
	if len(in) == 0 {
		return nil
	}
	out := make([]crmcontracts.BackfillFolderCount, 0, len(in))
	for _, f := range in {
		out = append(out, crmcontracts.BackfillFolderCount{Name: f.Name, Count: f.Count})
	}
	return &out
}
