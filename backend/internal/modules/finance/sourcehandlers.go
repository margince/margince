// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package finance

// The HTTP transport for managing the accounting source. Wire concerns only;
// the store owns every gate.

import (
	"context"
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	financeapi "github.com/margince/margince/backend/internal/contracts/finance"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SyncQueue queues one pass of this workspace's sync. The composition
// implements it over the job runner; the api role never reads a source
// in-request beyond the connect check.
type SyncQueue interface {
	QueueSync(ctx context.Context) error
}

// WithSources binds the sources the connect flow offers and the queue its
// syncs go to. Without them the source endpoints answer 501.
func (h Handlers) WithSources(sources Sources, queue SyncQueue) Handlers {
	h.store = h.store.WithSources(sources)
	h.queue = queue
	return h
}

func (h Handlers) wired(w http.ResponseWriter, r *http.Request) bool {
	if h.queue == nil {
		httperr.NotImplemented(w, r, "accounting source management")
		return false
	}
	return true
}

// GetFinanceSource implements GET /finance/source.
func (h Handlers) GetFinanceSource(w http.ResponseWriter, r *http.Request) {
	state, err := h.store.SourceState(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, state)
}

// ConnectFinanceSource implements PUT /finance/source. The first sync is
// queued after the connection commits, so a failed queue leaves a connection
// the six-hourly sweep still picks up.
func (h Handlers) ConnectFinanceSource(w http.ResponseWriter, r *http.Request) {
	if !h.wired(w, r) {
		return
	}
	var req financeapi.ConnectFinanceSourceRequest
	if !httperr.DecodeClosed(w, r, &req, nil) {
		return
	}
	state, err := h.store.Connect(r.Context(), req.Provider)
	if err == nil {
		err = h.queue.QueueSync(r.Context())
	}
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, state)
}

// DisconnectFinanceSource implements DELETE /finance/source.
func (h Handlers) DisconnectFinanceSource(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Disconnect(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SyncFinanceSource implements POST /finance/source/sync.
func (h Handlers) SyncFinanceSource(w http.ResponseWriter, r *http.Request) {
	if !h.wired(w, r) {
		return
	}
	err := h.store.RequireConnected(r.Context())
	if err == nil {
		err = h.queue.QueueSync(r.Context())
	}
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusAccepted,
		commonapi.RefreshAccepted{Status: commonapi.RefreshAcceptedStatusEnqueued})
}

// ListFinanceSourceCustomers implements GET /finance/source/customers.
func (h Handlers) ListFinanceSourceCustomers(
	w http.ResponseWriter, r *http.Request, params financeapi.ListFinanceSourceCustomersParams,
) {
	customers, page, err := h.store.ListSourceCustomers(r.Context(), params.Cursor, params.Limit)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK,
		financeapi.FinanceSourceCustomerListResponse{Data: customers, Page: page})
}

// LinkFinanceSourceCustomer implements
// PUT /finance/source/customers/{external_id}/link.
func (h Handlers) LinkFinanceSourceCustomer(w http.ResponseWriter, r *http.Request, externalID string) {
	var req financeapi.LinkFinanceSourceCustomerRequest
	if !httperr.DecodeClosed(w, r, &req, nil) {
		return
	}
	companyID, err := linkCompany(req)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	customer, err := h.store.LinkCustomer(r.Context(), externalID, companyID)
	// A new link's invoices arrive only with the next pass, so the link queues
	// one rather than leave the company empty until the six-hourly sweep.
	if err == nil && h.queue != nil {
		err = h.queue.QueueSync(r.Context())
	}
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, customer)
}

// linkCompany is the company a link request names. An omitted id decodes to
// the zero UUID, which is refused by name rather than looked up as no row.
func linkCompany(req financeapi.LinkFinanceSourceCustomerRequest) (ids.CompanyID, error) {
	if err := httperr.RequireBodyID("company_id", ids.UUID(req.CompanyId)); err != nil {
		return ids.CompanyID{}, err
	}
	return ids.From[ids.CompanyKind](ids.UUID(req.CompanyId)), nil
}

// UnlinkFinanceSourceCustomer implements
// DELETE /finance/source/customers/{external_id}/link.
func (h Handlers) UnlinkFinanceSourceCustomer(w http.ResponseWriter, r *http.Request, externalID string) {
	if err := h.store.UnlinkCustomer(r.Context(), externalID); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// WithCompanyMatcher binds the engine the match suggestions use. Without it
// the suggestion endpoints answer 501.
func (h Handlers) WithCompanyMatcher(matcher CompanyMatcher) Handlers {
	h.store = h.store.WithCompanyMatcher(matcher)
	return h
}

func (h Handlers) matching(w http.ResponseWriter, r *http.Request) bool {
	if h.store.matcher == nil {
		httperr.NotImplemented(w, r, "accounting customer suggestions")
		return false
	}
	return true
}

// ListFinanceCustomerMatches implements GET /finance/source/matches.
func (h Handlers) ListFinanceCustomerMatches(
	w http.ResponseWriter, r *http.Request, params financeapi.ListFinanceCustomerMatchesParams,
) {
	if !h.matching(w, r) {
		return
	}
	matches, page, err := h.store.SuggestMatches(r.Context(), params.Cursor, params.Limit)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, financeapi.FinanceCustomerMatchListResponse{Data: matches, Page: page})
}

// ConfirmFinanceCustomerMatches implements POST /finance/source/matches. One
// pass is queued for the whole batch, as a single link queues one.
func (h Handlers) ConfirmFinanceCustomerMatches(w http.ResponseWriter, r *http.Request) {
	var req financeapi.ConfirmFinanceCustomerMatchesRequest
	if !httperr.DecodeClosed(w, r, &req, nil) {
		return
	}
	linked, err := h.store.ConfirmMatches(r.Context(), req.Matches)
	if err == nil && h.queue != nil {
		err = h.queue.QueueSync(r.Context())
	}
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, financeapi.ConfirmFinanceCustomerMatchesResponse{Data: linked})
}

// ListCompanyFinanceMatches implements GET /companies/{id}/finance-matches.
func (h Handlers) ListCompanyFinanceMatches(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.matching(w, r) {
		return
	}
	matches, err := h.store.CompanyMatches(r.Context(), ids.From[ids.CompanyKind](ids.UUID(id)))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, companiesapi.FinanceCustomerMatchList{Data: matches})
}
