// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package costestimate

import crmcontracts "github.com/margince/margince/backend/internal/contracts"

// ApplyTo writes the estimate onto a backfill preview's wire fields, so a
// member's preview and a shared mailbox's preview show the same cost.
func (c BackfillCost) ApplyTo(preview *crmcontracts.BackfillPreview) {
	tokens := int(c.InputTokens)
	preview.EstimatedAiTokens = &tokens
	quality := crmcontracts.BackfillPreviewEstimateQuality(c.Quality)
	preview.EstimateQuality = &quality
	// Nothing priced leaves the cost absent: a silent 0 is the worst number a
	// consent surface can show. A genuine local $0 prices with HasCost set.
	if c.HasCost {
		costMinor := int(c.CostMinor)
		preview.EstimatedCostMinor = &costMinor
		preview.Currency = &c.Currency
	}
}
