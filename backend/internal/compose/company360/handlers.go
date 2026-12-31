// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// The HTTP transport for the company record page. Wire concerns only:
// bind the path id, refuse the modes this read cannot honestly serve, and
// hand the result to the sentinel error mapping. The service owns the
// transaction and every gate.

import (
	"net/http"

	"github.com/margince/margince/backend/internal/compose/draftvoice"
	"github.com/margince/margince/backend/internal/compose/modelfailure"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers shadows the generated GetCompany360 /
// AcknowledgeCompanyView stubs.
type Handlers struct {
	svc *Service
	// roleLane is the propose-roles model lane, or nil in a process role that
	// wired none. Held here rather than on the Service because it is the only
	// part of this composite that calls a model at all: every other section is
	// a read, and giving the whole service a lane would suggest otherwise.
	roleLane Completer
	// introLane writes the ask to a colleague, or nil in a role that wired
	// none — in which case the endpoint answers from its template rather than
	// refusing, because an introduction request is a sentence a template can
	// write honestly.
	introLane Completer
	// introRules reads the team rules the ask follows; a model draft is refused
	// when it cannot.
	introRules draftvoice.RulesReader
}

// NewHandlers binds the transport to a ready service.
func NewHandlers(svc *Service) Handlers {
	return Handlers{svc: svc}
}

// WithRoleLane binds the model lane that reads buying roles.
//
// Optional by design: without it ProposeDealRoles answers 501, which is the
// honest answer for a role there is no non-guessing way to read.
func (h Handlers) WithRoleLane(lane Completer) Handlers {
	h.roleLane = lane
	return h
}

// WithIntroLane binds the model lane that phrases an introduction request.
func (h Handlers) WithIntroLane(lane Completer, rules draftvoice.RulesReader) Handlers {
	h.introLane, h.introRules = lane, rules
	return h
}

// DraftIntroRequest implements POST /companies/{id}/intro-request-draft.
func (h Handlers) DraftIntroRequest(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body companiesapi.DraftIntroRequestJSONRequestBody
	if !httperr.Decode(w, r, &body) {
		return
	}
	req, err := introRequestFrom(body)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	draft, err := h.svc.IntroRequestDraft(r.Context(), h.introLane, h.introRules,
		ids.From[ids.CompanyKind](ids.UUID(id)), req)
	if err != nil {
		modelfailure.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, draft)
}

// introRequestFrom is the wire mapping, and the one place an omitted id is
// refused by name.
//
// Its own function because the refusal is the point: a required id the caller
// never sent decodes to the zero UUID with no error, reaches a lookup, matches
// nothing, and comes back as "that contact is not on this account" — a refusal
// about a record the caller never named and cannot connect to anything they
// did send.
func introRequestFrom(body companiesapi.DraftIntroRequestJSONRequestBody) (IntroRequest, error) {
	if err := httperr.RequireBodyID("via_user_id", ids.UUID(body.ViaUserId)); err != nil {
		return IntroRequest{}, err
	}
	req := IntroRequest{
		ViaUserID: ids.From[ids.UserKind](ids.UUID(body.ViaUserId)),
		Function:  body.Function,
	}
	// An absent contact_id is the ask for somebody at the account. A present
	// but zero one is a client bug, refused by name for the reason above.
	if body.ContactId != nil {
		if err := httperr.RequireBodyID("contact_id", ids.UUID(*body.ContactId)); err != nil {
			return IntroRequest{}, err
		}
		contact := ids.From[ids.ContactKind](ids.UUID(*body.ContactId))
		req.ContactID = &contact
	}
	// The generated type carries the enum check and never runs it, so an
	// unknown function would reach the draft and answer as a colleague mismatch.
	if req.Function != nil && !req.Function.Valid() {
		return IntroRequest{}, httperr.Validation("function", "invalid",
			"function is one of the functions the reach answer names")
	}
	// A null deal_id means "the account in general" and is an ordinary case. A
	// present-but-zero one is a client bug, and answering "that deal is not
	// open" about the nil UUID would hide it behind a plausible refusal.
	if body.DealId != nil {
		if err := httperr.RequireBodyID("deal_id", ids.UUID(*body.DealId)); err != nil {
			return IntroRequest{}, err
		}
		deal := ids.From[ids.DealKind](ids.UUID(*body.DealId))
		req.DealID = &deal
	}
	return req, nil
}

// ProposeDealRoles implements POST /deals/{id}/role-proposals.
func (h Handlers) ProposeDealRoles(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if h.roleLane == nil {
		httperr.NotImplemented(w, r, "ProposeDealRoles (no model path configured)")
		return
	}
	out, err := h.svc.ProposeRoles(r.Context(), h.roleLane, ids.From[ids.DealKind](ids.UUID(id)))
	if err != nil {
		modelfailure.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// GetCompany360 implements GET /companies/{id}/360.
func (h Handlers) GetCompany360(w http.ResponseWriter, r *http.Request, id commonapi.Id, params companiesapi.GetCompany360Params) {
	opts := AssembleOptions{OpenTaskLimit: openTaskPageLimit}
	if params.ProjectId != nil {
		projectID := ids.From[ids.ProjectKind](ids.UUID(*params.ProjectId))
		opts.ProjectID = &projectID
	}
	view, err := h.svc.AssembleScoped(r.Context(), ids.From[ids.CompanyKind](ids.UUID(id)), opts)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, view)
}

// GetCompanyGraph implements GET /companies/{id}/graph.
func (h Handlers) GetCompanyGraph(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	graph, err := h.svc.Graph(r.Context(), ids.From[ids.CompanyKind](ids.UUID(id)))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, graph)
}

// GetCompanyCoverage implements GET /companies/{id}/coverage.
func (h Handlers) GetCompanyCoverage(w http.ResponseWriter, r *http.Request, id commonapi.Id,
	params companiesapi.GetCompanyCoverageParams,
) {
	var deal *ids.DealID
	if params.DealId != nil {
		named := ids.From[ids.DealKind](ids.UUID(*params.DealId))
		deal = &named
	}
	coverage, err := h.svc.Coverage(r.Context(), ids.From[ids.CompanyKind](ids.UUID(id)), deal)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, coverage)
}

