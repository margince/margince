// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package leaddraft

// The HTTP transport. Wire concerns only: bind the path id, decode the optional
// body, and hand the result to the sentinel error
// mapping. The service owns every gate that matters.

import (
	"net/http"

	"github.com/margince/margince/backend/internal/compose/modelfailure"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers shadows the generated DraftLeadEmail stub.
type Handlers struct {
	svc *Service
}

// NewHandlers binds the transport to a ready service; compose constructs it
// once per process role.
func NewHandlers(svc *Service) Handlers {
	return Handlers{svc: svc}
}

// DraftLeadEmail implements POST /leads/{id}/draft-email.
func (h Handlers) DraftLeadEmail(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	req, ok := decodeRequest(w, r)
	if !ok {
		return
	}
	draft, _, err := h.svc.Draft(r.Context(), ids.From[ids.LeadKind](ids.UUID(id)), req)
	if err != nil {
		modelfailure.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, draft)
}

// decodeRequest reads the optional steering. An absent body is the ordinary
// case — "write to this lead" with nothing further to say — so it is not a
// missing field.
func decodeRequest(w http.ResponseWriter, r *http.Request) (Request, bool) {
	if r.ContentLength == 0 {
		return Request{}, true
	}
	var body leadsapi.DraftLeadEmailJSONRequestBody
	if !httperr.Decode(w, r, &body) {
		return Request{}, false
	}
	steering, err := draftfloor.NewMessageSteering(body.Intent, body.RewriteOf, body.Subject, (*string)(body.Language), body.FollowUpGuard != nil)
	if err != nil {
		httperr.Write(w, r, err)
		return Request{}, false
	}
	return Request{Intent: steering.Intent, RewriteOf: steering.RewriteOf, Subject: steering.Subject, Language: steering.Language}, true
}
