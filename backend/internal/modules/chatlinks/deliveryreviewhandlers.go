// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// GetChannelDeliveryReview exposes delivery repair through the existing record authority.
func (h Handlers) GetChannelDeliveryReview(w http.ResponseWriter, r *http.Request, kind connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	review, err := h.store.DeliveryReview(r.Context(), string(kind), ids.UUID(id))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireDeliveryReview(review))
}

// ReviewChannelDeliveries applies explicit recovery choices through record management authority.
func (h Handlers) ReviewChannelDeliveries(w http.ResponseWriter, r *http.Request, kind connectorsapi.ChannelLinkRecordType, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var in connectorsapi.ReviewChannelDeliveryRequest
	if !httperr.Decode(w, r, &in) {
		return
	}
	input, err := deliveryReviewInput(in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	review, err := h.store.ReviewDeliveries(r.Context(), string(kind), ids.UUID(id), input)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireDeliveryReview(review))
}

func wireDeliveryReview(review DeliveryReview) connectorsapi.ChannelDeliveryReview {
	out := connectorsapi.ChannelDeliveryReview{LinkId: openapi_types.UUID(review.Link), OverviewCardPaused: review.CardPaused, Deliveries: make([]connectorsapi.ChannelUncertainDelivery, 0, len(review.Deliveries))}
	out.ProviderCopies = &connectorsapi.ChannelProviderCopies{RetainedMessages: review.Copies.RetainedMessages, ConfirmedRedactions: review.Copies.ConfirmedRedactions, UnverifiedWithdrawals: review.Copies.UnverifiedWithdrawals, UnconfirmedDeliveries: review.Copies.UnconfirmedDeliveries}
	for _, item := range review.Deliveries {
		out.Deliveries = append(out.Deliveries, connectorsapi.ChannelUncertainDelivery{Id: openapi_types.UUID(item.ID), State: connectorsapi.ChannelUncertainDeliveryState(item.State), CreatedAt: item.Created, UpdateCount: item.Updates, OverviewCard: item.Card})
	}
	return out
}
