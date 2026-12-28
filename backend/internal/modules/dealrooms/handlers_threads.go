// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

import (
	"context"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// ListDealRoomThreads returns the room's conversation.
func (h Handlers) ListDealRoomThreads(w http.ResponseWriter, r *http.Request, id commonapi.Id, params dealsapi.ListDealRoomThreadsParams) {
	threads, err := h.store.ListThreads(r.Context(), pathID(id), optionalUUID(params.DocumentId))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, dealsapi.DealRoomThreadListResponse{Data: threads})
}

// OpenDealRoomThread opens a thread as the seller's side.
func (h Handlers) OpenDealRoomThread(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req commonapi.OpenDealRoomThreadRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	req.Source = sourceOrAgents(r.Context(), req.Source)
	in, err := openThreadInput(req, true)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	thread, err := h.store.OpenThread(r.Context(), pathID(id), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, thread)
}

// ReplyDealRoomThread answers in a thread as the seller's side.
func (h Handlers) ReplyDealRoomThread(w http.ResponseWriter, r *http.Request, id commonapi.Id, threadID openapi_types.UUID) {
	var req commonapi.PostDealRoomCommentRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	req.Source = sourceOrAgents(r.Context(), req.Source)
	body, source, err := commentInput(req, true)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	thread, err := h.store.Reply(r.Context(), pathID(id), ids.UUID(threadID), body, source, optionalUUID(req.RequestId))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, thread)
}

// ResolveDealRoomThread closes a thread.
func (h Handlers) ResolveDealRoomThread(w http.ResponseWriter, r *http.Request, id commonapi.Id, threadID openapi_types.UUID) {
	thread, err := h.store.ResolveThread(r.Context(), pathID(id), ids.UUID(threadID))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, thread)
}

func optionalUUID(id *openapi_types.UUID) *ids.UUID {
	if id == nil {
		return nil
	}
	u := ids.UUID(*id)
	return &u
}

// openThreadInput validates a thread opening for either side. The seller's
// transport requires a provenance source like every other seller write; the
// buyer's edge has no source to state and records the credential's.
func openThreadInput(req commonapi.OpenDealRoomThreadRequest, sellerSide bool) (OpenThreadInput, error) {
	body, err := cleanBody(req.Body)
	if err != nil {
		return OpenThreadInput{}, err
	}
	source, err := sourceFor(req.Source, sellerSide)
	if err != nil {
		return OpenThreadInput{}, err
	}
	in := OpenThreadInput{DocumentID: optionalUUID(req.DocumentId), Body: body, Source: source}
	if req.RequiredChange != nil {
		in.RequiredChange = *req.RequiredChange
	}
	// BOTH edges. The schema is shared, so a request_id the seller sent and this
	// dropped would be the contract promising something that does not happen —
	// and neither openDealRoomThread nor replyDealRoomThread appears in
	// replayableOperations, so the transport does not cover that side either.
	in.RequestID = optionalUUID(req.RequestId)
	return in, nil
}

func commentInput(req commonapi.PostDealRoomCommentRequest, sellerSide bool) (body, source string, err error) {
	body, err = cleanBody(req.Body)
	if err != nil {
		return "", "", err
	}
	source, err = sourceFor(req.Source, sellerSide)
	return body, source, err
}

// sourceOrAgents names an agent as the source when its call names none. An agent has
// one true answer to that field, so its words are not refused for leaving it out.
func sourceOrAgents(ctx context.Context, given *string) *string {
	if actor, ok := principal.Actor(ctx); given == nil && ok && actor.Type == principal.PrincipalAgent {
		return new("agent")
	}
	return given
}

func sourceFor(given *string, sellerSide bool) (string, error) {
	if !sellerSide {
		return sourceCredential, nil
	}
	if given == nil {
		return "", &fieldError{field: "source", code: codeRequired, msg: "source is required"}
	}
	if err := provenance.RefuseSource(*given); err != nil {
		return "", err
	}
	return *given, nil
}
