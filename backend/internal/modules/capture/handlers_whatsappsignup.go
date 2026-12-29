// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// ErrWhatsAppSignupExpired is a request with no pending signup of this admin:
// none was started, it expired, or a connected number used it.
var ErrWhatsAppSignupExpired = errors.New("capture: no whatsapp signup is pending for this admin")

// WhatsAppSignupSession holds a finished login until the admin connects a
// number. compose keeps it, because it is tied to the admin's browser and the
// signed state of the login.
type WhatsAppSignupSession interface {
	// Pending answers the Meta app and the grant this admin's browser holds, or
	// ErrWhatsAppSignupExpired.
	Pending(r *http.Request) (whatsapp.SignupApp, WhatsAppGrant, error)
	// Clear ends the pending signup in this browser.
	Clear(w http.ResponseWriter)
}

// WithWhatsAppSignup returns a copy whose signup routes read session.
func (h ChannelHandlers) WithWhatsAppSignup(session WhatsAppSignupSession) ChannelHandlers {
	h.signup = session
	return h
}

// ExchangeWhatsAppSignup trades the login dialog's code for a grant.
func (h ChannelHandlers) ExchangeWhatsAppSignup(ctx context.Context, app whatsapp.SignupApp, code, redirectURI string, coexistence bool) (WhatsAppGrant, error) {
	if h.store == nil {
		return WhatsAppGrant{}, ErrChannelWiringIncomplete
	}
	return h.store.ExchangeWhatsAppSignup(ctx, app, code, redirectURI, coexistence)
}

// ListWhatsAppSignupNumbers lists the numbers the pending signup reaches.
func (h ChannelHandlers) ListWhatsAppSignupNumbers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	app, grant, ok := h.pendingSignup(w, r)
	if !ok {
		return
	}
	numbers, err := h.store.WhatsAppSignupNumbers(r.Context(), app, grant)
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	data := make([]connectorsapi.WhatsAppSignupNumber, 0, len(numbers))
	for _, n := range numbers {
		wired := connectorsapi.WhatsAppSignupNumber{WabaId: n.WABAID, Number: wirePhoneNumber(n.Number), ConnectionId: (*openapi_types.UUID)(n.Connection)}
		if n.Connection != nil {
			renewal := connectorsapi.WhatsAppSignupNumberRenewal(n.Renewal)
			wired.Renewal = &renewal
		}
		data = append(data, wired)
	}
	httperr.WriteJSON(w, http.StatusOK, connectorsapi.WhatsAppSignupNumberList{Data: data})
}

// CompleteWhatsAppSignup connects the picked number, or renews it when it is
// connected already, and ends the pending signup.
func (h ChannelHandlers) CompleteWhatsAppSignup(w http.ResponseWriter, r *http.Request) {
	app, grant, ok := h.pendingSignup(w, r)
	if !ok {
		return
	}
	var req connectorsapi.CompleteWhatsAppSignupRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	var readerTeam ids.UUID
	if req.ReaderTeamId != nil {
		readerTeam = ids.UUID(*req.ReaderTeamId)
	}
	var renews ids.UUID
	if req.RenewsConnectionId != nil {
		renews = ids.UUID(*req.RenewsConnectionId)
	}
	conn, verifyToken, setup, err := h.store.ConnectWhatsAppSignup(r.Context(), app, grant, WhatsAppSignupRequest{
		WABAID: req.WabaId, PhoneNumberID: req.PhoneNumberId, ReaderTeam: readerTeam, RenewsConnection: renews,
	}, optional.OrEmpty(h.webhookURL(whatsappWebhookPath)))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	h.signup.Clear(w)
	wired := wireWhatsAppSetup(setup)
	httperr.WriteJSON(w, signupStatus(setup), connectorsapi.WhatsAppConnectionCreated{
		Connection: h.wireWhatsAppConnection(r.Context(), conn), VerifyToken: verifyToken, Setup: &wired,
	})
}

// signupStatus answers a renewal with 200, since it changes a connection in
// place, and a new number with 201.
func signupStatus(setup WhatsAppSetup) int {
	if setup.Renewed {
		return http.StatusOK
	}
	return http.StatusCreated
}

func (h ChannelHandlers) pendingSignup(w http.ResponseWriter, r *http.Request) (whatsapp.SignupApp, WhatsAppGrant, bool) {
	if !h.composed(w, r) {
		return whatsapp.SignupApp{}, WhatsAppGrant{}, false
	}
	if h.signup == nil {
		writeChannelErr(w, r, ErrChannelWiringIncomplete)
		return whatsapp.SignupApp{}, WhatsAppGrant{}, false
	}
	app, grant, err := h.signup.Pending(r)
	if errors.Is(err, ErrWhatsAppSignupExpired) {
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusNotFound, Code: "whatsapp_signup_expired",
			Detail: "No WhatsApp signup is waiting in this browser. It expires after ten minutes and ends once a number is connected. Start Connect with Meta again.",
		})
		return whatsapp.SignupApp{}, WhatsAppGrant{}, false
	}
	if err != nil {
		writeChannelErr(w, r, err)
		return whatsapp.SignupApp{}, WhatsAppGrant{}, false
	}
	return app, grant, true
}
