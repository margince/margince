// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package accountdraft

// The HTTP transport. Wire concerns only: bind the path id, decode the body,
// and hand the result to the sentinel error mapping. The service owns every
// gate that matters.

import (
	"net/http"

	"github.com/margince/margince/backend/internal/compose/modelfailure"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers shadows the generated DraftCompanyEmail stub.
type Handlers struct {
	svc *Service
}

// NewHandlers binds the transport to a ready service; compose constructs it
// once per process role.
func NewHandlers(svc *Service) Handlers {
	return Handlers{svc: svc}
}

// DraftCompanyEmail implements POST /companies/{id}/draft-email.
func (h Handlers) DraftCompanyEmail(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body companiesapi.DraftCompanyEmailJSONRequestBody
	if !httperr.Decode(w, r, &body) {
		return
	}
	req, err := requestFrom(body)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	draft, _, err := h.svc.Draft(r.Context(),
		ids.From[ids.CompanyKind](ids.UUID(id)), req)
	if err != nil {
		modelfailure.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, draft)
}

// requestFrom maps the wire body, refusing an omitted contact_id before it can
// become a lookup.
//
// An absent key decodes to the zero UUID with no error, so without this the
// caller would be told that a record they never named is not a contact on this
// account — a refusal about a record they cannot connect to anything they did.
func requestFrom(body companiesapi.DraftCompanyEmailJSONRequestBody) (Request, error) {
	if err := httperr.RequireBodyID("contact_id", ids.UUID(body.ContactId)); err != nil {
		return Request{}, err
	}
	req := Request{ContactID: body.ContactId.String()}
	if body.DealId != nil {
		// A null deal_id is "the account in general", which is an ordinary
		// case. A present-but-zero one is a client bug, and answering "that
		// deal is not open" about the nil UUID would hide it.
		if err := httperr.RequireBodyID("deal_id", ids.UUID(*body.DealId)); err != nil {
			return Request{}, err
		}
		req.DealID = body.DealId.String()
	}
	if body.ProjectId != nil {
		// Same rule as deal_id: null is "no project", a present-but-zero id is
		// a client bug and is named as one.
		if err := httperr.RequireBodyID("project_id", ids.UUID(*body.ProjectId)); err != nil {
			return Request{}, err
		}
		project := ids.From[ids.ProjectKind](ids.UUID(*body.ProjectId))
		req.ProjectID = &project
	}
	steering, err := draftfloor.NewMessageSteering(body.Intent, body.RewriteOf, body.Subject, (*string)(body.Language), body.FollowUpGuard != nil)
	if err != nil {
		return Request{}, err
	}
	req.Intent, req.RewriteOf, req.Subject, req.Language = steering.Intent, steering.RewriteOf, steering.Subject, steering.Language
	return req, nil
}
