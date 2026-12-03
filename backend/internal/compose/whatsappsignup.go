// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// WhatsApp Embedded Signup through a full-page redirect to Meta's login dialog.
// The signed state names the admin and expires with connectStateTTL. It must
// match a nonce cookie the callback clears, so it works once and only in the
// browser that started it. The callback holds the business's token, sealed, in a cookie
// bound to the admin and the company until the admin picks a number. Nothing is
// written to the database before that pick.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/whatsappsignup"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
)

const (
	whatsappSignupProvider = "channel:whatsapp"
	whatsappSignupCSRF     = "whatsapp_signup_csrf"
)

// errWhatsAppSignupApp is an installation without a Meta app that names an
// Embedded Signup configuration.
var errWhatsAppSignupApp = errors.New("compose: no Meta app with an Embedded Signup configuration is stored")

func (h messengerOAuthHandlers) whatsappSignupCallbackURL() string {
	base := h.cfg.APIBaseURL
	if base == "" {
		base = h.cfg.PublicBaseURL
	}
	return strings.TrimRight(base, "/") + whatsappsignup.Path + "/callback"
}

// whatsappSignupApp resolves the installation's Meta app for a signup.
func (s *Server) whatsappSignupApp(ctx context.Context) (whatsapp.SignupApp, error) {
	if !s.cfg.canSignState() || s.connectorAppHandlers.store == nil {
		return whatsapp.SignupApp{}, errWhatsAppSignupApp
	}
	app, ok, err := appCredentialsFrom(s.connectorAppHandlers.store, capture.AppProviderMeta)(ctx)
	if err != nil {
		return whatsapp.SignupApp{}, err
	}
	if !ok || app.ConfigID == "" {
		return whatsapp.SignupApp{}, errWhatsAppSignupApp
	}
	return whatsapp.SignupApp{ID: app.ClientID, Secret: app.ClientSecretRef, ConfigID: app.ConfigID}, nil
}

// withWhatsAppSignup composes the signup on the messenger consent transport,
// whose state key and callback base it shares.
func withWhatsAppSignup(s *Server, pool *pgxpool.Pool) {
	h := s.messengerOAuthHandlers
	s.addRedirectURI(capture.AppProviderMeta, "channel_connect", h.whatsappSignupCallbackURL())
	company := func(ctx context.Context) (ids.UUID, error) {
		live, err := database.ProvenWorkspace(ctx, pool)
		return live.UUID, err
	}
	session, err := whatsappsignup.New([]byte(h.cfg.StateKey), connectStateTTL, h.now, company, s.whatsappSignupApp)
	if err != nil || !h.cfg.canSignState() {
		return
	}
	s.whatsappSignup = session
	s.channelHandlers = s.WithWhatsAppSignup(session)
}

// StartWhatsAppSignup answers the address of Meta's login dialog.
func (s Server) StartWhatsAppSignup(w http.ResponseWriter, r *http.Request) {
	actor, ok := signedInHuman(w, r)
	if !ok {
		return
	}
	if !auth.SeatAdmitsWrites(r.Context()) {
		httperr.Write(w, r, apperrors.ErrSeatTierInsufficient)
		return
	}
	if err := auth.Require(r.Context(), "channel_connection", principal.ActionCreate); err != nil {
		httperr.Write(w, r, err)
		return
	}
	var in crmcontracts.StartWhatsAppSignupRequest
	if !httperr.Decode(w, r, &in) {
		return
	}
	app, err := s.whatsappSignupApp(r.Context())
	if err != nil {
		httperr.ServiceUnavailable(w, r, "Set up the Meta app with its Embedded Signup configuration id in Messaging providers before connecting WhatsApp this way.")
		return
	}
	h := s.messengerOAuthHandlers
	state := connectState{User: actor.UserID, Provider: whatsappSignupProvider, Version: stateVersionNamespacedCSRF}
	state.Coexistence = in.Coexistence != nil && *in.Coexistence
	state.Nonce = setCSRFNonce(w, whatsappSignupCSRF, whatsappsignup.Path)
	signed := h.signer().signFor(r.Context(), state, h.now().Add(connectStateTTL))
	httperr.WriteJSON(w, http.StatusOK, crmcontracts.ExtOAuthConnectResponse{
		AuthorizeUrl: whatsapp.DialogURL(app, h.whatsappSignupCallbackURL(), signed, state.Coexistence),
	})
}

// WhatsAppSignupCallback checks the state and this browser's nonce, trades the
// code for the business's token, and holds it for the admin's pick.
func (s Server) WhatsAppSignupCallback(w http.ResponseWriter, r *http.Request, params crmcontracts.WhatsAppSignupCallbackParams) {
	h := s.messengerOAuthHandlers
	session := h.whatsappSignup
	if h.now == nil || session == nil {
		httperr.Write(w, r, apperrors.ErrInvalidArgument)
		return
	}
	state, err := h.signer().verify(params.State, h.now())
	if err != nil || state.Provider != whatsappSignupProvider || !consumeNonceCookie(w, r, whatsappSignupCSRF, whatsappsignup.Path, state) {
		httperr.Write(w, r, apperrors.ErrInvalidArgument)
		return
	}
	land := func(result string) {
		http.Redirect(w, r, strings.TrimRight(h.cfg.PublicBaseURL, "/")+"/#/settings/integrations/telegram?"+url.Values{"whatsapp_signup": {result}}.Encode(), http.StatusFound)
	}
	if params.Error != nil && *params.Error != "" {
		land("denied")
		return
	}
	if !oauthCodePresent(params.Code) {
		land("failed")
		return
	}
	ctx := grantorContext(r.Context(), state)
	rbac, seat, err := s.liveGrantorAuthority(ctx, state)
	if err != nil {
		land("failed")
		return
	}
	ctx = principal.WithActor(ctx, authz.HumanPrincipal(state.User, rbac, seat))
	if !auth.SeatAdmitsWrites(ctx) {
		land("failed")
		return
	}
	app, err := s.whatsappSignupApp(ctx)
	if err != nil {
		land("failed")
		return
	}
	grant, err := s.ExchangeWhatsAppSignup(ctx, app, *params.Code, h.whatsappSignupCallbackURL(), state.Coexistence)
	if err != nil {
		land("failed")
		return
	}
	if err := session.Hold(ctx, w, state.User, app.ID, grant); err != nil {
		land("failed")
		return
	}
	land("ready")
}
