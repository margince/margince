// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The two verbs that let a contact state and unstate a fact, beside the correct
// and confirm verbs in handlers_company.go rather than in it: that file
// is near the length ceiling, and the four together are one story a reader
// follows across two short files more easily than one long one.

// CreateCompanyFact records a fact a contact states about a company.
//
// A crawl reads what a page publishes, and most of what a rep knows was never
// published — so without this the fact list could only ever hold what a machine
// happened to find.
func (h Handlers) CreateCompanyFact(w http.ResponseWriter, r *http.Request,
	id commonapi.Id, _ companiesapi.CreateCompanyFactParams,
) {
	var req companiesapi.CreateCompanyFactRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.CreateCompanyFact(r.Context(),
		pathID[ids.CompanyKind](id),
		FactCreateInput{
			Category: string(req.Category),
			Field:    req.Field,
			Value:    req.Value,
		})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, out)
}

// DeleteCompanyFact removes a fact this company does not state.
//
// 204 rather than the removed row: the row is gone, and answering with a body
// describing it would invite a reader to believe it is still there.
func (h Handlers) DeleteCompanyFact(w http.ResponseWriter, r *http.Request,
	id commonapi.Id, factKey commonapi.FactKey,
	_ companiesapi.DeleteCompanyFactParams,
) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteCompanyFact(r.Context(),
		pathID[ids.CompanyKind](id), factKey,
		FactWriteInput{IfVersion: ifVersion}); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
