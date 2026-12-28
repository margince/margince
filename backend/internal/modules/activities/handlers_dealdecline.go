// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"net/http"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// DeclineActivityDeal implements (POST /activities/{id}/deal-decline).
func (h Handlers) DeclineActivityDeal(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req activitiesapi.DeclineActivityDealRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	var deal *ids.UUID
	if req.DealId != nil {
		declined := ids.UUID(*req.DealId)
		deal = &declined
	}
	wholeConversation := req.Conversation != nil && *req.Conversation
	if wholeConversation && deal == nil {
		writeStoreErr(w, r, httperr.Validation("deal_id", codeRequired, "name the deal the conversation is not about"))
		return
	}
	var out activitiesapi.ActivityDealDecline
	var err error
	if wholeConversation {
		out, err = h.store.DeclineConversationDeal(r.Context(), pathID[ids.ActivityKind](id), *deal)
	} else {
		out, err = h.store.DeclineDeal(r.Context(), pathID[ids.ActivityKind](id), deal)
	}
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// SetActivityDealRelevance implements (PUT /activities/{id}/deal-relevance).
func (h Handlers) SetActivityDealRelevance(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req activitiesapi.SetActivityDealRelevanceRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.SetDealRelevance(r.Context(), pathID[ids.ActivityKind](id), ids.UUID(req.DealId), string(req.DealRelevance))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
