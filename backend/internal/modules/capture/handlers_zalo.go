// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The Zalo transport. ChannelHandlers carries the admin's connect, list,
// visibility and disconnect. ZaloEventHandlers is Zalo's anonymous webhook; the
// shared gate meters the caller, caps the body and maps the receiver's refusals
// onto the wire. The receiver in compose checks the signature and stores the
// message.

import (
	"bytes"
	"context"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// zaloWebhookPath is the route Zalo delivers every Official Account's events to.
const zaloWebhookPath = "/v1/channel-events/zalo-oa"

// ZaloEventReceiver checks and stores what Zalo sends. compose implements it,
// because storing a message and queuing its filing cross into the job queue.
type ZaloEventReceiver interface {
	// Receive checks signature (the X-ZEvent-Signature header) of body against
	// the connected accounts' secret keys and stores the message that verifies.
	Receive(ctx context.Context, body []byte, signature string) (connectorsapi.ZaloWebhookReceipt, error)
}

// ZaloEventHandlers is Zalo's webhook transport. A role that composes no
// receiver leaves it zero, and the route answers 503.
type ZaloEventHandlers struct {
	receiver ZaloEventReceiver
	gate     webhookGate
	checks   SetupChecks
}

// NewZaloEventHandlers wires the transport over the receiver.
func NewZaloEventHandlers(receiver ZaloEventReceiver) ZaloEventHandlers {
	return zaloEventHandlersOn(receiver, ratelimit.New)
}

func zaloEventHandlersOn(receiver ZaloEventReceiver, newLimiter func(string, ratelimit.Kind, int, time.Duration) *ratelimit.Limiter) ZaloEventHandlers {
	return ZaloEventHandlers{
		receiver: receiver,
		gate:     newWebhookGate("zalo-oa", "Zalo Official Account", receiver != nil, newLimiter),
	}
}

// WithSetupChecks returns a copy that records each unsigned request it accepts.
func (h ZaloEventHandlers) WithSetupChecks(checks SetupChecks) ZaloEventHandlers {
	h.checks = checks
	return h
}

// WithZaloEvents returns a copy that also serves Zalo's webhook.
func (h ChannelHandlers) WithZaloEvents(events ZaloEventHandlers) ChannelHandlers {
	h.ZaloEventHandlers = events
	return h
}

// ReceiveZaloOAWebhook acknowledges setup probes and takes signed events from Zalo.
func (h ZaloEventHandlers) ReceiveZaloOAWebhook(w http.ResponseWriter, r *http.Request) {
	if !h.gate.allow(w, r) {
		return
	}
	body, ok := h.gate.body(w, r, func() ([]byte, error) { return zalo.ReadBody(r) }, zalo.ErrBodyTooLarge)
	if !ok {
		return
	}
	signature := r.Header.Get(zalo.SignatureHeader)
	unsigned := len(r.Header.Values(zalo.SignatureHeader)) == 0
	if unsigned && isEmptyZaloProbe(body) {
		h.checks.mark(r.Context(), zaloReachedKey)
		httperr.WriteJSON(w, http.StatusOK, connectorsapi.ZaloWebhookReceipt{})
		return
	}
	receipt, err := h.receiver.Receive(r.Context(), body, signature)
	if err != nil {
		h.gate.fail(w, r, err)
		return
	}
	if unsigned && isZaloRegistrationSample(body) {
		h.checks.mark(r.Context(), zaloReachedKey)
	}
	httperr.WriteJSON(w, http.StatusOK, receipt)
}

// isZaloRegistrationSample is the sample Zalo sends unsigned when the URL is
// saved; any other unsigned body is not a check of the URL.
func isZaloRegistrationSample(body []byte) bool {
	ev, err := zalo.Decode(body)
	return err == nil && ev.IsRegistrationTest()
}

func isEmptyZaloProbe(body []byte) bool {
	body = bytes.TrimSpace(body)
	return len(body) == 0 ||
		(len(body) >= 2 && body[0] == '{' && body[len(body)-1] == '}' && len(bytes.TrimSpace(body[1:len(body)-1])) == 0)
}

// CreateZaloOAConnection connects a Zalo Official Account.
func (h ChannelHandlers) CreateZaloOAConnection(w http.ResponseWriter, r *http.Request) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.CreateZaloOAConnectionRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	conn, err := h.store.ConnectZaloOA(r.Context(), ConnectZaloOARequest{
		OAID: req.OaId, AppID: req.AppId, DisplayName: req.DisplayName,
		AppSecret: req.AppSecret, OASecretKey: req.OaSecretKey,
		AccessToken: req.AccessToken, RefreshToken: req.RefreshToken, ReaderTeam: ids.UUID(req.ReaderTeamId),
	})
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, h.wireZaloOAConnection(conn))
}

