// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package finance

// The HTTP transport for the finance mirror. Wire concerns only: bind the path
// id and hand the result to the sentinel error mapping. The store owns every
// gate.

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	financeapi "github.com/margince/margince/backend/internal/contracts/finance"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers shadows the generated finance stubs.
type Handlers struct {
	store *Store
	queue SyncQueue
}

// NewHandlers binds the transport to the pool the mirror is read through.
// NewHandlers builds the module's HTTP surface over a workspace-bound handle.
func NewHandlers(db *database.DB, rates Rates) Handlers {
	return Handlers{store: NewStore(db, rates)}
}

// GetCompanyFinanceSummary implements
// GET /companies/{id}/finance-summary.
func (h Handlers) GetCompanyFinanceSummary(
	w http.ResponseWriter, r *http.Request, id commonapi.Id,
) {
	summary, err := h.store.SummaryFor(r.Context(),
		ids.From[ids.CompanyKind](ids.UUID(id)))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, summary)
}

// GetCustomerPayments keeps Home and agent reads on the same scoped store path.
func (h Handlers) GetCustomerPayments(w http.ResponseWriter, r *http.Request, params financeapi.GetCustomerPaymentsParams) {
	summary, err := h.store.CustomerPayments(r.Context(), params.Cursor, params.Limit)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, summary)
}
