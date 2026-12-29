// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The WhatsApp transport. ChannelHandlers carries the admin's connect, list and
// disconnect. WhatsAppEventHandlers is Meta's anonymous webhook: it meters the
// caller, caps the body and maps the receiver's refusals onto the wire. The
// receiver in compose checks the secrets and stores the items.

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The refusals of a WhatsApp webhook call are the shared ones.
var (
	ErrWhatsAppEventRejected     = ErrChannelEventRejected
	ErrWhatsAppEventsUnavailable = ErrChannelEventsUnavailable
)

// whatsappWebhookPath is the route Meta delivers a number's events to.
const whatsappWebhookPath = "/v1/channel-events/whatsapp"

// WhatsAppEventReceiver checks and stores what Meta sends. compose implements
// it, because storing an item and queuing its filing cross into the job queue.
type WhatsAppEventReceiver interface {
	// Challenge returns the hub.challenge to echo when hub.verify_token is the
	// verify token of a connected number, and that number's connection.
	Challenge(ctx context.Context, query url.Values) (string, ids.UUID, error)
	// Receive checks signature (the X-Hub-Signature-256 header) of body against the
	// connected numbers' app secrets and stores the items that verify.
	Receive(ctx context.Context, body []byte, signature string) (connectorsapi.WhatsAppWebhookReceipt, error)
}

// WhatsAppEventHandlers is Meta's webhook transport. A role that composes no
// receiver leaves it zero, and the route answers 503.
type WhatsAppEventHandlers struct {
	receiver WhatsAppEventReceiver
	gate     webhookGate
	checks   SetupChecks
}

// NewWhatsAppEventHandlers wires the transport over the receiver.
func NewWhatsAppEventHandlers(receiver WhatsAppEventReceiver) WhatsAppEventHandlers {
	return whatsAppEventHandlersOn(receiver, ratelimit.New)
}

func whatsAppEventHandlersOn(receiver WhatsAppEventReceiver, newLimiter func(string, ratelimit.Kind, int, time.Duration) *ratelimit.Limiter) WhatsAppEventHandlers {
	return WhatsAppEventHandlers{
		receiver: receiver,
		gate:     newWebhookGate("whatsapp", "WhatsApp number", receiver != nil, newLimiter),
	}
}

// WithSetupChecks returns a copy that records each verification that matched.
func (h WhatsAppEventHandlers) WithSetupChecks(checks SetupChecks) WhatsAppEventHandlers {
	h.checks = checks
	return h
}

// VerifyWhatsAppWebhook answers Meta's subscription check with the challenge as
// plain text.
func (h WhatsAppEventHandlers) VerifyWhatsAppWebhook(w http.ResponseWriter, r *http.Request, _ connectorsapi.VerifyWhatsAppWebhookParams) {
	if !h.gate.allow(w, r) {
		return
	}
	challenge, connection, err := h.receiver.Challenge(r.Context(), r.URL.Query())
	if err != nil {
		h.gate.fail(w, r, err)
		return
	}
	h.checks.mark(r.Context(), whatsappVerifiedKey(connection))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	//craft:ignore swallowed-errors the status line is already on the wire, so a failed write (the caller left) has no channel back
	//nolint:gosec // G705: the challenge is echoed only after a connected number's verify token matched, as nosniff text/plain
	_, _ = io.WriteString(w, challenge)
}

// ReceiveWhatsAppWebhook takes one signed delivery from Meta.
func (h WhatsAppEventHandlers) ReceiveWhatsAppWebhook(w http.ResponseWriter, r *http.Request) {
	if !h.gate.allow(w, r) {
		return
	}
	body, ok := h.gate.body(w, r, func() ([]byte, error) { return whatsapp.ReadBody(w, r) }, whatsapp.ErrBodyTooLarge)
	if !ok {
		return
	}
	receipt, err := h.receiver.Receive(r.Context(), body, r.Header.Get("X-Hub-Signature-256"))
	if err != nil {
		h.gate.fail(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, receipt)
}

// CreateWhatsAppConnection connects a WhatsApp Business number and returns its
// webhook verification token.
func (h ChannelHandlers) CreateWhatsAppConnection(w http.ResponseWriter, r *http.Request) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.CreateWhatsAppConnectionRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in := ConnectWhatsAppRequest{
		WABAID: req.WabaId, PhoneNumberID: req.PhoneNumberId, DisplayPhone: req.DisplayPhoneNumber,
		AccessToken: req.AccessToken, AppSecret: req.AppSecret, ReaderTeam: ids.UUID(req.ReaderTeamId),
	}
	var out connectorsapi.WhatsAppConnectionCreated
	if req.Verify != nil && *req.Verify {
		conn, verifyToken, setup, err := h.store.VerifyAndConnectWhatsApp(r.Context(), in)
		if err != nil {
			writeChannelErr(w, r, err)
			return
		}
		wired := wireWhatsAppSetup(setup)
		out = connectorsapi.WhatsAppConnectionCreated{Connection: h.wireWhatsAppConnection(r.Context(), conn), VerifyToken: verifyToken, Setup: &wired}
	} else {
		conn, verifyToken, err := h.store.ConnectWhatsApp(r.Context(), in)
		if err != nil {
			writeChannelErr(w, r, err)
			return
		}
		out = connectorsapi.WhatsAppConnectionCreated{Connection: h.wireWhatsAppConnection(r.Context(), conn), VerifyToken: verifyToken}
	}
	httperr.WriteJSON(w, http.StatusCreated, out)
}

