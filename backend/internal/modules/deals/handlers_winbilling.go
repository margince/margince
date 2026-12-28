// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// PreviewWinBilling returns the rounded contract billing proposal.
func (h Handlers) PreviewWinBilling(w http.ResponseWriter, r *http.Request, id commonapi.Id, params dealsapi.PreviewWinBillingParams) {
	out, err := h.store.PreviewWinBilling(r.Context(), pathID[ids.DealKind](id), BillingPreviewInput{SingleLine: params.SingleLine != nil && *params.SingleLine, Months: params.Months, Model: string(params.BillingModel), AmountMinor: params.AmountMinor, Currency: params.Currency})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