// ListZaloOAConnections returns the connected Official Accounts.
func (h ChannelHandlers) ListZaloOAConnections(w http.ResponseWriter, r *http.Request) {
	if !h.composed(w, r) {
		return
	}
	conns, err := h.store.ListZaloOAConnections(r.Context())
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	data := make([]connectorsapi.ZaloOAConnection, 0, len(conns))
	for _, c := range conns {
		data = append(data, h.wireZaloOAConnection(c))
	}
	reached, read := h.setup.zaloReached(r.Context())
	list := connectorsapi.ZaloOAConnectionListResponse{Data: data, WebhookUrl: h.webhookURL(zaloWebhookPath), WebhookReachedAt: reached}
	if unread := !read; unread {
		list.WebhookReachedUnread = &unread
	}
	httperr.WriteJSON(w, http.StatusOK, list)
}

// UpdateZaloOAConnectionVisibility sets who may read the Official Account's messages.
func (h ChannelHandlers) UpdateZaloOAConnectionVisibility(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.UpdateTelegramBusinessConnectionVisibilityRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	conn, err := h.store.ChangeZaloOAVisibility(r.Context(), ids.UUID(id), string(req.MailVisibility), req.Confirm, requestedReaderTeam(req.ReaderTeamId))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, h.wireZaloOAConnection(conn))
}

// DisconnectZaloOAConnection withdraws an Official Account and destroys its secrets.
func (h ChannelHandlers) DisconnectZaloOAConnection(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	if err := h.store.DisconnectZaloOA(r.Context(), ids.UUID(id)); err != nil {
		writeChannelErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CheckZaloOAConnectionSetup renews a connected Official Account's tokens now
// and confirms the OA they open.
func (h ChannelHandlers) CheckZaloOAConnectionSetup(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	setup, err := h.store.CheckZaloSetup(r.Context(), ids.UUID(id))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, connectorsapi.ZaloOASetupResult{
		OaId: setup.OA.ID, OaName: optional.NonEmpty(setup.OA.Name), TokenExpiresAt: setup.ExpiresAt, Renewed: setup.Renewed,
	})
}

func (h ChannelHandlers) wireZaloOAConnection(c ZaloOAConnection) connectorsapi.ZaloOAConnection {
	out := connectorsapi.ZaloOAConnection{
		Id:             openapi_types.UUID(c.ID),
		CaptureEnabled: &c.CaptureEnabled, LastReceivedAt: c.LastReceivedAt, LastProcessedAt: c.LastProcessedAt, LastErrorClass: c.LastErrorClass, FailedEvents: &c.FailedEvents,
		RefusedDeliveries: &c.RefusedDeliveries, RefusedSince: c.RefusedSince, LastRefusedAt: c.LastRefusedAt, LastEchoAt: c.LastEchoAt,
		FailedMediaDownloads: &c.FailedMediaDownloads, FailedMediaSince: c.FailedMediaSince, LastFailedMediaActivityId: (*openapi_types.UUID)(c.LastFailedMedia),
		OaId:           c.OAID,
		AppId:          c.AppID,
		DisplayName:    c.DisplayName,
		OaName:         optional.NonEmpty(c.OAName),
		Status:         connectorsapi.ZaloOAConnectionStatus(c.Status),
		ConnectedAt:    c.ConnectedAt,
		WebhookUrl:     h.webhookURL(zaloWebhookPath),
		SeatId:         (*openapi_types.UUID)(c.SeatID),
		ReaderTeamId:   (*openapi_types.UUID)(c.ReaderTeam),
		TokenExpiresAt: c.TokenExpiresAt, LastRenewedAt: c.TokenRenewedAt,
		HeldColleagueBatches: new(c.HeldColleagueBatches()), ExpiredColleagueBatches: new(c.ExpiredColleagueBatches()),
	}
	if c.TokenExpiresAt != nil {
		due := c.TokenExpiresAt.Add(-ZaloRenewWithin)
		out.TokenRenewsAt = &due
	}
	if c.TokenRenewalRefusal != nil {
		refusal := connectorsapi.ZaloOAConnectionTokenRenewalRefusal(*c.TokenRenewalRefusal)
		out.TokenRenewalRefusal = &refusal
	}
	if c.Visibility != nil {
		v := connectorsapi.ZaloOAConnectionMailVisibility(*c.Visibility)
		out.MailVisibility = &v
	}
	return out
}
