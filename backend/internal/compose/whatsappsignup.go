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
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/whatsappsignup"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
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
		return whatsapp.SignupApp{}, whatsappsignup.ErrNoApp
	}
	app, ok, err := appCredentialsFrom(s.connectorAppHandlers.store, capture.AppProviderMeta)(ctx)
	if err != nil {
		return whatsapp.SignupApp{}, err
	}
	if !ok || app.ConfigID == "" {
		return whatsapp.SignupApp{}, whatsappsignup.ErrNoApp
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
	var in connectorsapi.StartWhatsAppSignupRequest
	if !httperr.Decode(w, r, &in) {
		return
	}
	app, err := s.whatsappSignupApp(r.Context())
	if errors.Is(err, whatsappsignup.ErrNoApp) {
		httperr.ServiceUnavailable(w, r, "Set up the Meta app with its Embedded Signup configuration id in Messaging providers before connecting WhatsApp this way.")
		return
	}
	if err != nil {
		writeConnectorAppFailure(w, r, err)
		return
	}
	h := s.messengerOAuthHandlers
	state := connectState{User: actor.UserID, Provider: whatsappSignupProvider, Version: stateVersionNamespacedCSRF}
	state.Coexistence = in.Coexistence != nil && *in.Coexistence
	state.Nonce = setCSRFNonce(w, whatsappSignupCSRF, whatsappsignup.Path)
	signed := h.signer().signFor(r.Context(), state, h.now().Add(connectStateTTL))
	httperr.WriteJSON(w, http.StatusOK, commonapi.ExtOAuthConnectResponse{
		AuthorizeUrl: whatsapp.DialogURL(app, h.whatsappSignupCallbackURL(), signed, state.Coexistence),
	})
}

// WhatsAppSignupCallback checks the state and this browser's nonce, trades the
// code for the business's token, and holds it for the admin's pick.
func (s Server) WhatsAppSignupCallback(w http.ResponseWriter, r *http.Request, params connectorsapi.WhatsAppSignupCallbackParams) {
	h := s.messengerOAuthHandlers
	session := h.whatsappSignup
	if h.now == nil || session == nil {
		whatsappsignup.Land(w, r, h.cfg.PublicBaseURL, whatsappsignup.Failed, errors.New("whatsapp signup: no clock or grant store"))
		return
	}
	state, err := h.signer().verify(params.State, h.now())
	outcome, cause := whatsappsignup.Finish(grantorContext(r.Context(), state), whatsappsignup.ReturnOf(params.Code, params.Error, params.ErrorReason, params.ErrorDescription), whatsappsignup.Steps{
		Admit: whatsappsignup.Admission{
			State: err, OtherFlow: err == nil && state.Provider != whatsappSignupProvider,
			Nonce: func() bool { return consumeNonceCookie(w, r, whatsappSignupCSRF, whatsappsignup.Path, state) },
		},
		Authorize: func(ctx context.Context) (context.Context, error) {
			rbac, seat, err := s.liveGrantorAuthority(ctx, state)
			return principal.WithActor(ctx, authz.HumanPrincipal(state.User, rbac, seat)), err
		},
		App: s.whatsappSignupApp,
		Exchange: func(ctx context.Context, app whatsapp.SignupApp, code string) (capture.WhatsAppGrant, error) {
			return s.ExchangeWhatsAppSignup(ctx, app, code, h.whatsappSignupCallbackURL(), state.Coexistence)
		},
		Hold: func(ctx context.Context, app whatsapp.SignupApp, grant capture.WhatsAppGrant) error {
			return session.Hold(ctx, w, state.User, app.ID, grant)
		},
	})
	whatsappsignup.Land(w, r, h.cfg.PublicBaseURL, outcome, cause)
}