// ListCompanyContacts implements GET /companies/{id}/contacts.
func (h Handlers) ListCompanyContacts(w http.ResponseWriter, r *http.Request, id commonapi.Id,
	params companiesapi.ListCompanyContactsParams,
) {
	// A value the enum never declared is refused rather than ignored. An
	// unrecognised status silently matched nothing and answered 200 with an
	// empty page, which reads as "this account has no such contacts" — the
	// wrong answer to a typo, and indistinguishable from the right one.
	q := ContactListQuery{
		Query:  params.Q,
		Cursor: params.Cursor,
		Limit:  params.Limit,
		Sort:   string(companiesapi.ListCompanyContactsParamsSortRecommended),
	}
	if params.Status != nil {
		status := contacts.Engagement(*params.Status)
		q.Status = &status
	}
	if params.Sort != nil {
		q.Sort = string(*params.Sort)
	}
	page, err := h.svc.ContactPage(r.Context(), ids.From[ids.CompanyKind](ids.UUID(id)), q)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, page)
}

// AcknowledgeCompanyView implements POST /companies/{id}/view-ack.
func (h Handlers) AcknowledgeCompanyView(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	ack, err := h.svc.Acknowledge(r.Context(), ids.From[ids.CompanyKind](ids.UUID(id)))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, ack)
}

// DismissCompanySuggestion implements
// POST /companies/{id}/suggestions/dismiss.
func (h Handlers) DismissCompanySuggestion(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req companiesapi.DismissCompanySuggestionJSONRequestBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	var within *ids.ProjectID
	if req.ProjectId != nil {
		projectID := ids.From[ids.ProjectKind](ids.UUID(*req.ProjectId))
		within = &projectID
	}
	if err := h.svc.DismissSuggestion(r.Context(),
		ids.From[ids.CompanyKind](ids.UUID(id)), req.Fingerprint, within); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RestoreCompanySuggestion implements
// DELETE /companies/{id}/suggestions/dismiss.
func (h Handlers) RestoreCompanySuggestion(w http.ResponseWriter, r *http.Request, id commonapi.Id, params companiesapi.RestoreCompanySuggestionParams) {
	if err := h.svc.RestoreSuggestion(r.Context(),
		ids.From[ids.CompanyKind](ids.UUID(id)), params.Fingerprint); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
