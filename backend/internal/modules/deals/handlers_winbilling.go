// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"net/http"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// PreviewWinBilling returns the rounded contract billing proposal.
func (h Handlers) PreviewWinBilling(w http.ResponseWriter, r *http.Request, id crmcontracts.Id, params crmcontracts.PreviewWinBillingParams) {
	out, err := h.store.PreviewWinBilling(r.Context(), pathID[ids.DealKind](id), BillingPreviewInput{Months: params.Months, Model: string(params.BillingModel), AmountMinor: params.AmountMinor, Currency: params.Currency})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