// ListWhatsAppConnections returns the connected WhatsApp numbers.
func (h ChannelHandlers) ListWhatsAppConnections(w http.ResponseWriter, r *http.Request) {
	if !h.composed(w, r) {
		return
	}
	conns, err := h.store.ListWhatsAppConnections(r.Context())
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, connectorsapi.WhatsAppConnectionListResponse{Data: h.wireWhatsAppConnections(r.Context(), conns)})
}

// DisconnectWhatsAppConnection withdraws a number and destroys its secrets.
func (h ChannelHandlers) DisconnectWhatsAppConnection(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	if err := h.store.DisconnectWhatsApp(r.Context(), ids.UUID(id)); err != nil {
		writeChannelErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h ChannelHandlers) wireWhatsAppConnection(ctx context.Context, c WhatsAppConnection) connectorsapi.WhatsAppConnection {
	return h.wireWhatsAppConnections(ctx, []WhatsAppConnection{c})[0]
}

// wireWhatsAppConnections reads every number's setup mark in one round trip.
func (h ChannelHandlers) wireWhatsAppConnections(ctx context.Context, conns []WhatsAppConnection) []connectorsapi.WhatsAppConnection {
	keys := make([]string, len(conns))
	for i, c := range conns {
		keys[i] = whatsappVerifiedKey(c.ID)
	}
	// Any mark of a number's own token counts, so an unread one waits as none.
	verified, _ := h.setup.lastOf(ctx, keys)
	wired := make([]connectorsapi.WhatsAppConnection, len(conns))
	for i, c := range conns {
		wired[i] = h.wireWhatsAppNumber(c, verified[i])
	}
	return wired
}

func (h ChannelHandlers) wireWhatsAppNumber(c WhatsAppConnection, verifiedAt *time.Time) connectorsapi.WhatsAppConnection {
	return connectorsapi.WhatsAppConnection{
		Id:             openapi_types.UUID(c.ID),
		CaptureEnabled: &c.CaptureEnabled, LastReceivedAt: c.LastReceivedAt, LastProcessedAt: c.LastProcessedAt, LastErrorClass: c.LastErrorClass, FailedEvents: &c.FailedEvents,
		RefusedDeliveries: &c.RefusedDeliveries, RefusedSince: c.RefusedSince, LastRefusedAt: c.LastRefusedAt,
		FailedMediaDownloads: &c.FailedMediaDownloads, FailedMediaSince: c.FailedMediaSince, LastFailedMediaActivityId: (*openapi_types.UUID)(c.LastFailedMedia),
		WebhookVerifiedAt:  verifiedAt,
		LastEchoAt:         c.LastEchoAt,
		WabaId:             c.WABAID,
		PhoneNumberId:      c.PhoneNumberID,
		DisplayPhoneNumber: c.DisplayPhone,
		Status:             connectorsapi.WhatsAppConnectionStatus(c.Status),
		ConnectedAt:        c.ConnectedAt,
		WebhookUrl:         h.webhookURL(whatsappWebhookPath),
		SeatId:             (*openapi_types.UUID)(c.SeatID),
		ReaderTeamId:       (*openapi_types.UUID)(c.ReaderTeam),
		MailVisibility:     optionalWhatsAppVisibility(c.Visibility),
		TokenExpiresAt:     c.TokenExpiresAt,
		TokenWarnsAt:       whatsappTokenWarnsAt(c.TokenExpiresAt),
		SignupKind:         wireSignupKind(c.SignupKind),
	}
}

func wireSignupKind(kind *WhatsAppSignupKind) *connectorsapi.WhatsAppConnectionSignupKind {
	if kind == nil {
		return nil
	}
	wired := connectorsapi.WhatsAppConnectionSignupKind(*kind)
	return &wired
}

func whatsappTokenWarnsAt(expiresAt *time.Time) *time.Time {
	if expiresAt == nil {
		return nil
	}
	warns := expiresAt.Add(-WhatsAppTokenWarnWithin)
	return &warns
}

func optionalWhatsAppVisibility(v *string) *connectorsapi.WhatsAppConnectionMailVisibility {
	if v == nil {
		return nil
	}
	wire := connectorsapi.WhatsAppConnectionMailVisibility(*v)
	return &wire
}

// UpdateWhatsAppConnectionVisibility sets who may read the number's messages.
func (h ChannelHandlers) UpdateWhatsAppConnectionVisibility(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.UpdateTelegramBusinessConnectionVisibilityRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	conn, err := h.store.ChangeWhatsAppVisibility(r.Context(), ids.UUID(id), string(req.MailVisibility), req.Confirm, requestedReaderTeam(req.ReaderTeamId))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, h.wireWhatsAppConnection(r.Context(), conn))
}
