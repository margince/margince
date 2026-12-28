// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft

// The HTTP transport. Wire concerns only: bind the path id, decode the optional
// body, and hand the result to the sentinel error
// mapping. The service owns every gate that matters.

import (
	"net/http"

	"github.com/margince/margince/backend/internal/compose/modelfailure"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers shadows the generated DraftContactEmail stub.
type Handlers struct {
	svc *Service
}

// NewHandlers binds the transport to a ready service; compose constructs it
// once per process role.
func NewHandlers(svc *Service) Handlers {
	return Handlers{svc: svc}
}

// DraftContactEmail implements POST /contacts/{id}/draft-email.
func (h Handlers) DraftContactEmail(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	req, ok := decodeRequest(w, r)
	if !ok {
		return
	}
	draft, _, err := h.svc.Draft(r.Context(), ids.From[ids.ContactKind](ids.UUID(id)), req)
	if err != nil {
		modelfailure.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, draft)
}

// decodeRequest reads the optional steering. An absent body is the ordinary
// case — "write to this contact" with nothing further to say — so it is not a
// missing field.
func decodeRequest(w http.ResponseWriter, r *http.Request) (Request, bool) {
	if r.ContentLength == 0 {
		return Request{}, true
	}
	var body contactsapi.DraftContactEmailJSONRequestBody
	if !httperr.Decode(w, r, &body) {
		return Request{}, false
	}
	steering, err := draftfloor.NewMessageSteering(body.Intent, body.RewriteOf, body.Subject, (*string)(body.Language), body.FollowUpGuard != nil)
	if err != nil {
		httperr.Write(w, r, err)
		return Request{}, false
	}
	req := Request{Intent: steering.Intent, RewriteOf: steering.RewriteOf, Subject: steering.Subject, Language: steering.Language}
	if body.AboutActivityId != nil {
		about := ids.From[ids.ActivityKind](ids.UUID(*body.AboutActivityId))
		req.AboutActivityID = &about
	}
	if body.AlsoTo != nil {
		if len(*body.AlsoTo) > MaxAlsoTo {
			httperr.Write(w, r, httperr.Validation("also_to", "too_many", "a draft may name at most 24 further recipients"))
			return Request{}, false
		}
		for _, id := range *body.AlsoTo {
			req.AlsoTo = append(req.AlsoTo, ids.From[ids.ContactKind](ids.UUID(id)))
		}
	}
	if body.ProjectId != nil {
		// A null project_id is "the contact in general", which is ordinary. A
		// present-but-zero one is a client bug, and answering "not part of
		// that project" about the nil UUID would hide it.
		if err := httperr.RequireBodyID("project_id", ids.UUID(*body.ProjectId)); err != nil {
			httperr.Write(w, r, err)
			return Request{}, false
		}
		project := ids.From[ids.ProjectKind](ids.UUID(*body.ProjectId))
		req.ProjectID = &project
	}
	if body.DealId != nil {
		if err := httperr.RequireBodyID("deal_id", ids.UUID(*body.DealId)); err != nil {
			httperr.Write(w, r, err)
			return Request{}, false
		}
		deal := ids.From[ids.DealKind](ids.UUID(*body.DealId))
		req.DealID = &deal
	}
	return req, true
}
