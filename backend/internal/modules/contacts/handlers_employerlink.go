// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// WithConsumerMail is Store.WithConsumerMail for the store behind these handlers.
func (h Handlers) WithConsumerMail(read ConsumerMailReader) Handlers {
	h.store = h.store.WithConsumerMail(read)
	return h
}

// LinkContactEmployer serves POST /contacts/{id}/employer.
func (h Handlers) LinkContactEmployer(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ contactsapi.LinkContactEmployerParams) {
	var req contactsapi.LinkContactEmployerRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	linked, err := h.store.LinkContactEmployer(r.Context(), pathID[ids.ContactKind](id), LinkEmployerInput{
		CompanyID:   idArg[ids.CompanyKind](req.CompanyId),
		CompanyName: req.CompanyName,
		Title:       req.Title,
	})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, contactsapi.LinkContactEmployerResult{
		Contact:        linked.Contact,
		CompanyId:      openapi_types.UUID(linked.CompanyID.UUID),
		CompanyCreated: linked.CompanyCreated,
		CompanyDomain:  linked.CompanyDomain,
		RelationshipId: openapi_types.UUID(linked.edge.ID),
	})
}

// ListCompanyLinkCandidates serves GET /companies/{id}/link-candidates.
func (h Handlers) ListCompanyLinkCandidates(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	candidates, truncated, err := h.store.ListLinkCandidates(r.Context(), pathID[ids.CompanyKind](id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	data := make([]companiesapi.CompanyLinkCandidate, 0, len(candidates))
	for _, c := range candidates {
		data = append(data, companiesapi.CompanyLinkCandidate{
			ContactId: openapi_types.UUID(c.ContactID.UUID),
			FullName:  c.FullName,
			Title:     c.Title,
			Email:     c.Email,
			Employer:  c.Employer,
		})
	}
	httperr.WriteJSON(w, http.StatusOK, companiesapi.CompanyLinkCandidateList{Data: data, Truncated: truncated})
}

// maxAddressQuery is the contract's maxLength for the asked address, which the
// generated params type does not enforce.
const maxAddressQuery = 320

// GetCompanyForAddress serves GET /companies/for-address.
func (h Handlers) GetCompanyForAddress(w http.ResponseWriter, r *http.Request, params companiesapi.GetCompanyForAddressParams) {
	if err := httperr.RequireWithin("email", params.Email, maxAddressQuery); err != nil {
		httperr.Write(w, r, err)
		return
	}
	company, found, err := h.store.CompanyForAddress(r.Context(), params.Email)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	var out companiesapi.CompanyForAddress
	if found {
		out.Company = &company
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// LinkCompanyContacts serves POST /companies/{id}/link-contacts.
func (h Handlers) LinkCompanyContacts(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ companiesapi.LinkCompanyContactsParams) {
	var req companiesapi.LinkCompanyContactsRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	contactIDs := make([]ids.UUID, 0, len(req.ContactIds))
	for _, contactID := range req.ContactIds {
		contactIDs = append(contactIDs, ids.UUID(contactID))
	}
	edges, err := h.store.LinkCompanyContacts(r.Context(), pathID[ids.CompanyKind](id), contactIDs)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	data := make([]commonapi.Relationship, 0, len(edges))
	for _, edge := range edges {
		data = append(data, wireRelationship(edge))
	}
	httperr.WriteJSON(w, http.StatusCreated, companiesapi.LinkCompanyContactsResult{Data: data})
}
