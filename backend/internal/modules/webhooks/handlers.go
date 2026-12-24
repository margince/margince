// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	webhooksapi "github.com/margince/margince/backend/internal/contracts/webhooks"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers is the module's transport slice; compose embeds it so the
// generated webhook stubs are shadowed by real code. The store owns the
// CRUD write shape; the deliverer (which may be nil when unconfigured)
// owns the on-demand replay of a parked delivery.
type Handlers struct {
	store     *Store
	deliverer *Deliverer
}

// NewHandlers wires the transport over a store and its deliverer. Both
// share the same *Store so replay reuses the CRUD gate + write shape.
func NewHandlers(store *Store, deliverer *Deliverer) Handlers {
	return Handlers{store: store, deliverer: deliverer}
}

// ListWebhookSubscriptions lists the workspace's subscriptions (RBAC-gated,
// existence-hiding); the signing secret is never in this view.
func (h Handlers) ListWebhookSubscriptions(w http.ResponseWriter, r *http.Request, params webhooksapi.ListWebhookSubscriptionsParams) {
	archived := storekit.LiveOnly
	if params.IncludeArchived != nil && *params.IncludeArchived {
		archived = storekit.IncludeArchived
	}
	subs, err := h.store.ListSubscriptions(r.Context(), archived)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	data := make([]webhooksapi.WebhookSubscription, 0, len(subs))
	for _, s := range subs {
		data = append(data, wireSubscription(s))
	}
	httperr.WriteJSON(w, http.StatusOK, webhooksapi.WebhookSubscriptionListResponse{
		Data: data, Page: commonapi.PageInfo{HasMore: false},
		DeliveryEnabled: h.store.DeliveryEnabled(),
	})
}

// CreateWebhookSubscription registers a subscription and returns the
// one-time signing secret; 503 when no deployment key is configured.
func (h Handlers) CreateWebhookSubscription(w http.ResponseWriter, r *http.Request) {
	var req webhooksapi.CreateWebhookSubscriptionRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in := CreateSubscriptionInput{
		TargetURL:       req.TargetUrl,
		EventTypes:      req.EventTypes,
		BodyTemplate:    req.BodyTemplate,
		BodyContentType: contentTypeOf(req.BodyContentType),
	}
	if req.CustomHeaders != nil {
		in.CustomHeaders = headerInputs(*req.CustomHeaders)
	}
	sub, secret, err := h.store.CreateSubscription(r.Context(), in)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, wireCreated(sub, secret))
}

// GetWebhookSubscription returns one subscription by id, or 404 when it is
// archived, absent, or outside the caller's scope (existence-hiding).
func (h Handlers) GetWebhookSubscription(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	sub, err := h.store.GetSubscription(r.Context(), ids.UUID(id))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireSubscription(sub))
}

// UpdateWebhookSubscription pauses/resumes or re-targets a subscription,
// guarded by the If-Match version.
func (h Handlers) UpdateWebhookSubscription(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ webhooksapi.UpdateWebhookSubscriptionParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req webhooksapi.UpdateWebhookSubscriptionRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	if err := httperr.RequireAnyField(r); err != nil {
		httperr.Write(w, r, err)
		return
	}
	in := UpdateSubscriptionInput{EventTypes: req.EventTypes, IfVersion: ifVersion}
	if req.OwnerId != nil {
		owner := ids.From[ids.UserKind](ids.UUID(*req.OwnerId))
		in.OwnerID = &owner
	}
	if req.State != nil {
		state := string(*req.State)
		in.State = &state
	}
	if req.CustomHeaders != nil {
		headers := headerInputs(*req.CustomHeaders)
		in.CustomHeaders = &headers
	}
	_, templateSent := httperr.PresentField(r, fieldBodyTemplate)
	_, contentTypeSent := httperr.PresentField(r, fieldBodyContentType)
	if templateSent || contentTypeSent {
		in.Body = &BodyFormatChange{
			TemplateSet: templateSent, Template: req.BodyTemplate,
			ContentTypeSet: contentTypeSent, ContentType: contentTypeOf(req.BodyContentType),
		}
	}
	sub, err := h.store.UpdateSubscription(r.Context(), ids.UUID(id), in)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireSubscription(sub))
}

// PreviewWebhookBody renders a body template against a sample event with
// the delivery engine; nothing is sent or stored.
func (h Handlers) PreviewWebhookBody(w http.ResponseWriter, r *http.Request) {
	var req webhooksapi.WebhookBodyPreviewRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	body, contentType, err := h.store.PreviewBody(r.Context(), req.EventType, req.BodyTemplate, contentTypeOf(req.BodyContentType))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, webhooksapi.WebhookBodyPreview{
		Body: string(body), ContentType: contentType, ByteLength: len(body),
	})
}

// ArchiveWebhookSubscription archives a subscription, stopping all delivery.
func (h Handlers) ArchiveWebhookSubscription(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	sub, err := h.store.ArchiveSubscription(r.Context(), ids.UUID(id))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireSubscription(sub))
}

// RotateWebhookSecret mints a new signing secret and returns it once; 503
// when no deployment key is configured.
func (h Handlers) RotateWebhookSecret(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	sub, secret, err := h.store.RotateSecret(r.Context(), ids.UUID(id))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireCreated(sub, secret))
}

// ListWebhookDeliveries returns a subscription's delivery attempts
// newest-first — the dead-letter inspection surface — a page at a time.
func (h Handlers) ListWebhookDeliveries(w http.ResponseWriter, r *http.Request, id commonapi.Id, params webhooksapi.ListWebhookDeliveriesParams) {
	limit := 0
	if params.Limit != nil {
		limit = *params.Limit
	}
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	deliveries, page, err := h.store.ListDeliveries(r.Context(), ids.UUID(id), limit, cursor)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	data := make([]webhooksapi.WebhookDelivery, 0, len(deliveries))
	for _, d := range deliveries {
		data = append(data, wireDelivery(d))
	}
	info := commonapi.PageInfo{HasMore: page.HasMore}
	if page.NextCursor != "" {
		info.NextCursor = &page.NextCursor
	}
	httperr.WriteJSON(w, http.StatusOK, webhooksapi.WebhookDeliveryListResponse{Data: data, Page: info})
}

// ReplayWebhookDelivery re-attempts a parked delivery on demand; 503 when
// no deployment key is configured to sign it.
func (h Handlers) ReplayWebhookDelivery(w http.ResponseWriter, r *http.Request, id commonapi.Id, deliveryID openapi_types.UUID) {
	// Replay itself refuses (ErrNotConfigured → 503) when no signing key is
	// configured, before touching state — the handler need not pre-check.
	delivery, err := h.deliverer.Replay(r.Context(), ids.UUID(id), ids.UUID(deliveryID))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireDelivery(delivery))
}
