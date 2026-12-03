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
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
)

const (
	whatsappSignupProvider = "channel:whatsapp"
	whatsappSignupPath     = "/v1/channel-connections/whatsapp/signup"
	whatsappSignupCSRF     = "whatsapp_signup_csrf"
	// whatsappSignupCookie holds the pending grant. SameSite=Strict, so only
	// the app's own requests carry it.
	whatsappSignupCookie = "whatsapp_signup"
	// whatsappSignupLabel derives the cookie's key from the state key and
	// binds the sealed value to this use.
	whatsappSignupLabel = "margince whatsapp signup grant"
)

// errWhatsAppSignupApp is an installation without a Meta app that names an
// Embedded Signup configuration.
var errWhatsAppSignupApp = errors.New("compose: no Meta app with an Embedded Signup configuration is stored")

func (h messengerOAuthHandlers) whatsappSignupCallbackURL() string {
	base := h.cfg.APIBaseURL
	if base == "" {
		base = h.cfg.PublicBaseURL
	}
	return strings.TrimRight(base, "/") + whatsappSignupPath + "/callback"
}

// whatsappSignupApp resolves the installation's Meta app for a signup.
func (s *Server) whatsappSignupApp(ctx context.Context) (whatsapp.SignupApp, error) {
	if !s.messengerOAuthHandlers.cfg.canSignState() || s.connectorAppHandlers.store == nil {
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
	key, err := hkdf.Key(sha256.New, []byte(h.cfg.StateKey), nil, whatsappSignupLabel, 32)
	if err != nil || !h.cfg.canSignState() {
		return
	}
	company := func(ctx context.Context) (ids.UUID, error) {
		live, err := database.ProvenWorkspace(ctx, pool)
		return live.UUID, err
	}
	session := &whatsappSignupSession{key: key, now: h.now, company: company, app: s.whatsappSignupApp}
	s.messengerOAuthHandlers.whatsappSignup = session
	s.channelHandlers = s.channelHandlers.WithWhatsAppSignup(session)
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
	state.Nonce = setCSRFNonce(w, whatsappSignupCSRF, whatsappSignupPath)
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
	if err != nil || state.Provider != whatsappSignupProvider || !consumeNonceCookie(w, r, whatsappSignupCSRF, whatsappSignupPath, state) {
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
	grant, err := s.channelHandlers.ExchangeWhatsAppSignup(ctx, app, *params.Code, h.whatsappSignupCallbackURL(), state.Coexistence)
	if err != nil {
		land("failed")
		return
	}
	if err := session.hold(ctx, w, state.User, app.ID, grant); err != nil {
		land("failed")
		return
	}
	land("ready")
}

// whatsappSignupSession keeps a finished login in a sealed cookie. The cookie
// names the admin, the company, the Meta app and an expiry, and each is checked
// before the grant is used.
type whatsappSignupSession struct {
	key     []byte
	now     func() time.Time
	company func(context.Context) (ids.UUID, error)
	app     func(context.Context) (whatsapp.SignupApp, error)
}

type pendingWhatsAppSignup struct {
	User    ids.UUID              `json:"user"`
	Company ids.UUID              `json:"company"`
	App     string                `json:"app"`
	Exp     int64                 `json:"exp"`
	Grant   capture.WhatsAppGrant `json:"grant"`
}

func (s *whatsappSignupSession) hold(ctx context.Context, w http.ResponseWriter, user ids.UUID, app string, grant capture.WhatsAppGrant) error {
	company, err := s.company(ctx)
	if err != nil {
		return err
	}
	plain, err := json.Marshal(pendingWhatsAppSignup{ // #nosec G117 -- sealed before it leaves the server.
		User: user, Company: company, App: app, Exp: s.now().Add(connectStateTTL).Unix(), Grant: grant,
	})
	if err != nil {
		return fmt.Errorf("compose: encoding the pending whatsapp signup: %w", err)
	}
	sealed, err := keyvault.SealWithKey(s.key, []byte(whatsappSignupLabel), plain)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: whatsappSignupCookie, Value: base64.RawURLEncoding.EncodeToString(sealed), Path: whatsappSignupPath,
		MaxAge: int(connectStateTTL / time.Second), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
	return nil
}

// Pending opens the cookie and checks it belongs to the signed-in admin of
// this company, is unexpired, and names the Meta app still in use.
func (s *whatsappSignupSession) Pending(r *http.Request) (whatsapp.SignupApp, capture.WhatsAppGrant, error) {
	ctx := r.Context()
	cookie, err := r.Cookie(whatsappSignupCookie)
	if err != nil {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, capture.ErrWhatsAppSignupExpired
	}
	pending, ok := s.open(cookie.Value)
	actor, signedIn := principal.Actor(ctx)
	if !ok || !signedIn || actor.UserID != pending.User || s.now().Unix() > pending.Exp {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, capture.ErrWhatsAppSignupExpired
	}
	company, err := s.company(ctx)
	if err != nil {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, err
	}
	if company != pending.Company {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, capture.ErrWhatsAppSignupExpired
	}
	app, err := s.app(ctx)
	if err != nil || app.ID != pending.App {
		return whatsapp.SignupApp{}, capture.WhatsAppGrant{}, capture.ErrWhatsAppSignupExpired
	}
	return app, pending.Grant, nil
}

func (s *whatsappSignupSession) open(value string) (pendingWhatsAppSignup, bool) {
	sealed, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return pendingWhatsAppSignup{}, false
	}
	plain, err := keyvault.OpenWithKey(s.key, []byte(whatsappSignupLabel), sealed)
	if err != nil {
		return pendingWhatsAppSignup{}, false
	}
	var pending pendingWhatsAppSignup
	if err := json.Unmarshal(plain, &pending); err != nil {
		return pendingWhatsAppSignup{}, false
	}
	return pending, true
}

// Clear removes the cookie with the attributes it was set with.
func (s *whatsappSignupSession) Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: whatsappSignupCookie, Path: whatsappSignupPath, MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}
